package persistence_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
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
	target := mcpserver.OAuthTarget{Source: mcpserver.UserSource(), Name: testsupport.ServerName("remote"), URL: "https://resource.example/mcp"}
	if _, err := stores.ExecContext(ctx, `INSERT INTO mcp_sources(origin,name) VALUES(?,?)`, string(mcpserver.OriginUser), target.Name.String()); err != nil {
		t.Fatal(err)
	}
	authorizations := stores.MCPAuthorization()
	originalClaim, err := authorizations.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	grant := []byte(`{"grant":"original-fixture"}`)
	original, err := authorizations.CommitOAuthGrant(ctx, target.ID(), originalClaim, grant)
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
	assertGrant := func(wantBinding string, wantPayload []byte) {
		t.Helper()
		payload, binding, found, err := authorizations.LoadOAuthSession(ctx, target)
		if err != nil || !found || binding != wantBinding || !bytes.Equal(payload, wantPayload) {
			t.Fatalf("wrong committed grant: found=%t matching reference=%t err=%v", found, binding == wantBinding, err)
		}
	}
	assertGrant(original, grant)
	refreshed := []byte(`{"grant":"refreshed-original-fixture"}`)
	if err := authorizations.RefreshOAuthSession(ctx, target.ID(), original, refreshed); err != nil {
		t.Fatal(err)
	}
	currentClaim, err := authorizations.BeginOAuthExchange(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	replacement := []byte(`{"grant":"replacement-fixture"}`)
	if _, err := authorizations.CommitOAuthGrant(ctx, target.ID(), interrupted, replacement); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("superseded claim was accepted: %v", err)
	}
	if _, err := authorizations.CommitOAuthGrant(ctx, target.ID(), currentClaim, nil); err == nil {
		t.Fatal("empty replacement was accepted")
	}
	assertGrant(original, refreshed)
	first, err := authorizations.CommitOAuthGrant(ctx, target.ID(), currentClaim, replacement)
	if err != nil || first == original {
		t.Fatalf("replacement did not get a fresh binding: %v", err)
	}
	assertGrant(first, replacement)
	upgraded := []byte(`{"grant":"additional-scope-fixture"}`)
	current, err := authorizations.CommitOAuthGrant(ctx, target.ID(), currentClaim, upgraded)
	if err != nil || current == first {
		t.Fatalf("scope upgrade did not get a fresh binding: %v", err)
	}
	if err := authorizations.RefreshOAuthSession(ctx, target.ID(), first, replacement); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("old grant could still refresh: %v", err)
	}
	if err := authorizations.RemoveOAuthSession(ctx, target.ID(), first); !errors.Is(err, mcpserver.ErrOAuthSessionSuperseded) {
		t.Fatalf("old grant could remove the replacement: %v", err)
	}
	assertGrant(current, upgraded)
}
