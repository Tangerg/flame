package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestTaskWorktreeHandoffComparesRecreatedPathsOnce(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const recreated, other = "a [1].txt", "z.txt"
	for _, name := range []string{recreated, other} {
		if err := os.WriteFile(filepath.Join(source, name), []byte("original "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "--quiet", "-m", "original material")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-task-for-recreated-path").(*protocol.TaskTree)
	git("-C", testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "--literal-pathspecs", "rm", "--cached", "--", recreated)
	for _, name := range []string{recreated, other} {
		if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, name), []byte("updated "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	index := git("-C", testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "rev-parse", "--path-format=absolute", "--git-path", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	objects := git("count-objects", "-v")

	read := r.Endpoint().Invoke(t.Context(), delivery.WorkspaceDiffGet, protocol.GetDiffRequest{
		Comparison: r.changes(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, protocol.CompareAll).Comparison, Format: protocol.DiffFormatUnified,
	}, protocol.CommandOptions{})
	if read.Failure != nil {
		t.Errorf("workspace diff refused the recreated path: %v", read.Failure)
	} else {
		visual := diffChanges(read.Value.(*protocol.Diff))
		if visual == nil || len(visual) != 2 || !slices.ContainsFunc(visual, func(file protocol.FileChange) bool {
			return file.Path == recreated && file.Kind == protocol.ChangeModified
		}) {
			t.Errorf("recreated path is missing from the worktree comparison: %+v", visual)
		}
	}
	preview := r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "").(*protocol.Handoff)
	if marker := "diff --git a/" + recreated + " b/" + recreated + "\n"; strings.Count(readTaskPatch(t, r, preview), marker) != 1 {
		t.Errorf("handoff did not compare the recreated file once: %q", readTaskPatch(t, r, preview))
	}
	if after, err := os.ReadFile(index); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the worktree comparison changed its source index: %v", err)
	}
	if after := git("count-objects", "-v"); after != objects {
		t.Fatalf("the worktree comparison wrote objects to the source repository: %s", after)
	}

	r.must(delivery.TaskWorktreesApply, protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest},
		"apply-recreated-path-handoff")
	for _, name := range []string{recreated, other} {
		if got := git("show", ":"+name); got != "updated "+name {
			t.Errorf("handoff staged %q for %q", got, name)
		}
	}
}

func TestTaskWorktreePreviewReportsPatchCapacity(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-large-patch-worktree").(*protocol.TaskTree)
	asset, err := os.Create(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "asset.bin"))
	if err != nil {
		t.Fatal(err)
	}
	// Git's binary encoding expands incompressible data past its stdout ceiling.
	const assetBytes = 56 << 20
	_, writeErr := io.CopyN(asset, rand.NewChaCha8([32]byte{}), assetBytes)
	if err := errors.Join(writeErr, asset.Close()); err != nil {
		t.Fatal(err)
	}
	result := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesPreview,
		protocol.TaskKey{TaskID: task.ID, Version: task.Version}, protocol.CommandOptions{})
	if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("oversized binary handoff preview = %+v, %v; want invalid params", result.Value, result.Failure)
	}
}

func TestTaskWorktreeHandoffRequiresALosslessPreview(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const textFile, binaryFile = "material.txt", "asset.dat"
	const original, material = "original\n", "caf\xe9\n"
	write := func(root, name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(source, textFile, original)
	write(source, binaryFile, original)
	write(source, ".gitattributes", binaryFile+" -diff\n")
	git("add", ".")
	git("commit", "--quiet", "-m", "handoff material")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-task-for-handoff-encoding").(*protocol.TaskTree)
	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	write(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, textFile, material)
	if raw := git("-C", testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "diff", "--binary", "HEAD", "--", textFile); utf8.ValidString(raw) {
		t.Fatalf("Git classified the legacy bytes as a UTF-8 patch: %q", raw)
	}
	result := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesPreview, request, protocol.CommandOptions{})
	if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("legacy text preview = %+v, %v; want explicit UTF-8 refusal", result.Value, result.Failure)
	}
	if status := git("status", "--porcelain"); status != "" {
		t.Fatalf("refused preview changed its destination: %s", status)
	}

	write(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, textFile, original)
	write(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, binaryFile, material)
	preview := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.Handoff)
	if !strings.Contains(readTaskPatch(t, r, preview), "GIT binary patch\n") || !utf8.ValidString(readTaskPatch(t, r, preview)) {
		t.Fatalf("reviewed binary patch = %q; want Git's binary representation", readTaskPatch(t, r, preview))
	}
	apply := protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest}
	receipt := r.must(delivery.TaskWorktreesApply, apply, "apply-native-binary-handoff").(*protocol.TaskTree)
	if receipt.ID != preview.Task.ID || receipt.Version == preview.Task.Version || receipt.State != protocol.TreeReady {
		t.Fatalf("receipt = %+v; want reviewed patch %+v", receipt, preview)
	}
	if staged, want := git("rev-parse", ":"+binaryFile), git("-C", testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "hash-object", "--", binaryFile); staged != want {
		t.Errorf("staged blob = %s; want %s", staged, want)
	}
	if got, err := os.ReadFile(filepath.Join(source, binaryFile)); err != nil || string(got) != material {
		t.Errorf("destination bytes = %q, %v; want %q", got, err, material)
	}
}

func TestWorkspacePatchRefusesUntrackedRepository(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-worktree-with-embedded-repository").(*protocol.TaskTree)

	const name = "nested"
	nested := filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, name)
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	git("-C", nested, "init", "--quiet", "--template=", "--initial-branch=main")
	git("-C", nested, "commit", "--quiet", "--allow-empty", "-m", "nested repository")
	if paths := git("-C", testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "ls-files", "--others", "--exclude-standard"); paths != name+"/" {
		t.Fatalf("untracked paths = %q; want one untracked repository directory", paths)
	}

	for _, query := range []struct {
		method delivery.Name
		input  any
	}{
		{delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}},
		{delivery.WorkspaceChangesList, protocol.ListChangesRequest{WorkspaceID: task.WorkspaceID, Mode: protocol.CompareAll}},
	} {
		result := r.Endpoint().Invoke(t.Context(), query.method, query.input, protocol.CommandOptions{})
		if !errors.Is(result.Failure, protocol.ErrInvalidParams) || !strings.Contains(result.Failure.Error(), name+"/") {
			t.Errorf("%s with an untracked repository = %+v, %v; want explicit patch refusal", query.method, result.Value, result.Failure)
		}
	}
	if err := os.Rename(nested, filepath.Join(t.TempDir(), name)); err != nil {
		t.Fatal(err)
	}
	const empty = "empty.txt"
	if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, empty), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	preview := r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "").(*protocol.Handoff)
	if !strings.Contains(readTaskPatch(t, r, preview), empty) {
		t.Fatalf("handoff omitted the ordinary empty file: %q", readTaskPatch(t, r, preview))
	}
}

func TestWorkspacePatchReportsAFileRemovedDuringRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	armGit := prepareTaskGitBoundary(t, &cfg)
	r := poMCPOpen(t, cfg)
	const name = "vanishing.txt"
	file := filepath.Join(source, name)
	if err := os.WriteFile(file, []byte("temporary content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	query := protocol.ListChangesRequest{WorkspaceID: testWorkspaceID(t, r.api, source), Mode: protocol.CompareAll}
	entered, proceed := armGit(beforeUntrackedInclusion)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	var caller sync.WaitGroup
	defer func() {
		cancel()
		if err := os.WriteFile(proceed, nil, 0o600); err != nil {
			t.Error(err)
		}
		caller.Wait()
	}()
	output := make(chan protocol.OperationResult, 1)
	caller.Go(func() {
		output <- r.Endpoint().Invoke(ctx, delivery.WorkspaceChangesList, query, protocol.CommandOptions{})
	})
	awaitTaskGitBoundary(t, ctx, entered, output)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proceed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	caller.Wait()
	result := <-output
	if !errors.Is(result.Failure, protocol.ErrInvalidParams) || !strings.Contains(result.Failure.Error(), name) {
		t.Fatalf("patch after the selected file disappeared = %+v, %v; want explicit patch refusal", result.Value, result.Failure)
	}
}
