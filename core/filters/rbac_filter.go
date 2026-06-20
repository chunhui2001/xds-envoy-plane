package filters

import (
	"strconv"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	rbacv3http "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	rbacv3network "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/rbac/v3"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

// 用户浏览器
//
//	│  (真实 IP 在 CF-Connecting-IP header 里)
//	▼
//
// Cloudflare CDN  ← TCP 连接对端，DOWNSTREAM_REMOTE_ADDRESS = Cloudflare IP
//
//	│
//	▼
//
// Envoy bootstrap_listener
//
//	│
//	├── [Network 层] RBAC network filter
//	│     检查 DOWNSTREAM_REMOTE_ADDRESS
//	│     action: ALLOW，只放行 Cloudflare IP 段     ← 你已有的白名单
//	│
//	└── [HTTP 层] RBAC HTTP filter
//	      检查 CF-Connecting-IP header
//	      action: DENY，封禁特定用户 IP              ← 黑名单加在这里
func RbacNetworkFilter(networkRbacAllow string) *listenerv3.Filter {
	_rbac := &rbacv3network.RBAC{
		StatPrefix: "rbac_",
		Rules: &rbacconfigv3.RBAC{
			Action: rbacconfigv3.RBAC_ALLOW,
			Policies: map[string]*rbacconfigv3.Policy{
				"cloudflare_allow": {
					Permissions: []*rbacconfigv3.Permission{
						{
							Rule: &rbacconfigv3.Permission_Any{Any: true},
						},
					},
					Principals: cfCIDRs(networkRbacAllow),
				},
			},
		},
	}

	return &listenerv3.Filter{
		Name: "envoy.filters.network.rbac",
		ConfigType: &listenerv3.Filter_TypedConfig{
			TypedConfig: utils.MustAny(
				_rbac,
			),
		},
	}
}

// jwt_authn -> ext_authz -> rbac -> router
// RBAC 常见用途
// 1. 按路径限制
// 2. 按 header 限制
// 3. 按 IP 白名单
// 4. 按 method 限制
// 5. 基于认证结果做授权
// 含义一般是：
// 前面的 filter 先把身份信息补齐
// rbac 根据这些信息决定放不放
func RbacHTTPFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.rbac",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(
				&rbacv3http.RBAC{
					Rules: &rbacconfigv3.RBAC{
						Action: rbacconfigv3.RBAC_ALLOW,
						Policies: map[string]*rbacconfigv3.Policy{
							"allow-all": {
								Permissions: []*rbacconfigv3.Permission{
									{
										Rule: &rbacconfigv3.Permission_Any{
											Any: true,
										},
									},
								},
								Principals: []*rbacconfigv3.Principal{
									{
										Identifier: &rbacconfigv3.Principal_Any{
											Any: true,
										},
									},
								},
							},
							"deny-all": {
								Permissions: []*rbacconfigv3.Permission{
									{
										Rule: &rbacconfigv3.Permission_Any{
											Any: true,
										},
									},
								},
								Principals: []*rbacconfigv3.Principal{
									{
										Identifier: &rbacconfigv3.Principal_Any{
											Any: true,
										},
									},
								},
							},
							// "allow-real-client-ip": {
							// 	Permissions: []*rbacconfigv3.Permission{
							// 		{
							// 			Rule: &rbacconfigv3.Permission_Any{
							// 				Any: true,
							// 			},
							// 		},
							// 	},
							// 	Principals: []*rbacconfigv3.Principal{
							// 		{
							// 			Identifier: &rbacconfigv3.Principal_RemoteIp{
							// 				RemoteIp: &corev3.CidrRange{
							// 					AddressPrefix: "127.0.0.1",
							// 					PrefixLen: &wrapperspb.UInt32Value{
							// 						Value: 32,
							// 					},
							// 				},
							// 			},
							// 		},
							// 	},
							// },
						},
					},
				},
			),
		},
	}
}

// # https://www.cloudflare.com/ips-v4
// 173.245.48.0/20
// 103.21.244.0/22
// 103.22.200.0/22
// 103.31.4.0/22
// 141.101.64.0/18
// 108.162.192.0/18
// 190.93.240.0/20
// 188.114.96.0/20
// 197.234.240.0/22
// 198.41.128.0/17
// 162.158.0.0/15
// 104.16.0.0/13
// 104.24.0.0/14
// 172.64.0.0/13
// 131.0.72.0/22

// # https://www.cloudflare.com/ips-v6
// 2400:cb00::/32
// 2606:4700::/32
// 2803:f800::/32
// 2405:b500::/32
// 2405:8100::/32
// 2a06:98c0::/29
// 2c0f:f248::/32
func cfCIDRs(ipRange string) []*rbacconfigv3.Principal {
	if ipRange == "" {
		return []*rbacconfigv3.Principal{
			{
				Identifier: &rbacconfigv3.Principal_Any{
					Any: true,
				},
			},
		}
	}

	_ip_range := strings.SplitSeq(ipRange, "\n")
	_principals := make([]*rbacconfigv3.Principal, 0)

	for ip := range _ip_range {
		if strings.HasPrefix(ip, "#") {
			continue
		}

		_ip := strings.TrimSpace(ip)

		if _ip == "" {
			continue
		}

		_string := strings.Split(_ip, "/")

		if len(_string) != 2 {
			logx.Infof("bad ip: val=%s", _ip)

			continue
		}

		v, err := strconv.ParseUint(_string[1], 10, 32)

		if err != nil {
			continue
		}

		_principals = append(
			_principals,
			remoteIP(_string[0], uint32(v)),
		)
	}

	if len(_principals) == 0 {

		_principals = append(
			_principals,
			remoteIP("0.0.0.0", 0),
		)
	}

	return _principals
}

func remoteIP(ip string, mask uint32) *rbacconfigv3.Principal {
	return &rbacconfigv3.Principal{
		Identifier: &rbacconfigv3.Principal_RemoteIp{
			RemoteIp: &corev3.CidrRange{
				AddressPrefix: ip,
				PrefixLen: &wrapperspb.UInt32Value{
					Value: mask,
				},
			},
		},
	}
}
