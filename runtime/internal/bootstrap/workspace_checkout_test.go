package bootstrap

import (
	"bytes"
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

func TestWorkspaceCheckoutKeepsTheRevisionOfTheSelectedDirectory(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	nested := filepath.Join(source, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	request := protocol.WorkspaceRequest{WorkspaceID: testWorkspaceID(t, r.api, nested)}
	check := func(dirty bool) {
		t.Helper()
		checkout := r.must(delivery.WorkspaceCheckoutGet, request, "").(*protocol.Checkout)
		listed := r.changes(nested, protocol.CompareAll)
		if checkout.Dirty != dirty || (len(listed.Data) > 0) != dirty || checkout.Revision != listed.Comparison.Revision {
			t.Fatalf("dirty=%t: checkout=%+v comparison=%+v", dirty, checkout, listed)
		}
	}

	if err := os.WriteFile(filepath.Join(source, "outside"), []byte("another directory\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "outside")
	check(false)
	draft := filepath.Join(nested, "draft")
	if err := os.WriteFile(draft, []byte("local draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(true)
	git("add", "nested/draft")
	check(true)
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	check(true)
}

func TestWorkspaceCheckoutDoesNotRequireADisplayablePatch(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	if err := os.WriteFile(filepath.Join(source, "data.txt"), bytes.Repeat([]byte("x\n"), 1_000_001), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	request := protocol.WorkspaceRequest{WorkspaceID: testWorkspaceID(t, r.api, source)}
	checkout := r.must(delivery.WorkspaceCheckoutGet, request, "").(*protocol.Checkout)
	if checkout == nil || !checkout.Dirty || checkout.Head != git("rev-parse", "HEAD") || checkout.Revision == "" {
		t.Fatalf("checkout with a large change = %+v", checkout)
	}
}

func TestWorkspaceChangesReportTheComparisonLimitAndLeaveCheckoutAvailable(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	asset := filepath.Join(source, "asset.bin")
	if err := os.WriteFile(asset, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(asset, (64<<20)+1); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	id := testWorkspaceID(t, r.api, source)
	in := protocol.ListChangesRequest{WorkspaceID: id, Mode: protocol.CompareAll}
	_, err := r.api.query[*protocol.Changes](t.Context(), delivery.WorkspaceChangesList, in)
	if !errors.Is(err, protocol.ErrInvalidParams) || err.Error() != "the workspace comparison is too large" {
		t.Fatalf("oversized binary comparison = %v", err)
	}
	checkout := r.must(delivery.WorkspaceCheckoutGet, protocol.WorkspaceRequest{WorkspaceID: id}, "").(*protocol.Checkout)
	if !checkout.Dirty || checkout.Head != git("rev-parse", "HEAD") {
		t.Fatalf("checkout after rejected comparison = %+v", checkout)
	}
}
