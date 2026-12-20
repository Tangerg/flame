package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/bootstrap"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestDefaultCORSOriginsAuthorizeShippedDesktopClients(t *testing.T) {
	ts := newGatedServerWithOrigins(t, runtimehttp.DefaultCORSOrigins())
	defer ts.Close()

	for _, origin := range []string{
		"wails://localhost",
		"http://wails.localhost",
		"http://127.0.0.1:5174",
		"http://localhost:5173",
	} {
		t.Run(origin, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodOptions, ts.URL+"/rpc", nil)
			if err != nil {
				t.Fatalf("new preflight: %v", err)
			}
			req.Header.Set("Origin", origin)
			req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			req.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("preflight: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if got := resp.Header.Get("Access-Control-Allow-Origin"); got != origin {
				t.Fatalf("Allow-Origin = %q, want %q", got, origin)
			}
		})
	}

	if slices.Contains(runtimehttp.DefaultCORSOrigins(), "*") {
		t.Fatal("default desktop CORS policy must not allow every browser origin")
	}
	for _, unrelated := range []string{"tauri://localhost", "http://localhost:3000"} {
		if slices.Contains(runtimehttp.DefaultCORSOrigins(), unrelated) {
			t.Fatalf("default desktop CORS policy still allows unrelated origin %q", unrelated)
		}
	}
}

func newGatedServer(t *testing.T) *httptest.Server {
	return newGatedServerWithOrigins(t, []string{"http://app"})
}

func newGatedServerWithOrigins(t *testing.T, origins []string) *httptest.Server {
	t.Helper()
	config := newRuntimeHTTPConfig(t)
	config.CORSOrigins = origins
	srv := startHTTPServer(t, config)
	return httptest.NewServer(srv.Handler())
}

func describeRequest(t *testing.T, server string) *http.Request {
	t.Helper()
	body := strings.NewReader(`{"jsonrpc":"2.0","id":"describe","method":"runtime.describe","params":{}}`)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server+"/rpc", body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Flame-Revision", protocol.Version)
	request.Header.Set("Content-Type", protocol.RPCDocumentMediaType)
	request.Header.Set("Accept", protocol.RPCDocumentMediaType)
	return request
}

func TestAuthGateMissingToken(t *testing.T) {
	ts := newGatedServer(t)
	defer ts.Close()

	resp, err := http.DefaultClient.Do(describeRequest(t, ts.URL))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
	bodyData, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(bodyData)
	if !strings.Contains(raw, `"code":"unauthenticated"`) {
		t.Fatalf("body = %s, want unauthorized problem", raw)
	}
	if strings.Contains(raw, `"jsonrpc"`) {
		t.Fatalf("401 must be flat JSON, got envelope: %s", raw)
	}
}

func TestAuthGateWrongToken(t *testing.T) {
	ts := newGatedServer(t)
	defer ts.Close()

	req := describeRequest(t, ts.URL)
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestCORSDisallowedOrigin(t *testing.T) {
	ts := newGatedServer(t)
	defer ts.Close()

	req := describeRequest(t, ts.URL)
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Origin", "http://evil")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("disallowed origin status=%d", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Allow-Origin = %q, want empty for disallowed origin", got)
	}
}

func TestNewServerRequiresExplicitBrowserOriginsAndLocalOwnerListener(t *testing.T) {
	config := newRuntimeHTTPConfig(t)
	for _, addr := range []string{":17171", "0.0.0.0:17171", "192.168.1.10:17171", "localhost:17171", "[::]:17171"} {
		attempt := config
		attempt.Addr = addr
		if _, err := runtimehttp.NewServer(attempt); err == nil {
			t.Fatalf("NewServer admitted a host owner listener on %q", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		attempt := config
		attempt.Addr = addr
		startHTTPServer(t, attempt)
	}
	missing := config
	missing.LocalToken = ""
	if _, err := runtimehttp.NewServer(missing); err == nil {
		t.Fatal("NewServer admitted a server without an authentication policy")
	}
	for _, origin := range []string{"*", "https://*.example", "null", "https://client.example/path"} {
		attempt := config
		attempt.CORSOrigins = []string{origin}
		if _, err := runtimehttp.NewServer(attempt); err == nil {
			t.Fatalf("accepted ambiguous origin %q", origin)
		}
	}
}

func TestLoopbackRPCRequiresTrustedBrowserAuthority(t *testing.T) {
	config := newRuntimeHTTPConfig(t)
	config.CORSOrigins = []string{"wails://localhost"}
	handler := startHTTPServer(t, config).Handler()
	for _, tc := range []struct {
		host, origin string
		accepted     bool
	}{
		{"attacker.test:17171", "http://attacker.test:17171", false},
		{"127.0.0.1:17171", "http://attacker.test:17171", false},
		{"127.0.0.1:17171", "null", false},
		{"127.0.0.1:17171", "", true},
		{"127.0.0.1:17171", "http://127.0.0.1:17171", true},
		{"127.0.0.1:80", "http://127.0.0.1", true},
		{"[0:0:0:0:0:0:0:1]:17171", "http://[::1]:17171", true},
		{"127.0.0.1:17171", "http://127.0.0.1:17171?", false},
		{"127.0.0.1:17171", "http://127.0.0.1:17171#", false},
		{"127.0.0.1:17171", "wails://localhost", true},
	} {
		r := describeRequest(t, "http://"+tc.host)
		r.Header.Set("Authorization", "Bearer "+config.LocalToken)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		want := http.StatusForbidden
		if tc.accepted {
			want = http.StatusOK
		}
		if response.Code != want || tc.accepted && !strings.Contains(response.Body.String(), `"result"`) {
			t.Errorf("host=%s origin=%s status=%d want %d, %s", tc.host, tc.origin, response.Code, want, response.Body.String())
		}
	}
}

func newRuntimeHTTPConfig(t *testing.T) runtimehttp.Config {
	t.Helper()
	testsupport.IsolateProviderEnvironment(t)
	host, _, err := bootstrap.OpenInstance(t.Context(), bootstrap.InstanceConfig{
		UserHome: disttest.TempDirectory(t), DefaultWorkspacePath: disttest.TempDirectory(t),
		DataDirectory: disttest.TempDirectory(t), ConfigDirectories: []string{disttest.TempDirectory(t)},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	return runtimehttp.Config{Endpoint: host.Endpoint(), PluginControl: host.PluginControl(), ServerInfo: host.ServerInfo(), Addr: "127.0.0.1:0", LocalToken: "test-token"}
}

func startHTTPServer(t *testing.T, config runtimehttp.Config) *runtimehttp.Server {
	t.Helper()
	server, err := runtimehttp.NewServer(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	return server
}
