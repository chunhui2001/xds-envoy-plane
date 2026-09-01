package hcm

import (
	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	filelog "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/file/v3"
	streamv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/stream/v3"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/pkg/utils"
)

const stdoutAccessLogFormat = `[%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%] "%REQ(:METHOD)% %REQ(X-ENVOY-ORIGINAL-PATH?:PATH)% %PROTOCOL%" %RESPONSE_CODE% %RESPONSE_FLAGS% %RESPONSE_CODE_DETAILS% TX:%BYTES_RECEIVED% RX:%BYTES_SENT% %DURATION%ms %RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)% "X-FORWARDED-FOR:%REQ(X-FORWARDED-FOR)%" "DOWNSTREAM_REMOTE_ADDRESS:[%DOWNSTREAM_REMOTE_ADDRESS%]" "AUTHORITY:%REQ(:AUTHORITY)%" "UPSTREAM_HOST:%UPSTREAM_HOST%"` + "\r\n"

func hcmAccessLogs(listenerName string, filterNames []string) []*accesslogv3.AccessLog {
	logs := make([]*accesslogv3.AccessLog, 0, 3)

	if filters.HasAlsSidecar(filterNames) {
		logs = append(logs, filters.AccessLogALS())
	}

	if filters.HasAlsLogStdout(filterNames) {
		logs = append(logs, accessLogStdout())
	}

	if filters.HasAlsLogFile(filterNames) {
		logs = append(logs, accessLogFile(listenerName))
	}

	return logs
}

func typedAccessLog(name string, cfg proto.Message) *accesslogv3.AccessLog {
	return &accesslogv3.AccessLog{
		Name: name,
		ConfigType: &accesslogv3.AccessLog_TypedConfig{
			TypedConfig: utils.MustAny(cfg),
		},
	}
}

func accessLogStdout() *accesslogv3.AccessLog {
	return typedAccessLog("envoy.access_loggers.stdout", &streamv3.StdoutAccessLog{
		AccessLogFormat: &streamv3.StdoutAccessLog_LogFormat{
			LogFormat: textFormat(stdoutAccessLogFormat),
		},
	})
}

func accessLogFile(listenerName string) *accesslogv3.AccessLog {
	return typedAccessLog("envoy.access_loggers.file", &filelog.FileAccessLog{
		Path: utils.EnvoyLogFile("envoy_" + listenerName + "_access.log"),
		AccessLogFormat: &filelog.FileAccessLog_LogFormat{
			LogFormat: jsonFormat(fileAccessLogFields(listenerName)),
		},
	})
}

func fileAccessLogFields(listenerName string) map[string]string {
	return map[string]string{
		"@timestamp":                "%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%",
		"method":                    "%REQ(:METHOD)%",
		"path":                      "%REQ(X-ENVOY-ORIGINAL-PATH?:PATH)%",
		"protocol":                  "%PROTOCOL%",
		"response_code":             "%RESPONSE_CODE%",
		"response_flags":            "%RESPONSE_FLAGS%",
		"response_code_details":     "%RESPONSE_CODE_DETAILS%",
		"x_forwarded_for":           "%REQ(X-FORWARDED-FOR)%",
		"DOWNSTREAM_REMOTE_ADDRESS": "%DOWNSTREAM_REMOTE_ADDRESS%",
		"duration_ms":               "%DURATION%",
		"upstream_host":             "%UPSTREAM_HOST%",
		"route_name":                "%ROUTE_NAME%",
		"upstream_cluster":          "%UPSTREAM_CLUSTER%",
		"listener_name":             listenerName,
	}
}

func textFormat(s string) *corev3.SubstitutionFormatString {
	return &corev3.SubstitutionFormatString{
		Format: &corev3.SubstitutionFormatString_TextFormatSource{
			TextFormatSource: &corev3.DataSource{
				Specifier: &corev3.DataSource_InlineString{InlineString: s},
			},
		},
	}
}

func jsonFormat(fields map[string]string) *corev3.SubstitutionFormatString {
	out := make(map[string]*structpb.Value, len(fields))

	for k, v := range fields {
		out[k] = structpb.NewStringValue(v)
	}

	return &corev3.SubstitutionFormatString{
		Format: &corev3.SubstitutionFormatString_JsonFormat{
			JsonFormat: &structpb.Struct{Fields: out},
		},
	}
}
