package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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

func TestGoClientDiscoversTaggedVersionsFromTheFileProxy(t *testing.T) {
	repository, git := newModuleRepository(t)
	const modulePath = "example.com/proxy-versions"
	const prerelease = "v1.0.0-RC.1"
	const release = "v1.0.0"
	if err := os.WriteFile(filepath.Join(repository, "go.mod"), []byte("module "+modulePath+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "go.mod")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "-m", "frozen source")
	frozen := git("rev-parse", "HEAD")
	timestamp, err := time.Parse(time.RFC3339, git("show", "-s", "--format=%cI", frozen))
	if err != nil {
		t.Fatal(err)
	}
	pseudo := module.PseudoVersion("v0", "", timestamp, frozen[:12])
	proxy := t.TempDir()
	directory := filepath.Join(proxy, filepath.FromSlash(modulePath), "@v")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{prerelease, release, pseudo} {
		candidate := publication{repository: repository, revision: frozen, modulePath: modulePath, version: version}
		if err := candidate.publishArtifacts(directory); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeVersionList(directory); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadFile(filepath.Join(directory, "list"))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(strings.Fields(string(entries)), pseudo) {
		t.Error("proxy included a pseudo-version in its discovery list")
	}
	consumer := t.TempDir()
	if err := os.WriteFile(filepath.Join(consumer, "go.mod"), []byte("module example.com/proxy-consumer\n"), 0600); err != nil {
		t.Fatal(err)
	}
	proxyURL := url.URL{Scheme: "file", Path: proxy}
	goCommand := func(args ...string) []byte {
		t.Helper()
		command := exec.CommandContext(t.Context(), "go", args...)
		command.Dir = consumer
		command.Env = append(os.Environ(),
			"GOWORK=off",
			"GOFLAGS=-modcacherw",
			"GOPROXY="+proxyURL.String()+",off",
			"GONOPROXY=none",
			"GONOSUMDB="+modulePath,
			"GOMODCACHE="+filepath.Join(consumer, "modules"),
		)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v: %s: %v", args, output, err)
		}
		return output
	}
	var listed struct{ Versions []string }
	response := goCommand("list", "-m", "-versions", "-json", modulePath)
	if err := json.Unmarshal(response, &listed); err != nil || !slices.Equal(listed.Versions, []string{prerelease, release}) {
		t.Fatalf("Go discovered versions %v: %v", listed.Versions, err)
	}
	goCommand("mod", "download", modulePath+"@"+pseudo)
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

func TestVersionListKeepsTheSnapshotAnExistingReaderOpened(t *testing.T) {
	repository, git := newModuleRepository(t)
	const modulePath = "example.com/proxy-snapshot"
	const first = "v1.0.0"
	const second = "v1.1.0"
	if err := os.WriteFile(filepath.Join(repository, "go.mod"), []byte("module "+modulePath+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "go.mod")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "-m", "frozen source")
	frozen := git("rev-parse", "HEAD")
	directory := t.TempDir()
	publish := func(version string) {
		t.Helper()
		candidate := publication{repository: repository, revision: frozen, modulePath: modulePath, version: version}
		if err := candidate.publishArtifacts(directory); err != nil {
			t.Fatal(err)
		}
		if err := writeVersionList(directory); err != nil {
			t.Fatal(err)
		}
	}
	publish(first)
	path := filepath.Join(directory, "list")
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	publish(second)
	previous, err := io.ReadAll(reader)
	if err != nil || string(previous) != first+"\n" {
		t.Fatalf("open reader saw a rewritten list: %q, %v", previous, err)
	}
	current, err := os.ReadFile(path)
	if err != nil || string(current) != first+"\n"+second+"\n" {
		t.Fatalf("new reader did not see the current list: %q, %v", current, err)
	}
}

func TestConcurrentVersionListWritersKeepEveryCompletedVersion(t *testing.T) {
	repository, git := newModuleRepository(t)
	const modulePath = "example.com/proxy-publications"
	if err := os.WriteFile(filepath.Join(repository, "go.mod"), []byte("module "+modulePath+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "go.mod")
	git("-c", "user.name=Archive Test", "-c", "user.email=archive@example.invalid", "commit", "--quiet", "-m", "frozen source")
	frozen := git("rev-parse", "HEAD")
	directory := t.TempDir()
	var writers sync.WaitGroup
	var want []string
	for minor := range 8 {
		version := fmt.Sprintf("v1.%d.0", minor)
		want = append(want, version)
		writers.Go(func() {
			candidate := publication{repository: repository, revision: frozen, modulePath: modulePath, version: version}
			if err := candidate.publishArtifacts(directory); err != nil {
				t.Errorf("publish %s: %v", version, err)
				return
			}
			if err := writeVersionList(directory); err != nil {
				t.Errorf("index %s: %v", version, err)
			}
		})
	}
	writers.Wait()
	actual, err := os.ReadFile(filepath.Join(directory, "list"))
	if err != nil || !slices.Equal(strings.Fields(string(actual)), want) {
		t.Fatalf("published versions = %q, expected %v: %v", actual, want, err)
	}
}
