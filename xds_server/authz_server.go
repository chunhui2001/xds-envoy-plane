package xds_server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
	"xds-envoy-plane/service"
)

func NewAuthorizationServer(port int) *AuthorizationServer {
	if port == 0 {
		return nil
	}

	log.Printf("🖥️  sidecar ExtAuthz gRPC server listening on %d", port)

	return &AuthorizationServer{}
}

type AuthorizationServer struct {
	authv3.UnimplementedAuthorizationServer
}

func (s *AuthorizationServer) Check(
	ctx context.Context,
	req *authv3.CheckRequest,
) (*authv3.CheckResponse, error) {
	// principal := attrs.GetSource().GetPrincipal() // mTLS 身份（SPIFFE）
	authority := ""
	path := ""
	attrs := req.GetAttributes()

	if attrs != nil {
		httpReq := attrs.GetRequest().GetHttp()

		if httpReq != nil {
			authority = httpReq.GetHeaders()[":authority"]
		}

		path = httpReq.Path
	}

	userInfo, err := applyUserInfo(req)

	if utils.SampleLog(100) {
		logx.Infof("authority=%s, userId=%s, userRole=%s, userToken=%s, apiKey=%s, service=%s, path=%s", authority, userInfo.UserID, userInfo.UserRole, userInfo.UserToken, userInfo.ApiKEY, userInfo.Cluster.ServiceName, path)
	}

	if err != nil {

		return deny(err.Error(), userInfo, 401)
	}

	return allow(userInfo)
}

func applyUserInfo(req *authv3.CheckRequest) (*entities.UserInfo, error) {
	attrs := req.GetAttributes()

	if attrs == nil {
		return &entities.UserInfo{
			UserRole: "role_anonymous",
		}, nil
	}

	httpReq := attrs.GetRequest().GetHttp()

	path := httpReq.GetHeaders()[":path"]
	user_token := httpReq.GetHeaders()["authorization"]
	network := httpReq.GetHeaders()["network"]

	if user_token == "" {
		user_token = httpReq.GetHeaders()["api-key"]
	}

	if user_token == "" {
		user_token = httpReq.GetHeaders()["x-api-key"]
	}

	userInfo := &entities.UserInfo{
		UserID:   "0",
		ApiKEY:   user_token,
		Network:  network,
		UserRole: "role_anonymous",
		Cluster:  &entities.ClusterSpen{},
	}

	md := attrs.GetRouteMetadataContext().GetFilterMetadata() // 元数据

	meta, ok := md["als.access_log.rt"]

	if !ok {
		return userInfo, nil
	}

	fields := meta.GetFields()

	if val, ok := fields["tenant_id"]; ok {
		userInfo.Cluster.TenantID = val.GetStringValue()
	}

	if val, ok := fields["cluster_name"]; ok {
		userInfo.Cluster.ClusterName = val.GetStringValue()
	}

	if val, ok := fields["service_name"]; ok {
		userInfo.Cluster.ServiceName = val.GetStringValue()
	}

	if val, ok := fields["enable_authz"]; ok {
		userInfo.Cluster.EnableAuthz = val.GetBoolValue()
	} else {
		userInfo.Cluster.EnableAuthz = false
	}

	if val, ok := fields["http_auth_uname"]; ok {
		userInfo.Cluster.HttpAuthUname = val.GetStringValue()
	}

	if val, ok := fields["http_auth_passd"]; ok {
		userInfo.Cluster.HttpAuthPassd = val.GetStringValue()
	}

	if userInfo.Cluster.ServiceName == "infura_service" && userInfo.ApiKEY == "" {
		// /eth-mainnet-full/ddd
		// /eth-mainnet-full/ddd?asdf=asd
		// /{network}/{apiKey}?asdf=asd
		u, _ := url.Parse(path)

		re := regexp.MustCompile(`^/v5/([^/]+)/([^/]+)/?(.*)`)
		matches := re.FindStringSubmatch(u.Path)

		if len(matches) < 3 {
			return userInfo, errors.New("401 Unauthorized")
		}

		userInfo.Network = matches[1]
		userInfo.ApiKEY = matches[2]
	}

	if userInfo.Cluster.EnableAuthz && userInfo.ApiKEY == "" {

		return userInfo, errors.New("401 Unauthorized")
	}

	if userInfo.ApiKEY != "" {
		// 根据 apiKey 查询 userid
		if user, err := service.QueryUserByApiKeyV2(userInfo.ApiKEY, userInfo.Cluster.TenantID, userInfo.Cluster.ClusterName); err != nil {

			return userInfo, errors.New("401 Unauthorized")
		} else if user != nil {
			if userInfo.Cluster.ServiceName == "infura_service" && userInfo.Network == "" {

				return userInfo, errors.New("401 Unauthorized")
			}

			if userInfo.Cluster.ServiceName == "infura_service" && !strings.HasPrefix(userInfo.Network, ":::") {

				return userInfo, errors.New("401 Unauthorized")
			}

			userInfo.Network = strings.TrimPrefix(userInfo.Network, ":::")

			// 验证用户对当前链是否具有权限
			// TODO
			// ...
			userInfo.UserID = user.UserID
			userInfo.UserRole = user.UserRole

			if strings.Contains(user.UserRole, "r_internal_user") {
				userInfo.LbRole = "internal"
			}
		} else {

			return userInfo, errors.New("401 Unauthorized")
		}
	}

	return userInfo, nil
}

func allow(userInfo *entities.UserInfo) (*authv3.CheckResponse, error) {
	_headers := make([]*corev3.HeaderValueOption, 0)

	_func := func(key, val string) *corev3.HeaderValueOption {

		return &corev3.HeaderValueOption{
			Header: &corev3.HeaderValue{
				Key:   key,
				Value: val,
			},
			AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD, // 覆盖而不是追加
		}
	}

	_headers = append(
		_headers,
		_func("x-user-role", userInfo.UserRole),
	)

	if userInfo.UserID != "0" {
		_headers = append(
			_headers,
			_func("x-user-id", userInfo.UserID),
		)
	}

	if userInfo.ApiKEY != "" {
		_headers = append(
			_headers,
			_func("x-api-key", userInfo.ApiKEY),
		)
	}

	if userInfo.LbRole != "" {
		_headers = append(
			_headers,
			_func("x-lb-role", userInfo.LbRole),
		)
	}

	if userInfo.Cluster != nil {
		if userInfo.Cluster.HttpAuthUname != "" {
			_s1 := fmt.Sprintf("%s:%s", userInfo.Cluster.HttpAuthUname, userInfo.Cluster.HttpAuthPassd)
			_s2 := base64.StdEncoding.EncodeToString([]byte(_s1))

			_headers = append(
				_headers,
				_func("Authorization", fmt.Sprintf("Basic %s", _s2)),
			)
		}
	}

	return &authv3.CheckResponse{
		Status: &status.Status{
			Code: int32(codes.OK),
		},
		DynamicMetadata: &structpb.Struct{
			Fields: map[string]*structpb.Value{
				"user_id":      structpb.NewStringValue(userInfo.UserID),
				"user_role":    structpb.NewStringValue(userInfo.UserRole),
				"service_name": structpb.NewStringValue(userInfo.Cluster.ServiceName),
			},
		},
		HttpResponse: &authv3.CheckResponse_OkResponse{
			OkResponse: &authv3.OkHttpResponse{
				Headers: _headers,
			},
		},
	}, nil
}

func deny(msg string, userInfo *entities.UserInfo, code int32) (*authv3.CheckResponse, error) {
	return &authv3.CheckResponse{
		Status: &status.Status{
			Code: int32(codes.PermissionDenied),
		},
		DynamicMetadata: &structpb.Struct{
			Fields: map[string]*structpb.Value{
				"user_id":      structpb.NewStringValue(userInfo.UserID),
				"user_role":    structpb.NewStringValue(userInfo.UserRole),
				"service_name": structpb.NewStringValue(userInfo.Cluster.ServiceName),
			},
		},
		HttpResponse: &authv3.CheckResponse_DeniedResponse{
			DeniedResponse: &authv3.DeniedHttpResponse{
				Headers: []*corev3.HeaderValueOption{
					{
						Header: &corev3.HeaderValue{
							Key:   "x-user-role",
							Value: userInfo.UserRole,
						},
						AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD, // 覆盖而不是追加
					},
				},
				Status: &typev3.HttpStatus{
					// Code: typev3.StatusCode_Forbidden,
					Code: typev3.StatusCode(code),
				},
				Body: msg,
			},
		},
	}, nil
}
