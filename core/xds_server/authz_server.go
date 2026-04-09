package xds_server

import (
	"context"
	"errors"
	"log"
	"net/url"
	"regexp"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/utils"
)

func NewAuthorizationServer(port int) *AuthorizationServer {
	log.Printf("🖥️  AuthorizationServer listening on %d", port)

	return &AuthorizationServer{}
}

type UserInfo struct {
	Principal string
	Service   string
	UserID    string
	ApiKEY    string
	UserToken string
	UserRole  string
	Path      string
	Authority string
}

type AuthorizationServer struct {
	authv3.UnimplementedAuthorizationServer
}

func (s *AuthorizationServer) Check(
	ctx context.Context,
	req *authv3.CheckRequest,
) (*authv3.CheckResponse, error) {
	userInfo, err := applyUserInfo(req)

	if utils.SampleLog(100) {
		logx.Infof("principal=%s, authority=%s, userId=%s, userRole=%s, userToken=%s, apiKey=%s, service=%s, path=%s", userInfo.Principal, userInfo.Authority, userInfo.UserID, userInfo.UserRole, userInfo.UserToken, userInfo.ApiKEY, userInfo.Service, userInfo.Path)
	}

	if err != nil {

		return deny(err.Error(), userInfo, 401)
	}

	return allow(userInfo)
}

func applyUserInfo(req *authv3.CheckRequest) (*UserInfo, error) {
	attrs := req.GetAttributes()

	if attrs == nil {
		return &UserInfo{
			UserRole: "role_anonymous",
		}, nil
	}

	headers := map[string]string{}
	httpReq := attrs.GetRequest().GetHttp()

	if httpReq != nil {
		headers = httpReq.GetHeaders()
	}

	principal := attrs.GetSource().GetPrincipal() // mTLS 身份（SPIFFE）

	// path := httpReq.Path
	path := httpReq.GetHeaders()[":path"]
	user_token := httpReq.GetHeaders()["authorization"]
	authority := headers[":authority"]

	userInfo := &UserInfo{
		UserToken: user_token,
		Principal: principal,
		Path:      path,
		Authority: authority,
		UserRole:  "role_anonymous",
	}

	md := attrs.GetRouteMetadataContext().GetFilterMetadata() // 元数据

	meta, ok := md["als.access_log.rt"]

	if !ok {
		return userInfo, nil
	}

	fields := meta.GetFields()
	userInfo.Service = fields["service_name"].GetStringValue()

	if userInfo.Service == "infura_service" {
		// /eth-mainnet-full/ddd
		// /eth-mainnet-full/ddd?asdf=asd
		// /{chainType}/{apiKey}?asdf=asd
		u, _ := url.Parse(path)

		re := regexp.MustCompile(`^/([^/]+)/([^/]+)$`)
		matches := re.FindStringSubmatch(u.Path)

		if len(matches) != 3 {

			return userInfo, errors.New("401 Unauthorized")
		}

		// chainType := matches[1]
		userInfo.ApiKEY = matches[2]
	}

	if userInfo.ApiKEY != "" {
		// 根据 apiKey 查询 userid
		userInfo.UserRole = "role_normal"
	}

	if userInfo.UserToken != "" {
		// 根据 userToken 查询 userid
		// 根据jwt验证用户并查询用户角色, 由上游服务根据角色验证
		// TODO
		userInfo.UserRole = "role_normal"
	}

	return userInfo, nil
}

func allow(userInfo *UserInfo) (*authv3.CheckResponse, error) {
	return &authv3.CheckResponse{
		Status: &status.Status{
			Code: int32(codes.OK),
		},
		DynamicMetadata: &structpb.Struct{
			Fields: map[string]*structpb.Value{
				"user_role":    structpb.NewStringValue(userInfo.UserRole),
				"service_name": structpb.NewStringValue(userInfo.Service),
			},
		},
		HttpResponse: &authv3.CheckResponse_OkResponse{
			OkResponse: &authv3.OkHttpResponse{
				Headers: []*corev3.HeaderValueOption{
					{
						Header: &corev3.HeaderValue{
							Key:   "x-user-role",
							Value: userInfo.UserRole,
						},
						AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD, // 覆盖而不是追加
					},
					{
						Header: &corev3.HeaderValue{
							Key:   "x-user-token",
							Value: userInfo.UserToken,
						},
						AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
					},
					{
						Header: &corev3.HeaderValue{
							Key:   "x-api-key",
							Value: userInfo.ApiKEY,
						},
						AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
					},
				},
			},
		},
	}, nil
}

func deny(msg string, userInfo *UserInfo, code int32) (*authv3.CheckResponse, error) {
	return &authv3.CheckResponse{
		Status: &status.Status{
			Code: int32(codes.PermissionDenied),
		},
		DynamicMetadata: &structpb.Struct{
			Fields: map[string]*structpb.Value{
				"user_role":    structpb.NewStringValue(userInfo.UserRole),
				"service_name": structpb.NewStringValue(userInfo.Service),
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
