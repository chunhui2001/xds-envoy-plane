package filters

import (
	"strconv"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	rbacv3http "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	rbacv3network "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/rbac/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"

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
//
// TCP / L4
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

func RbacHTTPFilterDenyBlacklist(blockUserIps string) *hcmpb.HttpFilter {
	var blacklistPrincipals []*rbacconfigv3.Principal

	if blockUserIps != "" {
		ips := strings.Split(blockUserIps, "\n")

		for _, ip := range ips {
			ip = strings.TrimSpace(ip)

			if ip == "" || strings.HasPrefix(ip, "#") {
				continue
			}

			blacklistPrincipals = append(blacklistPrincipals,
				&rbacconfigv3.Principal{
					Identifier: &rbacconfigv3.Principal_Header{
						Header: &routepb.HeaderMatcher{
							Name: "cf-connecting-ip",
							HeaderMatchSpecifier: &routepb.HeaderMatcher_StringMatch{
								StringMatch: &matcherv3.StringMatcher{
									MatchPattern: &matcherv3.StringMatcher_Exact{
										Exact: ip,
									},
								},
							},
						},
					},
				},
			)
		}
	}

	rbac := &rbacconfigv3.RBAC{
		// 🚨 DENY：命中即拒绝
		Action: rbacconfigv3.RBAC_DENY,

		Policies: map[string]*rbacconfigv3.Policy{
			"deny-blacklist": {
				Permissions: []*rbacconfigv3.Permission{
					{Rule: &rbacconfigv3.Permission_Any{Any: true}},
				},
				Principals: blacklistPrincipals,
			},
		},
	}

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.rbac",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&rbacv3http.RBAC{
				Rules: rbac,
			}),
		},
	}
}

func RbacHTTPFilterAllowCloudflare(httpRbacAllow string) *hcmpb.HttpFilter {
	rbac := &rbacconfigv3.RBAC{
		// ✔ ALLOW：白名单入口
		Action: rbacconfigv3.RBAC_ALLOW,

		Policies: map[string]*rbacconfigv3.Policy{
			"allow-cloudflare": {
				Permissions: []*rbacconfigv3.Permission{
					{Rule: &rbacconfigv3.Permission_Any{Any: true}},
				},
				Principals: cfCIDRs(httpRbacAllow),
			},
		},
	}

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.rbac",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&rbacv3http.RBAC{Rules: rbac}),
		},
	}
}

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
			logx.Infof("bad ip: val=%s", _ip)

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
