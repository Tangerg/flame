package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceReadGrantBindsDiscoveryFilesAndContent(t *testing.T) {
	ctx := t.Context()
	r := poMCPOpen(t, testRuntimeConfig(t))
	root := filepath.Join(t.TempDir(), "shared")
	if err := os.MkdirAll(filepath.Join(root, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "child", "note"), []byte("shared bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	private := t.TempDir()
	privateID := testWorkspaceID(t, r.api, private)
	if err := os.WriteFile(filepath.Join(private, "note"), []byte("private bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	owner := connectRuntimeHTTP(t, r.Instance, 0)
	reader := connectRuntimeHTTP(t, r.Instance, 0, root)
	local, err := owner.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	info, err := reader.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	access := info.WorkspaceAccess
	if info.Scope == local.Scope || access.Mode != protocol.AccessRoots || len(access.Roots) != 1 ||
		access.Roots[0].HostPath != "" || access.Roots[0].ID != access.DefaultWorkspaceID || access.Roots[0].Label != "shared" {
		t.Fatalf("reader discovery = %+v", info)
	}
	if !slices.Contains(info.Methods, "files.read") || slices.Contains(info.Methods, "sessions.list") || slices.Contains(info.Methods, "plugins.call") {
		t.Fatalf("methods = %q", info.Methods)
	}
	if _, err := reader.ListSessions(ctx, protocol.ListSessionsRequest{}); !errors.Is(err, protocol.ErrAudienceForbidden) {
		t.Fatalf("sessions: %v", err)
	}
	visible, err := reader.ListWorkspaces(ctx, protocol.ListWorkspacesRequest{})
	if err != nil || len(visible.Data) != 1 || visible.Data[0].ID != access.DefaultWorkspaceID || visible.Data[0].Root.HostPath != "" {
		t.Fatalf("catalog = %+v %v", visible, err)
	}
	multi := connectRuntimeHTTP(t, r.Instance, 0, root, t.TempDir())
	page := protocol.ListWorkspacesRequest{PageQuery: protocol.PageQuery{Limit: new(1)}}
	first, err := multi.ListWorkspaces(ctx, page)
	if err != nil || len(first.Data) != 1 || first.NextCursor == "" {
		t.Fatalf("first root = %+v %v", first, err)
	}
	page.Cursor = first.NextCursor
	second, err := multi.ListWorkspaces(ctx, page)
	if err != nil || len(second.Data) != 1 || second.Data[0].ID == first.Data[0].ID || second.NextCursor != "" {
		t.Fatalf("second root = %+v %v", second, err)
	}
	for _, locator := range []protocol.Locator{
		{Kind: protocol.LocatorHostPath, Path: private},
		{Kind: protocol.LocatorRoot, RootID: privateID},
		{Kind: protocol.LocatorRepository, RootID: access.DefaultWorkspaceID},
		{Kind: protocol.LocatorRoot, RootID: access.DefaultWorkspaceID, Path: ".."},
	} {
		if _, err := reader.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: locator}); !errors.Is(err, protocol.ErrPathForbidden) {
			t.Fatalf("resolved outside grant: %v", err)
		}
	}
	child, err := reader.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: access.DefaultWorkspaceID, Path: "child"}})
	if err != nil || child.Root.HostPath != "" {
		t.Fatalf("child = %+v %v", child, err)
	}
	request := protocol.ReadFileRequest{WorkspaceID: privateID, Path: "note", Mode: protocol.ReadRaw}
	if _, err := reader.ReadFile(ctx, request); !errors.Is(err, protocol.ErrPathForbidden) {
		t.Fatalf("private file: %v", err)
	}
	file, err := owner.ReadFile(ctx, request)
	if err != nil || file.File == nil {
		t.Fatalf("owner file = %+v %v", file, err)
	}
	if _, err := reader.ReadContent(ctx, file.File.Ref); !errors.Is(err, protocol.ErrContentGone) {
		t.Fatalf("owner content: %v", err)
	}
	request.WorkspaceID = child.ID
	file, err = reader.ReadFile(ctx, request)
	if err != nil || file.File == nil || file.File.Purpose != "file" {
		t.Fatalf("shared file = %+v %v", file, err)
	}
	if data, err := reader.ReadContent(ctx, file.File.Ref); err != nil || string(data) != "shared bytes" {
		t.Fatalf("shared bytes: %s %v", data, err)
	}

	// Keep the child directory and its ID. Only its authorized ancestor changes.
	if err := os.Rename(root, root+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root+".old", "child"), filepath.Join(root, "child")); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ReadFile(ctx, request); !errors.Is(err, protocol.ErrPathForbidden) {
		t.Fatalf("replaced parent: %v", err)
	}
	empty := connectRuntimeHTTP(t, r.Instance, 0, []string{}...)
	if _, err := empty.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}}); !errors.Is(err, protocol.ErrPathForbidden) {
		t.Fatalf("empty grant: %v", err)
	}
}
