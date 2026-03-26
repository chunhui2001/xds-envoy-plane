package entities

import (
	"time"
)

// ListenersConfigDump represents the top-level structure
type ListenersConfigDump struct {
	Type             string            `json:"@type"`
	VersionInfo      string            `json:"version_info"`
	StaticListeners  []StaticListener  `json:"static_listeners"`
	DynamicListeners []DynamicListener `json:"dynamic_listeners"`
}

// StaticListener represents a static listener
type StaticListener struct {
	Listener    Listener  `json:"listener"`
	LastUpdated time.Time `json:"last_updated"`
}

// DynamicListener represents a dynamic listener
type DynamicListener struct {
	Name        string         `json:"name"`
	ActiveState *ListenerState `json:"active_state,omitempty"`
	// Could also have draining_state, warming_state if needed
}

// ListenerState represents the state of a dynamic listener
type ListenerState struct {
	VersionInfo string    `json:"version_info"`
	Listener    Listener  `json:"listener"`
	LastUpdated time.Time `json:"last_updated"`
}

// Listener represents an Envoy listener
type Listener struct {
	Type                          string        `json:"@type,omitempty"`
	Name                          string        `json:"name"`
	Address                       Address       `json:"address"`
	FilterChains                  []FilterChain `json:"filter_chains"`
	PerConnectionBufferLimitBytes int64         `json:"per_connection_buffer_limit_bytes,omitempty"`
	EnableReusePort               bool          `json:"enable_reuse_port,omitempty"`
}

// // Address represents the listener address
// type Address struct {
// 	SocketAddress SocketAddress `json:"socket_address"`
// }

// // SocketAddress represents a socket address
// type SocketAddress struct {
// 	Address   string `json:"address"`
// 	PortValue int    `json:"port_value"`
// }

// FilterChain represents a filter chain
type FilterChain struct {
	Filters []Filter `json:"filters"`
}

// Filter represents a network filter
type Filter struct {
	Name        string      `json:"name"`
	TypedConfig TypedConfig `json:"typed_config"`
}

// TypedConfig is a generic holder for typed configuration
type TypedConfig struct {
	Type string `json:"@type"`
	// HttpConnectionManager specific fields
	StatPrefix           string                `json:"stat_prefix,omitempty"`
	RouteConfig          *RouteConfig          `json:"route_config,omitempty"`
	RDS                  *RDS                  `json:"rds,omitempty"`
	HTTPFilters          []HTTPFilter          `json:"http_filters,omitempty"`
	HTTP2ProtocolOptions *HTTP2ProtocolOptions `json:"http2_protocol_options,omitempty"`
	AccessLog            []AccessLog           `json:"access_log,omitempty"`
	UseRemoteAddress     bool                  `json:"use_remote_address,omitempty"`
	GenerateRequestID    bool                  `json:"generate_request_id,omitempty"`
	XFFNumTrustedHops    int                   `json:"xff_num_trusted_hops,omitempty"`
	UpgradeConfigs       []UpgradeConfig       `json:"upgrade_configs,omitempty"`
	LocalReplyConfig     *LocalReplyConfig     `json:"local_reply_config,omitempty"`
}

// RouteConfig represents a route configuration
type RouteConfig struct {
	Name         string        `json:"name"`
	VirtualHosts []VirtualHost `json:"virtual_hosts"`
}

// // VirtualHost represents a virtual host
// type VirtualHost struct {
// 	Name    string   `json:"name"`
// 	Domains []string `json:"domains"`
// 	Routes  []Route  `json:"routes"`
// }

// // Route represents a route
// type Route struct {
// 	Match                Match               `json:"match"`
// 	DirectResponse       *DirectResponse     `json:"direct_response,omitempty"`
// 	ResponseHeadersToAdd []HeaderValueOption `json:"response_headers_to_add,omitempty"`
// }

// Match represents route matching criteria
type Match struct {
	Prefix string `json:"prefix,omitempty"`
}

// // DirectResponse represents a direct response
// type DirectResponse struct {
// 	Status int           `json:"status"`
// 	Body   *ResponseBody `json:"body,omitempty"`
// }

// ResponseBody represents the response body
type ResponseBody struct {
	InlineString string `json:"inline_string,omitempty"`
}

// HeaderValueOption represents a header to add
type HeaderValueOption struct {
	Header Header `json:"header"`
	Append *bool  `json:"append,omitempty"`
}

// // Header represents a header key-value pair
// type Header struct {
// 	Key   string `json:"key"`
// 	Value string `json:"value"`
// }

// RDS represents Route Discovery Service configuration
type RDS struct {
	ConfigSource    ConfigSource `json:"config_source"`
	RouteConfigName string       `json:"route_config_name"`
}

// ConfigSource represents a configuration source
type ConfigSource struct {
	ADS struct{} `json:"ads,omitempty"`
}

// HTTPFilter represents an HTTP filter
type HTTPFilter struct {
	Name        string           `json:"name"`
	TypedConfig HTTPFilterConfig `json:"typed_config"`
}

// HTTPFilterConfig represents HTTP filter configuration
type HTTPFilterConfig struct {
	Type string `json:"@type"`
	// ExtAuthz specific fields
	GRPCService                    *GRPCService `json:"grpc_service,omitempty"`
	IncludePeerCertificate         bool         `json:"include_peer_certificate,omitempty"`
	TransportAPIVersion            string       `json:"transport_api_version,omitempty"`
	RouteMetadataContextNamespaces []string     `json:"route_metadata_context_namespaces,omitempty"`
	// RateLimit specific fields
	Domain           string            `json:"domain,omitempty"`
	Timeout          string            `json:"timeout,omitempty"`
	RateLimitService *RateLimitService `json:"rate_limit_service,omitempty"`
}

// GRPCService represents a gRPC service
type GRPCService struct {
	EnvoyGRPC EnvoyGRPC `json:"envoy_grpc"`
}

// EnvoyGRPC represents Envoy gRPC configuration
type EnvoyGRPC struct {
	ClusterName string `json:"cluster_name"`
}

// RateLimitService represents a rate limit service
type RateLimitService struct {
	GRPCService         GRPCService `json:"grpc_service"`
	TransportAPIVersion string      `json:"transport_api_version"`
}

// HTTP2ProtocolOptions represents HTTP/2 protocol options
type HTTP2ProtocolOptions struct {
	MaxConcurrentStreams int `json:"max_concurrent_streams"`
}

// AccessLog represents an access log configuration
type AccessLog struct {
	Name        string          `json:"name"`
	TypedConfig AccessLogConfig `json:"typed_config"`
}

// AccessLogConfig represents access log configuration
type AccessLogConfig struct {
	Type                          string                 `json:"@type"`
	CommonConfig                  *CommonAccessLogConfig `json:"common_config,omitempty"`
	AdditionalRequestHeadersToLog []string               `json:"additional_request_headers_to_log,omitempty"`
}

// CommonAccessLogConfig represents common access log configuration
type CommonAccessLogConfig struct {
	LogName     string      `json:"log_name"`
	GRPCService GRPCService `json:"grpc_service"`
}

// UpgradeConfig represents an upgrade configuration
type UpgradeConfig struct {
	UpgradeType string `json:"upgrade_type"`
}

// LocalReplyConfig represents local reply configuration
type LocalReplyConfig struct {
	Mappers []ResponseMapper `json:"mappers"`
}

// ResponseMapper represents a response mapper
type ResponseMapper struct {
	Filter             FilterMatcher       `json:"filter"`
	StatusCode         int                 `json:"status_code"`
	BodyFormatOverride *TextFormatSource   `json:"body_format_override,omitempty"`
	HeadersToAdd       []HeaderValueOption `json:"headers_to_add,omitempty"`
}

// FilterMatcher represents a filter matcher
type FilterMatcher struct {
	ResponseFlagFilter *ResponseFlagFilter `json:"response_flag_filter,omitempty"`
}

// ResponseFlagFilter represents a response flag filter
type ResponseFlagFilter struct {
	Flags []string `json:"flags"`
}

// TextFormatSource represents a text format source
type TextFormatSource struct {
	TextFormatSource struct {
		InlineString string `json:"inline_string"`
	} `json:"text_format_source"`
}
