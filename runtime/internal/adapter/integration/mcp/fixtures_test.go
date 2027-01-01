package mcp

import (
	"context"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"golang.org/x/oauth2"
)

type memoryOAuthStore struct {
	mu      sync.Mutex
	target  framevalue.Digest
	session *mcpserver.OAuthSession
	binding string
	removed int
	saveErr error
}

func (m *memoryOAuthStore) LoadOAuthSession(_ context.Context, target mcpserver.OAuthTarget) (mcpserver.OAuthSession, string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.target != target.Fingerprint() || m.session == nil {
		return mcpserver.OAuthSession{}, "", false, nil
	}
	return *m.session, m.binding, true, nil
}

func (m *memoryOAuthStore) RefreshOAuthSession(ctx context.Context, _ mcpserver.Name, binding string, session mcpserver.OAuthSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.saveErr != nil {
		return m.saveErr
	}
	if binding != m.binding {
		return mcpserver.ErrOAuthSessionSuperseded
	}
	m.session = &session
	return nil
}

func (m *memoryOAuthStore) RemoveOAuthSession(_ context.Context, _ mcpserver.Name, binding string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if binding != m.binding {
		return mcpserver.ErrOAuthSessionSuperseded
	}
	m.session = nil
	m.removed++
	return nil
}

func oauthConfigFixture() *oauth2.Config {
	return &oauth2.Config{
		ClientID: "client-id",
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://auth.example/authorize",
			TokenURL: "https://auth.example/token",
		},
		RedirectURL: "http://127.0.0.1:3000/callback",
		Scopes:      []string{"tools.read"},
	}
}

func oauthStoreFixture(t *testing.T, target mcpserver.OAuthTarget) oauthSessionStore {
	t.Helper()
	ctx := t.Context()
	stores, err := persistencefixture.Open(t, ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := stores.ExecContext(ctx, `INSERT INTO mcp_servers(name) VALUES(?)`, target.Name.String()); err != nil {
		t.Fatal(err)
	}
	return stores.MCPAuthorization()
}

func dialOAuthFixture(t *testing.T, target mcpserver.OAuthTarget, handler auth.OAuthHandler) (*sdk.ClientSession, error) {
	t.Helper()
	cfg := mcpserver.Server{
		Connector: target.Connector, Name: target.Name, Enabled: true, HandshakeMS: 5000,
		Connection: mcpserver.HTTPConnection{URL: target.URL},
	}
	client := newClient(nil, nil)
	session, cleanup, err := dial(t.Context(), t.Context(), client, cfg, nil, handler)
	if err == nil {
		t.Cleanup(func() {
			_ = session.Close()
			_ = cleanup()
		})
	}
	return session, err
}
