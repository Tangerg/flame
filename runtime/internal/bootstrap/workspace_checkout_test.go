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
	inspect := func(path string) *protocol.Checkout {
		t.Helper()
		value, err := r.api.query[*protocol.Checkout](t.Context(), "workspaces.checkout", protocol.WorkspaceRequest{WorkspaceID: testWorkspaceID(t, r.api, path)})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	assertCheckout := func(path string, want protocol.Checkout) {
		t.Helper()
		got := inspect(path)
		if got == nil || got.WorkspaceID != testWorkspaceID(t, r.api, path) || got.Revision == "" || got.ObservedAt.IsZero() {
			t.Fatalf("missing checkout identity: %+v", got)
		}
		want.WorkspaceID, want.ObservedAt, want.Revision = got.WorkspaceID, got.ObservedAt, got.Revision
		if *got != want {
			t.Fatalf("workspace checkout of %q = %+v, want %+v", path, got, want)
		}
	}
	root := git("rev-parse", "--show-toplevel")
	assertCheckout(source, protocol.Checkout{RepositoryID: testWorkspaceID(t, r.api, root), Branch: "target"})
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	head := git("rev-parse", "HEAD")
	assertCheckout(source, protocol.Checkout{RepositoryID: testWorkspaceID(t, r.api, root), Head: head, Branch: "target"})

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
	assertCheckout(nested, protocol.Checkout{
		RepositoryID: testWorkspaceID(t, r.api, linkedRoot), Head: head, Branch: "review", Linked: true,
		UpstreamBranch: "feature", UpstreamURL: "https://github.com/reviewer/project.git",
	})
	assertCheckout(source, protocol.Checkout{RepositoryID: testWorkspaceID(t, r.api, root), Head: head, Branch: "target"})
	git("-C", linked, "checkout", "--quiet", "--detach", head)
	assertCheckout(nested, protocol.Checkout{RepositoryID: testWorkspaceID(t, r.api, linkedRoot), Head: head, Linked: true, Detached: true})

	if got := inspect(t.TempDir()); got != nil {
		t.Errorf("non-Git workspace returned a checkout: %+v", got)
	}
	missing := t.TempDir()
	id := testWorkspaceID(t, r.api, missing)
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	result := r.Endpoint().Invoke(
		t.Context(), delivery.WorkspaceCheckoutGet,
		protocol.WorkspaceRequest{WorkspaceID: id}, protocol.CommandOptions{},
	)
	if !errors.Is(result.Failure, protocol.ErrWorkspaceUnavailable) {
		t.Errorf("missing workspace failure = %v, want workspace unavailable", result.Failure)
	}
}
