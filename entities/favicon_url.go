package entities

import (
	"net"
	"net/url"
	"strings"
)

const faviconPath = "/favicon.ico"

func (route Route) IsFavicon() bool {
	if route.Match == nil {
		return false
	}

	return route.Match.Path == faviconPath || route.Match.Prefix == faviconPath
}

func (vh VirtualHost) HasFavicon() bool {
	for i := range vh.Routes {
		if vh.Routes[i].IsFavicon() {
			return true
		}
	}

	return false
}

// FaviconURL is the icon address for this route's listener.
// A domain, with or without a port, is used as written.
// A wildcard bind (0.0.0.0, ::) is replaced with faviconHost, the listeners_outside host.
func (r RouteConfiguration) FaviconURL(faviconHost, protocol string) string {
	host, port, ok := splitListenerHostPort(r.ListenerAddress)
	if !ok {
		return ""
	}

	if !isDomainName(host) && isWildcardBind(host) {
		if faviconHost != "" && !isWildcardBind(faviconHost) {
			host = faviconHost
		} else {
			host = "127.0.0.1"
		}
	}

	return faviconScheme(protocol) + "://" + joinHostPort(host, port) + faviconPath
}

// URLHostname returns the host of an admin URL such as http://10.0.0.8:19901.
func URLHostname(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "--" {
		return ""
	}

	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	return parsed.Hostname()
}

func faviconScheme(protocol string) string {
	if strings.EqualFold(strings.TrimSpace(protocol), "https") {
		return "https"
	}

	return "http"
}

func isWildcardBind(host string) bool {
	switch strings.Trim(host, "[]") {
	case "", "0.0.0.0", "::", "::0":
		return true
	default:
		return false
	}
}

func isDomainName(host string) bool {
	host = strings.Trim(host, "[]")
	if host == "" || isWildcardBind(host) || net.ParseIP(host) != nil {
		return false
	}

	if strings.ContainsAny(host, " /\\") {
		return false
	}

	labels := strings.Split(host, ".")
	hasName := false
	for _, label := range labels {
		if label == "" {
			return false
		}
		for _, r := range label {
			if r < '0' || r > '9' {
				hasName = true
			}
		}
	}

	return hasName
}

func joinHostPort(host, port string) string {
	if port == "" {
		return host
	}

	return net.JoinHostPort(host, port)
}

func splitListenerHostPort(addr string) (host, port string, ok bool) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", "", false
	}

	if h, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		return h, p, true
	}

	// getListenerAddress formats "::" as ":::port".
	if strings.HasPrefix(addr, ":::") && len(addr) > 3 {
		return "::", addr[3:], true
	}

	if isDomainName(addr) {
		return addr, "", true
	}

	return "", "", false
}
