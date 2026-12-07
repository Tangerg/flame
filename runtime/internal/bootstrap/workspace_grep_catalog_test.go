package bootstrap

import (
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
	ctx := protocolLifecycleContext(t.Context())
	request := protocol.GrepRequest{
		Workspace: protocol.WorkspaceRef{Path: workspace}, Query: content, Limit: new(1),
	}
	grep := func() *protocol.GrepResult {
		t.Helper()
		result, err := r.api.GrepWorkspace(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Matches) != 1 || result.Matches[0].Path != "a-match.txt" || result.Coverage.ScannedFiles != 1 {
			t.Fatalf("workspace grep searched an unexpected source: %+v", result)
		}
		return result
	}
	if result := grep(); result.Complete || result.Coverage.RemainingPaths != 1 || result.Coverage.SkippedFiles != 0 {
		t.Fatalf("bounded search reported coverage for a path it did not inspect: %+v", result)
	}
	request.ScanAll = true
	if result := grep(); !result.Complete || result.Coverage.RemainingPaths != 0 || result.Coverage.SkippedFiles != 0 {
		t.Fatalf("complete search treated a tracked deletion as unreadable: %+v", result)
	}

	if err := os.Symlink("a-match.txt", filepath.Join(workspace, "link.txt")); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "link.txt")
	if result := grep(); result.Complete || result.Coverage.RemainingPaths != 0 || result.Coverage.SkippedFiles != 1 {
		t.Fatalf("catalog search followed a symlink entry: %+v", result)
	}
	request.Path = "link.txt"
	if result := grep(); !result.Complete || result.Coverage.RemainingPaths != 0 || result.Coverage.SkippedFiles != 0 {
		t.Fatalf("explicit selection did not search the resolved file: %+v", result)
	}
}
