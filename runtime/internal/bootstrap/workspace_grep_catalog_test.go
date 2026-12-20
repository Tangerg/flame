package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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
