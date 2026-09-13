package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"golang.org/x/sync/singleflight"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/planex"
	"xds-envoy-plane/records"
)

const nodeHubDbName = "nodehub_db"

func QueryUserByApiKey(apiKey string, network string) (*entities.UserInfo, error) {
	apiKey = trimBearer(apiKey)

	row, err := gsql.SelectRow[records.APIKeyRecord](
		nodeHubDbName,
		"apikey_select.txt",
		gin.H{
			"api_key": apiKey,
			"network": network,
		},
	)

	if err != nil {
		return nil, err
	}

	if row == nil {
		return nil, nil
	}

	return &entities.UserInfo{
		UserID:   fmt.Sprintf("%d", row.UserID),
		ApiKEY:   row.KeyValue,
		Network:  network,
		UserRole: row.UserRole,
	}, nil
}

// tenant_id / cluster_name 来自 route metadata als.access_log.rt（core/route applyRouteService 写入）。
// 结果按 (tenant_id, cluster_name, apiKey) 缓存：查到用户 userCacheTTL，查无此 key userMissTTL，出错不缓存。
func QueryUserByApiKeyV2(apiKey string, tenant_id string, cluster_name string) (*entities.UserInfo, error) {
	apiKey = trimBearer(apiKey)

	if apiKey == "" {
		return nil, nil
	}

	// return &entities.UserInfo{
	// 	UserID:   "1",
	// 	ApiKEY:   apiKey,
	// 	UserRole: "",
	// }, nil
	key := tenant_id + "\x00" + cluster_name + "\x00" + apiKey

	if v, ok := userCache.Get(key); ok {
		return v.clone(), nil
	}

	// 缓存失效瞬间同一 key 的并发请求只打一次上游

	v, err, _ := userGroup.Do(
		key,
		func() (any, error) {
			if v, ok := userCache.Get(key); ok {
				return v, nil
			}

			logx.Infof("QueryUserByApiKeyV2: cache miss, tenant_id=%s, cluster_name=%s", tenant_id, cluster_name)

			planeURL, hosts, err := planex.FetchHealthyEndpoints(tenant_id, cluster_name)

			if err != nil {
				logx.Errorf("QueryUserByApiKeyV2: planeURL=%s, tenant_id=%s, cluster_name=%s, Error=%+v", planeURL, tenant_id, cluster_name, err)

				return nil, err
			}

			user, err := queryUserId(apiKey, hosts)

			if err != nil {
				return nil, err
			}

			entry := cachedUser{user: user}

			if user != nil {
				userCache.SetWithTTL(key, entry, 1, userCacheTTL)
			} else {
				userCache.SetWithTTL(key, entry, 1, userMissTTL)
			}

			return entry, nil
		},
	)

	if err != nil {
		return nil, err
	}

	return v.(cachedUser).clone(), nil
}

const (
	userCacheTTL = 60 * time.Second
	// 查无此 key 也缓存，挡住用无效 key 反复打上游；时间短一些，新建的 key 能较快生效
	userMissTTL = 10 * time.Second
)

// user 为 nil 表示上游查无此 apiKey
type cachedUser struct {
	user *entities.UserInfo
}

// clone 返回副本，调用方修改不会污染缓存
func (c cachedUser) clone() *entities.UserInfo {
	if c.user == nil {
		return nil
	}

	u := *c.user

	return &u
}

var (
	userGroup singleflight.Group
	// apiKey 来自客户端，必须有容量上限，防止随机 key 撑爆内存
	userCache, _ = ristretto.NewCache(
		&ristretto.Config[string, cachedUser]{
			NumCounters: 1e6,
			MaxCost:     1e5, // 每条 cost=1，最多约 10 万条
			BufferItems: 64,
		},
	)
)

// trimBearer 去掉大小写不敏感的 "Bearer " 前缀，保留 apiKey 原始大小写。
func trimBearer(apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)

	if len(apiKey) >= 7 && strings.EqualFold(apiKey[:7], "bearer ") {
		return strings.TrimSpace(apiKey[7:])
	}

	return apiKey
}

var userIdHTTPClient = &http.Client{Timeout: time.Second}

// 每次鉴权最多尝试的 endpoint 数，避免上游整体故障时 ext_authz 长时间阻塞
const queryUserIdMaxAttempts = 3

// queryUserId 按顺序请求健康 endpoint 的 GET /queryUserIdByApikey?apikey=<key>，失败换下一个。
// 期望响应：{"code":200,"data":{"user_id":123,"user_role":"..."}}；user_id 可以是数字或字符串。
// 返回 (nil, nil) 表示上游明确查无此 apikey（code=200 且 user_id 为空）。
func queryUserId(apiKey string, hosts []entities.HostStatus) (*entities.UserInfo, error) {
	if apiKey == "" {
		return nil, nil
	}

	if len(hosts) == 0 {
		return nil, errors.New("queryUserId: no healthy endpoint")
	}

	var lastErr error

	for i, h := range hosts {
		if i >= queryUserIdMaxAttempts {
			break
		}

		sa := h.Address.SocketAddress
		reqURL := fmt.Sprintf("http://%s/queryUserIdByApikey?apikey=%s", net.JoinHostPort(sa.Address, strconv.Itoa(sa.PortValue)), url.QueryEscape(apiKey))

		user, err := requestUserId(reqURL, apiKey)

		if err != nil {
			logx.Errorf("queryUserId: endpoint=%s, Error=%+v", reqURL, err)
			lastErr = err

			continue
		}

		return user, nil
	}

	return nil, lastErr
}

func requestUserId(reqURL string, apiKey string) (*entities.UserInfo, error) {
	resp, err := userIdHTTPClient.Get(reqURL)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}

	var envelope struct {
		Code int `json:"code"`
		// Msg  string `json:"msg"`
		Data struct {
			UserID   json.Number `json:"user_id"`
			UserRole string      `json:"user_role"`
		} `json:"data"`
	}

	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()

	if err := dec.Decode(&envelope); err != nil {
		return nil, err
	}

	if envelope.Code != 200 {
		return nil, fmt.Errorf("code=%d", envelope.Code)
	}

	userID := envelope.Data.UserID.String()

	if userID == "" || userID == "0" {
		return nil, nil
	}

	return &entities.UserInfo{
		UserID:   userID,
		ApiKEY:   apiKey,
		UserRole: envelope.Data.UserRole,
	}, nil
}
