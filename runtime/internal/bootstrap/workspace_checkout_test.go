package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceCheckoutReportsTheSelectedGitWorktree(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	inspect := func(path string) *protocol.WorkspaceCheckout {
		t.Helper()
		request := protocol.WorkspaceQuery{Workspace: protocol.WorkspaceRef{Path: path}}
		return r.must(delivery.WorkspaceCheckoutGet, request, "").(*protocol.WorkspaceCheckoutResult).Checkout
	}
	assertCheckout := func(path string, want protocol.WorkspaceCheckout) {
		t.Helper()
		if got := inspect(path); got == nil || *got != want {
			t.Fatalf("workspace checkout of %q = %+v, want %+v", path, got, want)
		}
	}

	root := git("rev-parse", "--show-toplevel")
	assertCheckout(source, protocol.WorkspaceCheckout{Root: root, Branch: "target"})
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	head := git("rev-parse", "HEAD")
	assertCheckout(source, protocol.WorkspaceCheckout{Root: root, Head: head, Branch: "target"})

	linked := filepath.Join(t.TempDir(), "review checkout")
	git("worktree", "add", "--quiet", "-b", "review", linked)
	git("remote", "add", "review-source", "https://sample-user:sample-password@github.com/reviewer/project.git?sample=query")
	git("update-ref", "refs/remotes/review-source/feature", head)
	git("-C", linked, "branch", "--set-upstream-to", "review-source/feature")
	linkedRoot := git("-C", linked, "rev-parse", "--show-toplevel")
	nested := filepath.Join(linked, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	assertCheckout(nested, protocol.WorkspaceCheckout{
		Root: linkedRoot, Head: head, Branch: "review", Linked: true,
		UpstreamBranch: "feature", UpstreamURL: "https://github.com/reviewer/project.git",
	})
	assertCheckout(source, protocol.WorkspaceCheckout{Root: root, Head: head, Branch: "target"})
	git("-C", linked, "checkout", "--quiet", "--detach", head)
	assertCheckout(nested, protocol.WorkspaceCheckout{Root: linkedRoot, Head: head, Linked: true})

	if got := inspect(t.TempDir()); got != nil {
		t.Errorf("non-Git workspace returned a checkout: %+v", got)
	}
	missing := protocol.WorkspaceRef{Path: filepath.Join(source, "missing")}
	result := r.Endpoint().Invoke(
		protocolLifecycleContext(t.Context()), delivery.WorkspaceCheckoutGet,
		protocol.WorkspaceQuery{Workspace: missing}, protocol.CallMetadata{},
	)
	if !errors.Is(result.Failure, protocol.ErrWorkspaceUnavailable) {
		t.Errorf("missing workspace failure = %v, want workspace unavailable", result.Failure)
	}
}
