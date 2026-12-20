package http

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/httpguard"
)

func loopbackListener(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) protectRuntime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization := r.Header.Values(headerAuthorization)
		if len(authorization) != 1 || !validBearer(authorization[0], s.localToken) {
			w.Header().Set("WWW-Authenticate", bearerScheme)
			writeProblem(w, protocol.ErrUnauthenticated, "a valid local bearer token is required")
			return
		}
		if !s.trustedRequest(r) {
			writeProblem(w, protocol.ErrForbidden, "request authority is not trusted by this server")
			return
		}
		if s.grant != nil {
			if len(r.Header.Values(headerRealm))+len(r.Header.Values(headerUse)) > 0 {
				writeProblem(w, protocol.ErrForbidden, "workspace readers cannot delegate")
				return
			}
			r = r.WithContext(s.grant.Bind(r.Context()))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) trustedRequest(r *http.Request) bool {
	requestOrigin, trusted := s.requestOrigin(r)
	if !trusted {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 {
		return false
	}
	u, bare := bareOriginURL(origins[0])
	if !bare {
		return false
	}
	origin, err := httpguard.NewOrigin(u)
	return (err == nil && origin == requestOrigin) || slices.Contains(s.corsOrigins, origins[0])
}

const (
	wildcardOrigin = "*"
	// Browsers serialize an origin with no host as "null" (RFC 6454).
	opaqueOrigin = "null"
)

func bareOriginURL(value string) (*url.URL, bool) {
	if value == "" || value == wildcardOrigin || value == opaqueOrigin {
		return nil, false
	}
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || strings.ContainsRune(value, '#') {
		return nil, false
	}
	return u, true
}

// The auth-scheme is case-insensitive (RFC 9110 §11.1); the token is compared
// in constant time.
func validBearer(header, expected string) bool {
	scheme, credentials, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, bearerScheme) {
		return false
	}
	got := strings.TrimSpace(credentials)
	if got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func (s *Server) requestOrigin(r *http.Request) (httpguard.Origin, bool) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	endpoint, err := httpguard.ParseEndpoint(scheme + "://" + r.Host)
	if err != nil || endpoint.URL().Path != "" || endpoint.HasQuery() || endpoint.HasFragment() {
		return httpguard.Origin{}, false
	}
	local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return endpoint.Origin(), endpoint.Loopback()
	}
	host, port, err := net.SplitHostPort(local.String())
	if err != nil || endpoint.Port() != port {
		return httpguard.Origin{}, false
	}
	bound := net.ParseIP(host)
	if !bound.IsLoopback() {
		if s.grant == nil || bound == nil || !bound.Equal(net.ParseIP(endpoint.URL().Hostname())) {
			return httpguard.Origin{}, false
		}
	} else if !endpoint.Loopback() {
		return httpguard.Origin{}, false
	}
	return endpoint.Origin(), true
}
