package rlsconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/planex"
	"xds-envoy-plane/pkg/redix"
)

const queryUserIdMaxAttempts = 3

var userIdHTTPClient = &http.Client{Timeout: time.Second}

type cachedUserQuota struct {
	quota    types.RlsQuota
	ok       bool
	expireAt time.Time
}

var userQuotaCache = map[string]cachedUserQuota{}

func userQuotaKey(userID string) string {
	return "__rls_user_quota:" + userID
}

// LoadUserQuotaV2 经 cluster 的健康 endpoint 查询用户专属配额（GET /queryRlsQuotaByUserId）。
// ok=false：userID 为空、控制面不可用、或上游返回该用户无专属配额；调用方使用 listener 的 User 配额。
// 上游请求失败时返回写死的配额（ok=true）。
func LoadUserQuotaV2(tenantID, clusterName, userID string) (types.RlsQuota, bool) {
	if userID == "" {
		return types.RlsQuota{}, false
	}

	// return types.RlsQuota{
	// 	RatePerSec: 30,
	// 	Burst:      60,
	// 	Limit:      30,
	// 	WindowSec:  1,
	// }, true

	planeURL, hosts, err := planex.FetchHealthyEndpoints(tenantID, clusterName)

	if err != nil {
		logx.Errorf("FetchHealthyEndpoints: planeURL=%s, tenant_id=%s, cluster_name=%s, Error=%+v", planeURL, tenantID, clusterName, err)

		return types.RlsQuota{}, false
	}

	rlsQuota, err := queryRlsQuota(userID, hosts)

	if err != nil {
		logx.Errorf("queryRlsQuota: planeURL=%s, tenant_id=%s, cluster_name=%s, Error=%+v", planeURL, tenantID, clusterName, err)

		return types.RlsQuota{
			RatePerSec: 100,
			Burst:      200,
			Limit:      100,
			WindowSec:  1,
		}, true
	}

	if rlsQuota == nil {
		return types.RlsQuota{}, false
	}

	return *rlsQuota, true
}

func queryRlsQuota(userId string, hosts []entities.HostStatus) (*types.RlsQuota, error) {
	if userId == "" {
		return nil, nil
	}

	if len(hosts) == 0 {
		return nil, errors.New("queryRlsQuota: no healthy endpoint")
	}

	var lastErr error

	for i, h := range hosts {
		if i >= queryUserIdMaxAttempts {
			break
		}

		sa := h.Address.SocketAddress
		reqURL := fmt.Sprintf("http://%s/queryRlsQuotaByUserId?useId=%s", net.JoinHostPort(sa.Address, strconv.Itoa(sa.PortValue)), url.QueryEscape(userId))

		quota, err := requestRlsQuota(reqURL)

		if err != nil {
			logx.Errorf("requestRlsQuota: endpoint=%s, Error=%+v", reqURL, err)
			lastErr = err

			continue
		}

		return quota, nil
	}

	return nil, lastErr
}

func requestRlsQuota(reqURL string) (*types.RlsQuota, error) {
	resp, err := userIdHTTPClient.Get(reqURL)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}

	var envelope struct {
		Code int   `json:"code"`
		Data int64 `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, err
	}

	if envelope.Code != 200 {
		return nil, fmt.Errorf("code=%d", envelope.Code)
	}

	return &types.RlsQuota{
		RatePerSec: int64(envelope.Code),
		Burst:      int64(envelope.Code) * 2,
		Limit:      int64(envelope.Code),
		WindowSec:  1,
	}, nil
}

// LoadUserQuota 按用户 ID 查询该用户的专属限频，所有 listener 共用一份。
// Redis 值为 RlsQuota JSON，如 {"rate_per_sec":100,"burst":200}；未设置的字段为 0，由调用方回退到 listener 的 User 配额。
// ok=false 表示该用户没有专属配额（含 userID 为空、Redis 未启用、key 不存在、JSON 非法）。
// 结果（含未命中）进程内缓存 cacheTTL，避免每个请求都打 Redis。
func LoadUserQuota(userID string) (types.RlsQuota, bool) {
	if userID == "" || redix.Client == nil {
		return types.RlsQuota{}, false
	}

	now := time.Now()

	cacheMu.Lock()

	if hit, found := userQuotaCache[userID]; found && hit.expireAt.After(now) {
		cacheMu.Unlock()

		return hit.quota, hit.ok
	}

	cacheMu.Unlock()

	var quota types.RlsQuota
	ok := false

	raw, err := redix.Client.Get(context.Background(), userQuotaKey(userID)).Result()

	switch {
	case err == nil:
		if err := json.Unmarshal([]byte(raw), &quota); err != nil {
			logx.Errorf("rlsconfig.LoadUserQuota: userId=%s invalid json=%q err=%v", userID, raw, err)
		} else {
			ok = true
		}
	case err != redis.Nil:
		// Redis 故障不缓存，下次请求重试
		logx.Errorf("rlsconfig.LoadUserQuota: userId=%s err=%v", userID, err)

		return types.RlsQuota{}, false
	}

	cacheMu.Lock()
	userQuotaCache[userID] = cachedUserQuota{quota: quota, ok: ok, expireAt: now.Add(cacheTTL)}
	cacheMu.Unlock()

	return quota, ok
}
