// Package hwprobe 采集本机 CPU / 内存 / 内核限流 / Envoy 进程，供数据面压测选型。
//
// 对外只出纯文本，版式与采集逻辑对齐 bench_playground/probe_hw.sh。
// SSH 脚本和 HTTP /probe_hw 必须对得上；改一边时同步另一边。
// 不要改成 JSON：压测计划按这段原文解析。
//
// 唯一刻意不同：ulimit_nofile。这里是本进程 RLIMIT_NOFILE；
// 脚本是当前 shell 的 ulimit -n（hey/wrk 从该 shell 启动时继承的值）。
//
// # 谁在用
//
//	GET :13689/probe_hw          Health Server，现场采集本进程所在机器
//	GET /probe_hw                NewRoute0 → health_check_cluster → 上面这个接口
//	bash probe_hw.sh             同一套字段，给 SSH 到目标机时用
//
// Envoy 上的 /probe_hw 不能做成 DirectResponse：RDS 是快照，硬件信息会冻住。
// 转到 127.0.0.1:health_port，每次请求重新 Collect。
//
// # 读什么、为什么
//
//	cpu_threads / suggested_tier   定 hey/wrk 并发档（small/medium/large）
//	ulimit_nofile / somaxconn      RPS 上不去、CPU 却很低时先看这两项
//	mem_total                      对照 Envoy heap monitor（bootstrap 1GiB）
//	nic speed / rx_queues          同机压测是否先打满网卡
//	envoy cmdline / threads        有没有 --concurrency，worker 是否绑满核
//	listen ports                   确认 10110 / 9911 等是否在听
//	tools                          本机能不能直接跑 hey/wrk/h2load
//
// Format 末尾有「字段说明」：标 * 的是压测关键指标，每项一行描述。
//
// ulimit_nofile 是当前进程的 RLIMIT_NOFILE，不是登录 shell 的 ulimit -n。
// Health Server 里看到 245760、终端里看到 256，都正常。
//
// # 实现要点
//
// Collect 先填默认值 n/a，再按 GOOS 覆盖。
//
//	macOS (darwin)     sysctl / ifconfig / netstat / pgrep
//	Linux              /proc /sys；Ubuntu 与 CentOS 同一套路径
//
// Ubuntu、CentOS、RHEL、Debian 都是 runtime.GOOS==linux，uname -s 都是 Linux。
// 差异只在工具在不在：Ubuntu 常有 ss，CentOS 7 最小安装可能只有 netstat；
// ARM 镜像的 /proc/cpuinfo 往往没有 model name，会退到 lscpu / Hardware。
// 外部命令失败当空字符串，不让整次探测失败。
//
// pgrep -f '[e]nvoy' 会匹配 cmdline 里带 envoy 的进程（包括 make envoy_run_*）。
// 监听端口只保留 LISTEN，且端口落在仓库常见的 Envoy / admin 集合里。
//
// Format 的 kv 是 "%-28s %s\n"，与脚本里的 kv() 一致。
package hwprobe

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Report 是一次探测的结构化结果。HTTP 接口走 Format，不序列化 JSON。
type Report struct {
	Host         string
	OS           string
	TimeUTC      string
	CPUModel     string
	CPUCores     string
	CPUThreads   string
	CPUGovernor  string
	NUMANodes    string
	MemTotal     string
	MemAvailable string
	UlimitNofile string
	FileMax      string
	Somaxconn    string
	PortRange    string
	TCPTWReuse   string
	NICs         []string
	EnvoyPIDs    string
	EnvoyCmdline string
	EnvoyRSS     string
	EnvoyThreads string
	EnvoyNofile  string
	ListenPorts  string
	Tools        [][2]string
	Tier         string
}

// Text 采集并格式化成 probe_hw.sh 同款原文。
func Text() string {
	return Collect().Format()
}

// Collect 读本机当前配置。不启动长任务；外部命令失败就留空/n/a。
func Collect() Report {
	r := Report{
		OS:           uname(),
		TimeUTC:      time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		CPUGovernor:  "n/a",
		NUMANodes:    "1",
		MemAvailable: "n/a",
		FileMax:      "n/a",
		Somaxconn:    "n/a",
		PortRange:    "n/a",
		TCPTWReuse:   "n/a",
		EnvoyPIDs:    "not running",
	}

	if h, err := os.Hostname(); err == nil {
		r.Host = h
	} else {
		r.Host = "unknown"
	}

	r.UlimitNofile = nofileLimit()
	r.CPUThreads = strconv.Itoa(runtime.NumCPU())
	r.CPUCores = r.CPUThreads
	r.CPUModel = "unknown"
	r.MemTotal = "unknown"

	switch runtime.GOOS {
	case "linux":
		fillLinux(&r)
	case "darwin":
		fillDarwin(&r)
	}

	r.NICs = collectNICs()
	fillEnvoy(&r)
	r.ListenPorts = collectListenPorts()
	r.Tools = collectTools()
	r.Tier = tier(r.CPUThreads)

	return r
}

// Format 按脚本原样排版：分段标题 + 左对齐 28 列的 key。
func (r Report) Format() string {
	var b strings.Builder

	kv := func(k, v string) {
		fmt.Fprintf(&b, "%-28s %s\n", k, v)
	}

	b.WriteString("=== envoy bench hardware probe ===\n")

	kv("host", r.Host)
	kv("os", r.OS)
	kv("time_utc", r.TimeUTC)

	b.WriteByte('\n')

	b.WriteString("--- cpu / memory ---\n")

	kv("cpu_model", or(r.CPUModel, "unknown"))
	kv("cpu_cores", or(r.CPUCores, "0"))
	kv("cpu_threads", or(r.CPUThreads, "0"))
	kv("cpu_governor", or(r.CPUGovernor, "n/a"))
	kv("numa_nodes", or(r.NUMANodes, "1"))
	kv("mem_total", or(r.MemTotal, "unknown"))
	kv("mem_available", or(r.MemAvailable, "unknown"))
	b.WriteByte('\n')

	b.WriteString("--- kernel / ulimit ---\n")

	kv("ulimit_nofile", or(r.UlimitNofile, "unknown"))
	kv("fs_file_max", or(r.FileMax, "n/a"))
	kv("somaxconn", or(r.Somaxconn, "n/a"))
	kv("ip_local_port_range", or(r.PortRange, "n/a"))
	kv("tcp_tw_reuse", or(r.TCPTWReuse, "n/a"))
	b.WriteByte('\n')

	b.WriteString("--- nic ---\n")

	if len(r.NICs) == 0 {
		kv("nic", "none")
	} else {
		for _, nic := range r.NICs {
			kv("nic", nic)
		}
	}

	b.WriteByte('\n')

	b.WriteString("--- envoy process (if any) ---\n")

	kv("pids", or(r.EnvoyPIDs, "not running"))

	if r.EnvoyCmdline != "" {
		kv("cmdline", r.EnvoyCmdline)
	}
	if r.EnvoyRSS != "" {
		kv("rss", r.EnvoyRSS)
	}
	if r.EnvoyThreads != "" {
		kv("threads", r.EnvoyThreads)
	}
	if r.EnvoyNofile != "" {
		kv("nofile", r.EnvoyNofile)
	}

	b.WriteByte('\n')

	b.WriteString("--- listen ports (envoy-ish) ---\n")

	if r.ListenPorts == "" {
		b.WriteString("ss/netstat not found\n")
	} else {
		b.WriteString(r.ListenPorts)
		if !strings.HasSuffix(r.ListenPorts, "\n") {
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')

	b.WriteString("--- tools ---\n")

	for _, t := range r.Tools {
		kv(t[0], t[1])
	}

	b.WriteByte('\n')

	kv("suggested_tier", r.Tier)

	b.WriteByte('\n')
	b.WriteString(fieldNotes)

	return b.String()
}

// fieldNotes 跟在数值后面：标出压测关键项，并给每个字段一行说明。
// 键名与上面 kv 对齐，方便对照；不要改键名，解析仍认原文。
const fieldNotes = `--- 字段说明 ---
* 是影响压测上限的关键指标。n/a = 本 OS 没有这项或读不到。
tier：small=2-7 线程  medium=8-31  large=32+
把本输出或 --json 文件发回 Agent，再出压测计划。

host                         探测机器名，对照多机结果
os                           Darwin=macOS；Linux 含 Ubuntu / CentOS
time_utc                     采集时间（UTC）

cpu_model                    CPU 型号，对照同档机器
cpu_cores                    物理核。小于 threads 说明开了超线程
* cpu_threads                逻辑 CPU。定 suggested_tier 和 hey/wrk -c/-t
* cpu_governor               Linux 调频。powersave 压低峰值 RPS；macOS 为 n/a
* numa_nodes                 >1 时跨节点访问抬延迟，worker 应绑同一 NUMA
* mem_total                  物理内存。对照 Envoy heap monitor（bootstrap 常 1GiB）
* mem_available              当前可分配。过低会 OOM / 换页；macOS 常为 n/a

* ulimit_nofile              本进程 fd 上限。每条连接约占 1–2 个 fd，过低 EMFILE
* fs_file_max                系统 fd 上限（Linux file-max / Darwin kern.maxfiles）
* somaxconn                  listen backlog。过小则高并发 accept 排队、握手变慢
* ip_local_port_range        客户端临时端口池。同机压测耗尽会连不上
* tcp_tw_reuse               TIME_WAIT 复用。连接换手快时不够会端口枯竭；macOS 为 n/a

* nic                        网卡状态/速率/RX 队列。同机压测先看是否打满网卡
                             Darwin 只有名字列表，没有 speed/rx_queues

pids                         cmdline 含 envoy 的进程（含 make envoy_run_*）
cmdline                      启动命令。看有没有 --concurrency
* rss                        Envoy 常驻内存
* threads                    Envoy 线程数。应接近 --concurrency 或 cpu_threads
* nofile                     Envoy 自己的 fd 上限（可能低于本 Health Server）

listen ports                 仓库常见 listener/admin。压测打 10110，管理看 9911

hey wrk h2load ...           本机客户端路径。missing 仍可从另一台打
envoy                        本机 envoy 二进制

* suggested_tier             按 cpu_threads：small<8  medium=8-31  large≥32
`

// tier 只看逻辑线程数：small <8，medium 8–31，large ≥32。
func tier(threads string) string {
	n, _ := strconv.Atoi(threads)
	switch {
	case n >= 32:
		return "large"
	case n >= 8:
		return "medium"
	default:
		return "small"
	}
}

// uname 用 `uname -s`，这样 Darwin/Linux 和脚本一致，而不是 runtime.GOOS 的小写。
func uname() string {
	if out := run("uname", "-s"); out != "" {
		return out
	}

	return runtime.GOOS
}

// nofileLimit 是本进程 soft RLIMIT_NOFILE，不是交互 shell 的 ulimit。
func nofileLimit() string {
	var lim syscall.Rlimit

	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		return "unknown"
	}

	return strconv.FormatUint(lim.Cur, 10)
}

// fillLinux：Ubuntu / CentOS / 其它发行版共用。只依赖内核文件，不绑 apt/yum 包。
// cpu_threads：nproc，没有则 getconf，再没有用 runtime.NumCPU。
// cpu_model：x86 有 model name；ARM 常没有，退到 Hardware / lscpu。
func fillLinux(r *Report) {
	model, cores := linuxCPUInfo()
	r.CPUModel = or(model, r.CPUModel)
	if cores != "" {
		r.CPUCores = cores
	}

	if n := linuxOnlineCPUs(); n != "" {
		r.CPUThreads = n
	}

	total, avail := linuxMem()
	r.MemTotal = or(total, r.MemTotal)
	r.MemAvailable = or(avail, r.MemAvailable)

	r.CPUGovernor = or(readTrim("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"), "n/a")
	r.NUMANodes = linuxNUMA()
	r.FileMax = or(readTrim("/proc/sys/fs/file-max"), "n/a")
	r.Somaxconn = or(readTrim("/proc/sys/net/core/somaxconn"), "n/a")
	r.PortRange = or(strings.ReplaceAll(readTrim("/proc/sys/net/ipv4/ip_local_port_range"), "\t", " "), "n/a")
	r.TCPTWReuse = or(readTrim("/proc/sys/net/ipv4/tcp_tw_reuse"), "n/a")
}

func linuxOnlineCPUs() string {
	if n := run("nproc"); n != "" {
		return n
	}

	return run("getconf", "_NPROCESSORS_ONLN")
}

func linuxCPUInfo() (model, cores string) {
	if f, err := os.Open("/proc/cpuinfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			key, val, ok := strings.Cut(sc.Text(), ":")
			if !ok {
				continue
			}

			k := strings.ToLower(strings.TrimSpace(key))
			v := strings.TrimSpace(val)

			switch k {
			case "model name":
				if model == "" {
					model = v
				}
			case "hardware", "model":
				if model == "" {
					model = v
				}
			case "cpu cores":
				cores = v
			}
		}
		f.Close()
	}

	if model == "" {
		model = lscpuModel()
	}

	if model == "" {
		model = strings.TrimRight(readTrim("/sys/firmware/devicetree/base/model"), "\x00")
	}

	return model, cores
}

func lscpuModel() string {
	for line := range strings.SplitSeq(run("lscpu"), "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}

		if strings.EqualFold(strings.TrimSpace(key), "model name") {
			return strings.TrimSpace(val)
		}
	}

	return ""
}

func linuxMem() (total, avail string) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return "", ""
	}

	kib := map[string]float64{}

	for line := range strings.SplitSeq(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		n, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}

		kib[strings.TrimSuffix(fields[0], ":")] = n
	}

	toGiB := func(k string) string {
		v, ok := kib[k]
		if !ok {
			return ""
		}

		return strconv.FormatFloat(v/1024/1024, 'f', 1, 64) + "GiB"
	}

	total = toGiB("MemTotal")
	avail = toGiB("MemAvailable")

	// CentOS 6 / 老内核没有 MemAvailable。
	if avail == "" {
		if free, ok := kib["MemFree"]; ok {
			avail = strconv.FormatFloat((free+kib["Buffers"]+kib["Cached"])/1024/1024, 'f', 1, 64) + "GiB"
		}
	}

	return total, avail
}

// fillDarwin：sysctl。governor / tcp_tw_reuse / MemAvailable 没有对应项，保持 n/a。
// somaxconn / maxfiles / 临时端口范围走 Darwin sysctl，与脚本一致。
func fillDarwin(r *Report) {
	r.CPUModel = or(sysctl("machdep.cpu.brand_string"), "unknown")
	r.CPUCores = or(sysctl("hw.physicalcpu"), r.CPUThreads)
	r.CPUThreads = or(sysctl("hw.ncpu"), r.CPUThreads)

	if b, err := strconv.ParseFloat(sysctl("hw.memsize"), 64); err == nil && b > 0 {
		r.MemTotal = strconv.FormatFloat(b/1024/1024/1024, 'f', 1, 64) + "GiB"
	}

	r.MemAvailable = "n/a"
	r.CPUGovernor = "n/a"
	r.NUMANodes = "1"
	r.Somaxconn = or(sysctl("kern.ipc.somaxconn"), "n/a")
	r.FileMax = or(sysctl("kern.maxfiles"), "n/a")

	if first, last := sysctl("net.inet.ip.portrange.first"), sysctl("net.inet.ip.portrange.last"); first != "" && last != "" {
		r.PortRange = first + " " + last
	}
}

// linuxNUMA 数 /sys/devices/system/node/nodeN。没有 sysfs 当单节点。
func linuxNUMA() string {
	matches, err := filepath.Glob("/sys/devices/system/node/node[0-9]*")
	if err != nil || len(matches) == 0 {
		return "1"
	}

	return strconv.Itoa(len(matches))
}

// collectNICs：Linux 逐块网卡报速率和 RX 队列；Darwin 只有 ifconfig -l 名字列表。
func collectNICs() []string {
	if runtime.GOOS == "linux" {
		var out []string
		ifaces, _ := filepath.Glob("/sys/class/net/*")

		for _, iface := range ifaces {
			name := filepath.Base(iface)
			if name == "lo" {
				continue
			}
			speed := readTrim(filepath.Join(iface, "speed"))
			if speed == "" || speed == "-1" {
				speed = "?"
			}

			oper := or(readTrim(filepath.Join(iface, "operstate")), "?")
			rx, _ := filepath.Glob(filepath.Join(iface, "queues", "rx-*"))
			out = append(out, fmt.Sprintf("%s state=%s speed=%sMb/s rx_queues=%d", name, oper, speed, len(rx)))
		}

		return out
	}

	if list := run("ifconfig", "-l"); list != "" {
		return []string{list}
	}

	return nil
}

// fillEnvoy：pgrep -f '[e]nvoy'。Linux 再读 /proc/<pid> 的 cmdline / RSS / 线程 / nofile。
func fillEnvoy(r *Report) {
	pids := pgrepEnvoy()

	if pids == "" {
		return
	}

	r.EnvoyPIDs = pids
	first := strings.Split(pids, ",")[0]

	if runtime.GOOS == "linux" && fileExists("/proc/"+first+"/cmdline") {
		raw, _ := os.ReadFile("/proc/" + first + "/cmdline")
		r.EnvoyCmdline = strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " "))

		if st := readProcStatus(first); st != nil {
			r.EnvoyRSS = st["VmRSS"]
			r.EnvoyThreads = st["Threads"]
		}

		r.EnvoyNofile = procNofile(first)

		return
	}

	r.EnvoyCmdline = run("ps", "-o", "command=", "-p", first)

	if rss := strings.TrimSpace(run("ps", "-o", "rss=", "-p", first)); rss != "" {
		r.EnvoyRSS = rss + " kB"
	}
}

// pgrepEnvoy：GNU pgrep 有 -d；BusyBox / 老 procps 没有则改用换行再拼，再退到 pidof。
func pgrepEnvoy() string {
	if out := run("pgrep", "-d,", "-f", "[e]nvoy"); out != "" {
		return out
	}

	if out := run("pgrep", "-f", "[e]nvoy"); out != "" {
		return strings.ReplaceAll(out, "\n", ",")
	}

	return strings.ReplaceAll(run("pidof", "envoy"), " ", ",")
}

func readProcStatus(pid string) map[string]string {
	raw, err := os.ReadFile("/proc/" + pid + "/status")

	if err != nil {
		return nil
	}

	out := map[string]string{}

	for line := range strings.SplitSeq(string(raw), "\n") {
		k, v, ok := strings.Cut(line, ":")

		if !ok {
			continue
		}

		out[k] = strings.TrimSpace(v)
	}

	return out
}

func procNofile(pid string) string {
	raw, err := os.ReadFile("/proc/" + pid + "/limits")

	if err != nil {
		return ""
	}

	for line := range strings.SplitSeq(string(raw), "\n") {
		if strings.Contains(line, "Max open files") {
			fields := strings.Fields(line)

			if len(fields) >= 4 {
				return fields[3]
			}
		}
	}

	return ""
}

// collectListenPorts 只关心仓库里常见的 Envoy / admin 端口。
// Linux 优先 ss（带表头）；Darwin 走 netstat，且只留 LISTEN，避免把 UDP 会话算进来。
func collectListenPorts() string {
	ports := "9901|9911|10010|10110|19930|19933|34567|19901"

	// Ubuntu 默认有 ss；CentOS 最小安装可能只有 netstat。
	if _, err := exec.LookPath("ss"); err == nil {
		if out := filterLines(run("ss", "-lntu"), ports, true); portRows(out) {
			return out
		}
	}

	if _, err := exec.LookPath("netstat"); err == nil {
		return filterListen(run("netstat", "-an"), ports)
	}

	return ""
}

// filterListen 给 Darwin netstat 用：必须含 LISTEN，且本地端口落在名单里。
func filterListen(raw, portsRE string) string {
	if raw == "" {
		return ""
	}

	var lines []string

	for line := range strings.SplitSeq(raw, "\n") {
		if !strings.Contains(line, "LISTEN") {
			continue
		}

		for p := range strings.SplitSeq(portsRE, "|") {
			if strings.Contains(line, ":"+p) || strings.Contains(line, "."+p) {
				lines = append(lines, line)
				break
			}
		}
	}

	if len(lines) == 0 {
		return ""
	}

	return strings.Join(lines, "\n") + "\n"
}

// filterLines 给 Linux ss 用：保留首行表头，再按端口子串过滤。
func filterLines(raw, portsRE string, keepHeader bool) string {
	if raw == "" {
		return ""
	}

	var lines []string

	for i, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}
		if i == 0 && keepHeader {
			lines = append(lines, line)
			continue
		}
		for p := range strings.SplitSeq(portsRE, "|") {
			if strings.Contains(line, ":"+p) || strings.Contains(line, "."+p) {
				lines = append(lines, line)
				break
			}
		}
	}

	return strings.Join(lines, "\n") + "\n"
}

// portRows：过滤后除表头外还有数据。只有表头则当空，好回退 netstat。
func portRows(out string) bool {
	n := 0

	for line := range strings.SplitSeq(out, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}

	return n > 1
}

// collectTools 看 PATH 里压测客户端在不在。missing 不代表不能远程打。
func collectTools() [][2]string {
	names := []string{"hey", "wrk", "h2load", "vegeta", "autocannon", "curl", "envoy"}
	out := make([][2]string, 0, len(names))

	for _, name := range names {
		path, err := exec.LookPath(name)

		if err != nil {
			out = append(out, [2]string{name, "missing"})
			continue
		}

		out = append(out, [2]string{name, path})
	}

	return out
}

func sysctl(name string) string {
	return run("sysctl", "-n", name)
}

// run 吃掉错误：探测缺命令时整页仍要出得来。
func run(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()

	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

func readTrim(path string) string {
	raw, err := os.ReadFile(path)

	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(raw))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}

	return v
}
