package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceGrepAccountsForUninspectedPaths(t *testing.T) {
	workspace, git := taskWorktreeTestRepository(t)
	const content = "retained search match"
	for _, path := range []string{"a-match.txt", "z-deleted.txt"} {
		if err := os.WriteFile(filepath.Join(workspace, path), []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--", "a-match.txt", "z-deleted.txt")
	if err := os.Remove(filepath.Join(workspace, "z-deleted.txt")); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	ctx := t.Context()
	request := protocol.SearchFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, workspace), Query: content, In: protocol.SearchContent, PageQuery: protocol.PageQuery{Limit: new(1)},
	}
	grep := func() *protocol.Search {
		t.Helper()
		result, err := r.api.query[*protocol.Search](ctx, "files.search", request)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Data) != 1 || result.Data[0].Path != "a-match.txt" || result.ScannedPaths-result.SkippedFiles != 1 {
			t.Fatalf("workspace grep searched an unexpected source: %+v", result)
		}
		return result
	}
	if result := grep(); !result.Partial || result.RemainingPaths != 1 || result.SkippedFiles != 0 {
		t.Fatalf("bounded search reported coverage for a path it did not inspect: %+v", result)
	}
	request.ScanAll = true
	if result := grep(); result.Partial || result.RemainingPaths != 0 || result.SkippedFiles != 0 {
		t.Fatalf("complete search treated a tracked deletion as unreadable: %+v", result)
	}

	if err := os.Symlink("a-match.txt", filepath.Join(workspace, "link.txt")); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "link.txt")
	if result := grep(); !result.Partial || result.RemainingPaths != 0 || result.SkippedFiles != 1 {
		t.Fatalf("catalog search followed a symlink entry: %+v", result)
	}
	request.Directory = "link.txt"
	if _, err := r.api.query[*protocol.Search](ctx, "files.search", request); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("file accepted as a directory: %v", err)
	}
}

func TestWorkspaceFilesStayAvailableBesideAReplacedDirectory(t *testing.T) {
	workspace, git := taskWorktreeTestRepository(t)
	outside := t.TempDir()
	for path, content := range map[string]string{
		filepath.Join(workspace, "kept", "one.txt"):     "needle kept\n",
		filepath.Join(workspace, "replaced", "two.txt"): "needle replaced\n",
		filepath.Join(outside, "two.txt"):               "needle outside\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--all")
	r := poMCPOpen(t, testRuntimeConfig(t))
	replaced := filepath.Join(workspace, "replaced")
	for _, replacement := range []struct {
		name  string
		kind  protocol.FileKind
		write func() error
	}{
		{"file", protocol.FileEntryFile, func() error { return os.WriteFile(replaced, nil, 0o600) }},
		{"link", protocol.FileEntrySymlink, func() error { return os.Symlink(outside, replaced) }},
	} {
		if err := errors.Join(os.RemoveAll(replaced), replacement.write()); err != nil {
			t.Fatal(err)
		}
		listed, err := r.api.query[*protocol.Files](t.Context(), "files.list", protocol.ListFilesRequest{
			WorkspaceID: testWorkspaceID(t, r.api, workspace), Recursive: true,
		})
		if err != nil {
			t.Fatalf("list beside a %s: %v", replacement.name, err)
		}
		entries := make(map[string]protocol.FileKind)
		for _, entry := range listed.Data {
			entries[entry.Path] = entry.Kind
		}
		if len(entries) != 3 || entries["kept/one.txt"] != protocol.FileEntryFile || entries["replaced"] != replacement.kind {
			t.Errorf("list beside a %s = %v", replacement.name, entries)
		}
		found, err := r.api.query[*protocol.Search](t.Context(), "files.search", protocol.SearchFilesRequest{
			WorkspaceID: testWorkspaceID(t, r.api, workspace), Query: "needle", In: protocol.SearchContent,
		})
		if err != nil {
			t.Fatalf("search beside a %s: %v", replacement.name, err)
		}
		if len(found.Data) != 1 || found.Data[0].Path != "kept/one.txt" {
			t.Errorf("search beside a %s = %+v", replacement.name, found.Data)
		}
	}
}

func TestWorkspaceSearchPassesByAPipe(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("needle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(workspace, "events"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	found, err := r.api.query[*protocol.Search](t.Context(), "files.search", protocol.SearchFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, workspace), Query: "needle", In: protocol.SearchContent,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Data) != 1 || found.Data[0].Path != "notes.txt" {
		t.Fatalf("search beside a pipe = %+v", found.Data)
	}
}
