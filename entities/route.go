package entities

type RoutesConfigDump struct {
	Type                string               `json:"@type"`
	StaticRouteConfigs  []StaticRouteConfig  `json:"static_route_configs"`
	DynamicRouteConfigs []DynamicRouteConfig `json:"dynamic_route_configs"`
}
type StaticRouteConfig struct {
	RouteConfig RouteConfiguration `json:"route_config"`
	LastUpdated string             `json:"last_updated"`
}

type DynamicRouteConfig struct {
	VersionInfo string             `json:"version_info"`
	RouteConfig RouteConfiguration `json:"route_config"`
	LastUpdated string             `json:"last_updated"`
}

type RouteConfiguration struct {
	Type            string        `json:"@type"`
	Name            string        `json:"name"`
	ListenerName    string        `json:"listener_name"`
	ListenerAddress string        `json:"listener_address"`
	VirtualHosts    []VirtualHost `json:"virtual_hosts"`
}

type VirtualHost struct {
	Name    string   `json:"name"`
	Domains []string `json:"domains"`
	Routes  []Route  `json:"routes"`
}

type Route struct {
	Match                *RouteMatch                    `json:"match,omitempty"`
	Route                *RouteAction                   `json:"route,omitempty"`
	DirectResponse       *DirectResponse                `json:"direct_response,omitempty"`
	Metadata             *Metadata                      `json:"metadata,omitempty"`
	ResponseHeadersToAdd []HeaderToAdd                  `json:"response_headers_to_add,omitempty"`
	TypedPerFilterConfig map[string]RBACPerRouteWrapper `json:"typed_per_filter_config,omitempty"`
}

type RouteMatch struct {
	Path            string           `json:"path,omitempty"`
	Prefix          string           `json:"prefix,omitempty"`
	Headers         any              `json:"headers,omitempty"`
	Grpc            any              `json:"grpc,omitempty"`
	RuntimeFraction *RuntimeFraction `json:"runtime_fraction,omitempty"`
}

type RouteAction struct {
	Cluster          string `json:"cluster,omitempty"`
	WeightedClusters *struct {
		Clusters []struct {
			Name   string `json:"name,omitempty"`
			Weight uint32 `json:"weight,omitempty"`
		} `json:"clusters,omitempty"`
	} `json:"weighted_clusters,omitempty"`
	HostRewriteLiteral    string         `json:"host_rewrite_literal,omitempty"`
	PrefixRewrite         string         `json:"prefix_rewrite,omitempty"`
	Timeout               string         `json:"timeout,omitempty"`
	RetryPolicy           *RetryPolicy   `json:"retry_policy,omitempty"`
	RateLimits            []RateLimit    `json:"rate_limits,omitempty"`
	RequestMirrorPolicies []MirrorPolicy `json:"request_mirror_policies,omitempty"`
	RegexRewrite          *RegexRewrite  `json:"regex_rewrite,omitempty"`
}

type DirectResponse struct {
	Status int         `json:"status"`
	Body   *InlineBody `json:"body,omitempty"`
}

type InlineBody struct {
	InlineString string `json:"inline_string"`
}

type RetryPolicy struct {
	RetryOn       string `json:"retry_on"`
	NumRetries    int    `json:"num_retries"`
	PerTryTimeout string `json:"per_try_timeout"`
}
type RateLimit struct {
	Actions []RateLimitAction `json:"actions"`
}

type RateLimitAction struct {
	GenericKey     *GenericKey     `json:"generic_key,omitempty"`
	RequestHeaders *RequestHeaders `json:"request_headers,omitempty"`
}

type GenericKey struct {
	DescriptorValue string `json:"descriptor_value"`
	DescriptorKey   string `json:"descriptor_key,omitempty"`
}

type RequestHeaders struct {
	HeaderName    string `json:"header_name"`
	DescriptorKey string `json:"descriptor_key"`
}

type MirrorPolicy struct {
	Cluster         string           `json:"cluster"`
	RuntimeFraction *RuntimeFraction `json:"runtime_fraction,omitempty"`
}

type RuntimeFraction struct {
	DefaultValue FractionalPercent `json:"default_value"`
}

type FractionalPercent struct {
	Numerator int `json:"numerator"`
}
type RegexRewrite struct {
	Pattern      RegexPattern `json:"pattern"`
	Substitution string       `json:"substitution"`
}

type RegexPattern struct {
	Regex string `json:"regex"`
}

type Metadata struct {
	FilterMetadata map[string]map[string]any `json:"filter_metadata"`
}

type HeaderToAdd struct {
	Header Header `json:"header"`
	Append bool   `json:"append"`
}

type Header struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type RBACPerRouteWrapper struct {
	Type string        `json:"@type"`
	RBAC *RBACPerRoute `json:"rbac,omitempty"`
}

type RBACPerRoute struct {
	Rules *RBACRules `json:"rules,omitempty"`
}

type RBACRules struct {
	Policies map[string]RBACPolicy `json:"policies"`
}

type RBACPolicy struct {
	Permissions []map[string]any `json:"permissions"`
	Principals  []map[string]any `json:"principals"`
}
