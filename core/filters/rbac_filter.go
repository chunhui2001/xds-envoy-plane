package filters

import (
	"xds-envoy-plane/pkg/utils"

	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
)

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
				&rbacv3.RBAC{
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
