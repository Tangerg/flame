package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	modzip "golang.org/x/mod/zip"
)

func TestWorktreeArchivesTheSameFrozenModuleAsItsPrimaryCheckout(t *testing.T) {
	repository, git := newModuleRepository(t)
	if err := os.WriteFile(filepath.Join(repository, "go.mod"), []byte("module example.com/owner\n\ngo 1.27.3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "go.mod")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "-m", "frozen source")
	commit := git("rev-parse", "HEAD")
	worktree := filepath.Join(t.TempDir(), "linked source")
	git("worktree", "add", "--detach", worktree, "HEAD")
	if err := os.WriteFile(filepath.Join(repository, "later.txt"), []byte("another checkout's later commit"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "later.txt")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "-m", "later source")
	version := module.Version{Path: "example.com/owner", Version: "v0.1.0-test.1"}
	var expected, actual bytes.Buffer
	if err := modzip.CreateFromVCS(&expected, version, repository, commit, ""); err != nil {
		t.Fatal(err)
	}
	frozen, err := archiveModule(&actual, version, worktree, "HEAD", "")
	if err != nil {
		t.Fatal(err)
	}
	if frozen != commit {
		t.Fatal("worktree archive changed its original source commit")
	}
	if !bytes.Equal(expected.Bytes(), actual.Bytes()) {
		t.Fatal("worktree changed the frozen standard module archive")
	}
}

func TestFrozenCommitRejectsDifferentCachedVersionMetadata(t *testing.T) {
	repository, git := newModuleRepository(t)
	const subdir = "library"
	const modulePath = "example.com/library"
	const version = "v0.1.0-candidate.1"
	if err := os.Mkdir(filepath.Join(repository, subdir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, subdir, "go.mod"), []byte("module "+modulePath+"\n\ngo 1.27.3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", subdir)
	t.Setenv("GIT_COMMITTER_DATE", "2026-10-20T00:00:00Z")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "-m", "first source")
	first := git("rev-parse", "HEAD")
	warm := t.TempDir()
	pinned := publication{repository: repository, revision: first, modulePath: modulePath, subdir: subdir, version: version}
	if err := pinned.publishArtifacts(warm); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_COMMITTER_DATE", "2026-10-21T00:00:00Z")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "--allow-empty", "-m", "later source")
	pinned.revision = git("rev-parse", "HEAD")
	fresh := t.TempDir()
	if err := pinned.publishArtifacts(fresh); err != nil {
		t.Fatal(err)
	}
	name := version + ".info"
	var info proxyVersionInfo
	metadata, err := os.ReadFile(filepath.Join(fresh, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(metadata, &info); err != nil || info.Time != git("show", "-s", "--format=%cI", pinned.revision) {
		t.Fatalf("fresh metadata differs from the frozen commit: %s, %v", metadata, err)
	}
	if err := pinned.publishArtifacts(warm); err == nil {
		t.Fatal("the cache supplied a different publication time for the same pin")
	}
	pinned.revision = first
	if err := pinned.publishArtifacts(warm); err != nil {
		t.Fatalf("the rejected pin affected the original artifact: %v", err)
	}
}

func newModuleRepository(t *testing.T) (string, func(...string) string) {
	t.Helper()
	repository := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		command := exec.CommandContext(t.Context(), "git", args...)
		command.Dir = repository
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, output, err)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "--quiet")
	return repository, git
}

func TestVersionPublicationCannotReplaceAnExistingArtifact(t *testing.T) {
	name := filepath.Join(t.TempDir(), "candidate.mod")
	if err := publishImmutable(name, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := publishImmutable(name, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := publishImmutable(name, []byte("different")); err == nil {
		t.Fatal("reused version changed content")
	}
	actual, err := os.ReadFile(name)
	if err != nil || string(actual) != "original" {
		t.Fatalf("published bytes = %q, %v", actual, err)
	}
}
