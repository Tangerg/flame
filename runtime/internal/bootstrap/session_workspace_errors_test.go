package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func physicalWorkspacePath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func testWorkspaceID(t *testing.T, api *protocolFixture, path string) string {
	t.Helper()
	resolved, err := api.query[*protocol.Workspace](t.Context(), "workspaces.resolve", protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: path}})
	if err != nil {
		t.Fatal(err)
	}
	return resolved.ID
}

func testWorkspace(t *testing.T, api *protocolFixture, id string) protocol.Workspace {
	t.Helper()
	page, err := api.query[*protocol.Page[protocol.Workspace]](t.Context(), "workspaces.list", protocol.ListWorkspacesRequest{WorkspaceID: id})
	if err != nil || len(page.Data) != 1 || page.Data[0].ID != id {
		t.Fatalf("workspace %q: %+v, %v", id, page, err)
	}
	return page.Data[0]
}

func TestSessionEntryPointsReportUnavailableWorkspace(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	ctx := t.Context()
	workspace := "relative-workspace"
	opening := &protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: "ws_unregistered",
	}}
	for _, request := range []struct {
		method delivery.Name
		input  any
	}{
		{delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: "ws_unregistered"}}},
		{delivery.RunsStart, protocol.StartRunRequest{Target: protocol.StartTarget{Kind: protocol.StartNew, Opening: opening}, Input: []protocol.InputBlock{
			{Kind: protocol.InputText, Text: "Open in the requested workspace"},
		}}},
	} {
		result := r.Endpoint().Invoke(ctx, request.method, request.input, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey(request.method.String())})
		if !errors.Is(result.Failure, protocol.ErrWorkspaceUnavailable) {
			t.Errorf("%s with an unknown workspace = %+v, %v; want workspace unavailable", request.method, result.Value, result.Failure)
		}
	}
	if value, err := r.api.query[*protocol.Page[protocol.SessionCard]](ctx, "sessions.list", protocol.ListSessionsRequest{}); err != nil || len(value.Data) != 0 {
		t.Fatalf("refused opening left a Session: %+v, %v", value, err)
	}
	result := r.Endpoint().Invoke(ctx, delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: workspace}}, protocol.CommandOptions{})
	if !errors.Is(result.Failure, protocol.ErrWorkspaceUnavailable) {
		t.Errorf("workspaces.resolve with a relative workspace = %+v, %v; want workspace unavailable", result.Value, result.Failure)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	r.mustFail(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: missing}}, "", protocol.ErrWorkspaceUnavailable)
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("resolved directory was created: %v", err)
	}
}

func TestSessionWorkspaceBindingRemainsStableAcrossDirectoryAliases(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	firstDirectory := t.TempDir()
	secondDirectory := t.TempDir()
	create := func(path, key string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			WorkspaceID: testWorkspaceID(t, r.api, path),
		}}, key).(*protocol.SessionInfo)
	}
	first := create(firstDirectory, "first-workspace-binding")
	second := create(secondDirectory, "second-workspace-binding")
	if err := os.Rename(firstDirectory, filepath.Join(t.TempDir(), "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secondDirectory, firstDirectory); err != nil {
		t.Fatal(err)
	}

	read := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: first.ID}, "").(*protocol.SessionInfo)
	if read.WorkspaceID != first.WorkspaceID {
		t.Errorf("stored workspace now reads as %+v", read)
	}
	filtered := r.must(delivery.SessionsList, protocol.ListSessionsRequest{WorkspaceID: read.WorkspaceID}, "").(*protocol.Page[protocol.SessionCard])
	if len(filtered.Data) != 1 || filtered.Data[0].ID != first.ID || filtered.Data[0].WorkspaceID != first.WorkspaceID {
		t.Errorf("filtered sessions = %+v", filtered.Data)
	}
	catalog, err := r.api.query[*protocol.Page[protocol.Workspace]](t.Context(), "workspaces.list", protocol.ListWorkspacesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Data) != 2 {
		t.Fatalf("workspace catalog joined two identities: %+v", catalog.Data)
	}
	for id, state := range map[string]protocol.WorkspaceState{first.WorkspaceID: protocol.WorkspaceUnavailable, second.WorkspaceID: protocol.WorkspaceReady} {
		if !slices.ContainsFunc(catalog.Data, func(summary protocol.Workspace) bool {
			return summary.ID == id && summary.SessionCount == 1 && summary.State == state
		}) {
			t.Errorf("workspace catalog = %+v; want %q in %s with one session", catalog.Data, id, state)
		}
	}
	r.mustFail(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: first.WorkspaceID}}, "", protocol.ErrPathForbidden)
	resolved := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: firstDirectory}}, "").(*protocol.Workspace)
	if resolved.ID != second.WorkspaceID {
		t.Errorf("new selection = %+v, want second identity", resolved)
	}
	r.mustFail(delivery.RunsStart, protocol.StartRunRequest{Target: existingTarget(first), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Do not enter the replacement"}}}, "replaced-workspace-run", protocol.ErrWorkspaceUnavailable)
}

func TestWorkspaceCatalogFollowsCurrentSessionBindings(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	first := t.TempDir()
	second := t.TempDir()
	create := func(workspace string, key string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, workspace)}}, key).(*protocol.SessionInfo)
	}
	older := create(first, fixtureCommandKey("workspace-older"))
	other := create(second, fixtureCommandKey("workspace-other"))
	newer := create(first, fixtureCommandKey("workspace-newer"))
	paths := map[string]string{older.WorkspaceID: physicalWorkspacePath(t, first), other.WorkspaceID: physicalWorkspacePath(t, second)}
	assertSummaries := func(latest, previous *protocol.Session) {
		t.Helper()
		catalog, err := r.api.query[*protocol.Page[protocol.Workspace]](t.Context(), "workspaces.list", protocol.ListWorkspacesRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if len(catalog.Data) != 2 {
			t.Fatalf("workspace catalog has %d entries; want two", len(catalog.Data))
		}
		for i, want := range []struct {
			session *protocol.Session
			count   int
		}{{latest, 2}, {previous, 1}} {
			got := catalog.Data[i]
			if got.ID != want.session.WorkspaceID || got.Root.HostPath != paths[want.session.WorkspaceID] || got.SessionCount != want.count ||
				got.LastActiveAt == nil || !got.LastActiveAt.Equal(want.session.LastActivityAt) {
				t.Fatalf("workspace catalog entry %d = %+v; want %q with %d Sessions at %s", i, got, paths[want.session.WorkspaceID], want.count, want.session.LastActivityAt)
			}
		}
	}
	assertSummaries(&newer.Session, &other.Session)
	moved := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: newer.ID, Version: newer.Version, WorkspaceID: protocol.Set(testWorkspaceID(t, r.api, second)),
	}, "workspace-move-session").(*protocol.Session)
	assertSummaries(moved, &older.Session)
}

func TestWorkspaceIdentityRequiresTheOriginalDirectoryAfterRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	parent := t.TempDir()
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	root := testWorkspaceID(t, r.api, parent)
	sub := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: root, Path: "child"}}, "").(*protocol.Workspace)
	if sub.ID != testWorkspaceID(t, r.api, child) || sub.State != protocol.WorkspaceReady || sub.SessionCount != 0 {
		t.Fatalf("subdirectory = %+v", sub)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(parent, "external")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"external", "..", child} {
		r.mustFail(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: root, Path: path}}, "", protocol.ErrPathForbidden)
	}
	created := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: sub.ID}}, fixtureCommandKey("original-directory")).(*protocol.SessionInfo)
	r = reopenPluginRuntime(t, r, &cfg)
	if err := os.Rename(child, filepath.Join(parent, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	replacement := testWorkspaceID(t, r.api, child)
	if replacement == sub.ID {
		t.Fatal("a new directory reused the old workspace ID")
	}
	r.mustFail(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: sub.ID}}, fixtureCommandKey("refuse-replacement"), protocol.ErrWorkspaceUnavailable)
	r.mustFail(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: sub.ID}}, "", protocol.ErrPathForbidden)
	r.mustFail(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRepository, RootID: sub.ID}}, "", protocol.ErrPathForbidden)
	detached := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: created.ID, Version: created.Version, WorkspaceID: protocol.Clear[string]()}, fixtureCommandKey("detach-workspace")).(*protocol.Session)
	if detached.WorkspaceID != "" || detached.Version == created.Version {
		t.Fatalf("detached session = %+v", detached)
	}
	r.mustFail(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: created.ID, Version: created.Version, WorkspaceID: protocol.Set(replacement)}, fixtureCommandKey("stale-workspace"), protocol.ErrVersionConflict)
	rebound := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: created.ID, Version: detached.Version, WorkspaceID: protocol.Set(replacement)}, fixtureCommandKey("attach-replacement")).(*protocol.Session)
	if rebound.WorkspaceID != replacement {
		t.Fatalf("rebound session = %+v", rebound)
	}
}
