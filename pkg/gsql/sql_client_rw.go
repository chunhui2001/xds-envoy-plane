package gsql

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"sync"
	"sync/atomic"

	"xds-envoy-plane/pkg/logx"
)

// masterReaders > 0 时读也走主库。notify / ReBuild 刚写完立刻拉快照，从库还没追上会
// 得到旧 route 再被 skip-unchanged 丢掉，Envoy 永远收不到这次变更。
var masterReaders atomic.Int32

// DoMaster 让 fn 里的 Query / QueryRow 打主库。可嵌套。
// 计数是进程级的：fn 执行期间本进程其它读也会短暂走主库。快照重建窗口很短，可接受。
func DoMaster(fn func()) {
	if fn == nil {
		return
	}

	masterReaders.Add(1)
	defer masterReaders.Add(-1)
	fn()
}

// ---------------------------------------------------------------------------
// 读写分离
//
// 本文件只负责「读走哪台库」。sql_client.go 保持原样：Insert / Update / Delete /
// BeginTx / Prepare 仍调用嵌入的 *sql.DB，也就是主库。
//
// SelectRow / SelectRows 内部调用的是 MySQLClient.Query。Go 方法提升规则下，
// 本文件为 MySQLClient 定义的 Query / QueryContext / QueryRow / QueryRowContext
// 会覆盖 *sql.DB 的同名方法，因此读请求在不改 sql_client.go 的前提下被分流。
//
// 路由条件（同时满足才分流，否则读也走主库）：
//  1. data_sources[].rw_split.enable == true
//  2. SetupDataSource 已成功打开至少一台从库（s.replicas 非空）
//
// 读策略 data_sources[].rw_split.policy：
//   - round_robin：按数据源名各自计数，轮流挑从库（默认）
//   - random：等概率随机
//   - weight：按 replicas[].weight 加权随机；未配或 <=0 视为 1
//
// 其它开关：
//   - read_on_master：主库是否进入读候选；进入时权重固定为 1
//   - fallback_to_master：从库 Query / QueryContext 失败时回退主库再查一次
//     QueryRow / QueryRowContext 的错误延迟到 Scan，无法在这里回退
//   - lag_stats：为 true 时才后台轮询从库 GTID 并打印主从延迟；默认关闭
//
// 写路径不受本文件影响：事务、DDL、INSERT / UPDATE / DELETE 始终打主库。
// ---------------------------------------------------------------------------

// readCandidate 一次读请求可选中的节点。db 为已 Ping 成功的连接池。
type readCandidate struct {
	db     *sql.DB
	name   string
	weight int
}

// rwRoundRobin 按数据源 MYSQL_NAME 保存轮询计数，避免多个数据源互相抢同一个序号。
var rwRoundRobin sync.Map

// writeDB 返回主库连接池。写、事务应走这里；与嵌入字段 s.DB 相同，显式命名以免误用。
func (s *MySQLClient) writeDB() *sql.DB {
	return s.DB
}

// rwEnabled 判断当前数据源是否具备分流条件。
// 只看「开关 + 已连上的从库」；配置里写了 replicas 但启动时全连失败，这里为 false，读回退主库。
func (s *MySQLClient) rwEnabled() bool {
	return s != nil && s.conf != nil && s.conf.RWSplit.Enable && len(s.replicas) > 0
}

// readDB 选出本轮读请求使用的连接池。
// 没有候选（未开分流、从库都不可用）时返回主库，保证读一定有去处。
func (s *MySQLClient) readDB() *sql.DB {
	if s == nil {
		return nil
	}

	if masterReaders.Load() > 0 {
		return s.writeDB()
	}

	cands := s.readCandidates()

	if len(cands) == 0 {
		return s.DB
	}

	picked := pickReadCandidate(s.conf.RWSplit.EffectivePolicy(), cands, nextRoundRobin(s.conf.Name))

	if picked.db == nil {
		return s.DB
	}

	return picked.db
}

// readCandidates 组装本轮可读节点。
// 只收录 SetupDataSource 已打开的从库；read_on_master 为 true 时把主库追加到末尾，权重为 1。
// 返回 nil 表示调用方应直接使用主库。
func (s *MySQLClient) readCandidates() []readCandidate {
	if !s.rwEnabled() {
		return nil
	}

	cands := make([]readCandidate, 0, len(s.replicas)+1)

	for _, replica := range s.replicas {
		if replica == nil || replica.DB == nil {
			continue
		}

		cands = append(
			cands, readCandidate{
				db:     replica.DB,
				name:   replicaName(replica.conf),
				weight: replica.conf.Weight,
			},
		)
	}

	if len(cands) == 0 {
		return nil
	}

	if s.conf.RWSplit.ReadOnMaster && s.DB != nil {
		cands = append(
			cands, readCandidate{
				db:     s.DB,
				name:   "master",
				weight: 1,
			},
		)
	}

	return cands
}

// pickReadCandidate 按 policy 从候选中选一个。
// rr 仅 round_robin 使用，由 nextRoundRobin 提供；random / weight 忽略 rr。
func pickReadCandidate(policy string, cands []readCandidate, rr uint64) readCandidate {
	if len(cands) == 0 {
		return readCandidate{}
	}

	switch policy {
	case "random":
		return cands[rand.IntN(len(cands))]
	case "weight":
		return pickWeightedAt(cands, rand.IntN(totalWeight(cands)))
	default:
		return cands[int(rr%uint64(len(cands)))]
	}
}

// totalWeight 候选权重之和，供加权随机取模。每个节点至少按 1 计，避免总和为 0。
func totalWeight(cands []readCandidate) int {
	total := 0

	for _, cand := range cands {
		total += effectiveWeight(cand.weight)
	}

	if total <= 0 {
		return 1
	}

	return total
}

// pickWeightedAt 在 [0, totalWeight) 上的落点 n 对应到具体候选。
// 按切片顺序累加权重：n 落在某个节点的区间内即选中它。
func pickWeightedAt(cands []readCandidate, n int) readCandidate {
	for _, cand := range cands {
		w := effectiveWeight(cand.weight)

		if n < w {
			return cand
		}

		n -= w
	}

	return cands[len(cands)-1]
}

// effectiveWeight 规范化权重。未配置或误配为 0 / 负数时按 1，避免该节点永远选不中。
func effectiveWeight(weight int) int {
	if weight <= 0 {
		return 1
	}

	return weight
}

// nextRoundRobin 返回该数据源的下一个轮询序号（从 0 起）。
// 计数存在 rwRoundRobin 里，并发安全。
func nextRoundRobin(name string) uint64 {
	v, _ := rwRoundRobin.LoadOrStore(name, &atomic.Uint64{})

	return v.(*atomic.Uint64).Add(1) - 1
}

// fallbackToMaster 是否应把这次失败的读改打主库。
// 仅当：确实出错、刚才用的不是主库、且配置允许回退。
func (s *MySQLClient) fallbackToMaster(db *sql.DB, err error) bool {
	return err != nil && db != s.DB && s.conf != nil && s.conf.RWSplit.FallbackToMaster
}

// Query 覆盖 *sql.DB.Query，供 SelectRow / SelectRows 使用。
// 先打 readDB()；从库失败且允许回退时改打主库，并打 Warn 日志。
func (s *MySQLClient) Query(query string, args ...any) (*sql.Rows, error) {
	db := s.readDB()
	rows, err := db.Query(query, args...)

	if s.fallbackToMaster(db, err) {
		logx.Warnf("MySQL-replica-fallback: Name=%s, Error=%s", s.conf.Name, err.Error())

		return s.DB.Query(query, args...)
	}

	return rows, err
}

// QueryContext 与 Query 相同，带 context 取消 / 超时。
func (s *MySQLClient) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	db := s.readDB()
	rows, err := db.QueryContext(ctx, query, args...)

	if s.fallbackToMaster(db, err) {
		logx.Warnf("MySQL-replica-fallback: Name=%s, Error=%s", s.conf.Name, err.Error())

		return s.DB.QueryContext(ctx, query, args...)
	}

	return rows, err
}

// QueryRow 覆盖 *sql.DB.QueryRow。错误在 Scan 时才出现，这里无法做主库回退。
func (s *MySQLClient) QueryRow(query string, args ...any) *sql.Row {
	return s.readDB().QueryRow(query, args...)
}

// QueryRowContext 与 QueryRow 相同，带 context。
func (s *MySQLClient) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return s.readDB().QueryRowContext(ctx, query, args...)
}
