package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func declare(data string) (backend.Unit, error) {
	var configured *string
	if value, present := os.LookupEnv("GITHUB_TOKEN"); present {
		configured = &value
	}
	credential, err := newCredential(configured)
	if err != nil {
		return backend.Unit{}, err
	}
	return newUnit(func(ctx context.Context, setup backend.Setup) (*connector, error) {
		return openConnector(ctx, setup, filepath.Join(data, "github.db"), newGitHubTransport(), credential)
	})
}

func main() { backend.Main(declare) }

// One small pool serves a single user's GitHub API traffic.
const (
	gitHubDialTimeout       = 10 * time.Second
	gitHubKeepAlive         = 30 * time.Second
	gitHubIdleConnections   = 4
	gitHubIdlePerHost       = 2
	gitHubConnectionsLimit  = 4
	gitHubIdleTimeout       = 90 * time.Second
	gitHubTLSHandshake      = 10 * time.Second
	gitHubMaxResponseHeader = 64 << 10
)

func newGitHubTransport() *http.Transport {
	return &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            (&net.Dialer{Timeout: gitHubDialTimeout, KeepAlive: gitHubKeepAlive}).DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           gitHubIdleConnections,
		MaxIdleConnsPerHost:    gitHubIdlePerHost,
		MaxConnsPerHost:        gitHubConnectionsLimit,
		IdleConnTimeout:        gitHubIdleTimeout,
		TLSHandshakeTimeout:    gitHubTLSHandshake,
		MaxResponseHeaderBytes: gitHubMaxResponseHeader,
	}
}
