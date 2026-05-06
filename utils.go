package caddy_hitkeep_plugin

import (
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// responseWriter is a wrapper around http.ResponseWriter to capture the status of a response, so it can be retrieved by middleware executed after the actual handler
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	if rw.statusCode == 0 {
		rw.statusCode = http.StatusOK
	}
	return rw.ResponseWriter.Write(b)
}

func extractIp(r *http.Request) string {
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		if idx := strings.IndexByte(ip, ','); idx >= 0 {
			ip = ip[:idx]
		}
		return strings.TrimSpace(ip)
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return ip
	}
	return r.RemoteAddr
}

// extractHost returns the request's host without port, preferring X-Forwarded-Host when present so the plugin works behind another proxy.
func extractHost(r *http.Request) string {
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	if idx := strings.IndexByte(host, ','); idx >= 0 {
		host = host[:idx]
	}
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

// extractScheme returns the scheme of the original client request, honoring X-Forwarded-Proto when set (e.g. when Caddy sits behind another proxy).
func extractScheme(r *http.Request) string {
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		if idx := strings.IndexByte(proto, ','); idx >= 0 {
			proto = proto[:idx]
		}
		return strings.TrimSpace(proto)
	}
	if r.TLS != nil {
		return "https"
	}
	if r.URL != nil && r.URL.Scheme != "" {
		return r.URL.Scheme
	}
	return "https"
}

func parsePrimaryLanguage(header string) string {
	if header == "" {
		return ""
	}
	if idx := strings.IndexByte(header, ','); idx >= 0 {
		header = header[:idx]
	}
	if idx := strings.IndexByte(header, ';'); idx >= 0 {
		header = header[:idx]
	}
	return strings.TrimSpace(header)
}

// resolveTrackerVersion returns the plugin's module version if available (e.g. v0.1.0 when built from a tagged release),
// otherwise dev-<vcs date> or just "dev" when no build info is available at all.
func resolveTrackerVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	for _, dep := range bi.Deps {
		if dep != nil && dep.Path == ModulePath && dep.Version != "" && dep.Version != "(devel)" {
			return dep.Version
		}
	}
	if bi.Main.Path == ModulePath && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	for _, s := range bi.Settings {
		if s.Key == "vcs.time" && s.Value != "" {
			if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
				return "dev-" + t.UTC().Format("20060102")
			}
		}
	}
	return "dev"
}
