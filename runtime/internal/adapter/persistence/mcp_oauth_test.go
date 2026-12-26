package persistence_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func TestUnfinishedOAuthAuthorizationPreservesTheCommittedGrant(t *testing.T) {
	ctx := t.Context()
	directory := t.TempDir()
	stores, err := persistencefixture.Open(t, ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if stores != nil {
			if err := stores.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	target := mcpserver.OAuthTarget{
		Connector: testsupport.Must(identity.ParseInstallation("00000000-0000-0000-0000-000000000001")),
		Name:      testsupport.ServerName("remote"), URL: "https://resource.example/mcp",
	}
	if _, err := stores.ExecContext(ctx, `INSERT INTO mcp_servers(name) VALUES(?)`, target.Name.String()); err != nil {
		t.Fatal(err)
	}
	authorizations := stores.MCPAuthorization()
	originalClaim, err := authorizations.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	session := func(access string) mcpserver.OAuthSession {
		return mcpserver.OAuthSession{
			Client: mcpserver.OAuthClient{
				ID: "client", Authentication: mcpserver.OAuthAuthenticationDetected,
				AuthorizationURL: "https://issuer.example/authorize", TokenURL: "https://issuer.example/token", RedirectURL: "http://127.0.0.1/callback",
			},
			Token: mcpserver.OAuthToken{Access: access},
		}
	}
	grant := session("original-fixture")
	original, err := authorizations.CommitOAuthGrant(ctx, target.Name, originalClaim, grant)
	if err != nil {
		t.Fatal(err)
	}
	interrupted, err := authorizations.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := stores.Close(); err != nil {
		t.Fatal(err)
	}
	stores, err = persistencefixture.Open(t, ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	authorizations = stores.MCPAuthorization()
	assertGrant := func(wantBinding string, want mcpserver.OAuthSession) {
		t.Helper()
		stored, binding, found, err := authorizations.LoadOAuthSession(ctx, target)
		if err != nil || !found || binding != wantBinding || !reflect.DeepEqual(stored, want) {
			t.Fatalf("wrong committed grant: found=%t matching reference=%t err=%v", found, binding == wantBinding, err)
		}
	}
	assertGrant(original, grant)
	refreshed := session("refreshed-original-fixture")
	if err := authorizations.RefreshOAuthSession(ctx, target.Name, original, refreshed); err != nil {
		t.Fatal(err)
	}
	currentClaim, err := authorizations.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	replacement := session("replacement-fixture")
	if _, err := authorizations.CommitOAuthGrant(ctx, target.Name, interrupted, replacement); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("superseded claim was accepted: %v", err)
	}
	if _, err := authorizations.CommitOAuthGrant(ctx, target.Name, currentClaim, mcpserver.OAuthSession{}); err == nil {
		t.Fatal("empty replacement was accepted")
	}
	assertGrant(original, refreshed)
	current, err := authorizations.CommitOAuthGrant(ctx, target.Name, currentClaim, replacement)
	if err != nil || current == original {
		t.Fatalf("replacement did not get a fresh binding: %v", err)
	}
	if _, err := authorizations.CommitOAuthGrant(ctx, target.Name, currentClaim, grant); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("a consumed exchange could publish another grant: %v", err)
	}
	if err := authorizations.RefreshOAuthSession(ctx, target.Name, original, refreshed); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("old grant could still refresh: %v", err)
	}
	if err := authorizations.RemoveOAuthSession(ctx, target.Name, original); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("old grant could remove the replacement: %v", err)
	}
	assertGrant(current, replacement)
}
