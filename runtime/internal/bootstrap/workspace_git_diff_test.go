package bootstrap

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceGitDiffKeepsOtherFilesWhenPatchTextHasLegacyEncoding(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const legacy, unicode = "legacy.csv", "unicode.txt"
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, path), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(legacy, "caf\xe9,1\n")
	write(unicode, "tea,1\n")
	git("add", ".")
	git("commit", "--quiet", "-m", "two encodings")
	write(legacy, "caf\xe9,2\n")
	write(unicode, "茶,2\n")

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	rpc, err := runtimehttp.NewRPCHandler(r.Endpoint())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(rpc)
	t.Cleanup(server.Close)
	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	read := func(format protocol.DiffFormat) (*protocol.Diff, error) {
		request := protocol.GetDiffRequest{Workspace: protocol.WorkspaceRef{Path: source}, Format: format}
		if format != protocol.DiffFormatRaw {
			request.Limit = new(3)
		}
		return client.GetWorkspaceDiff(t.Context(), request, protocol.CallOptions{})
	}
	rows, err := read(protocol.DiffFormatRows)
	if err != nil || rows.Rows == nil || rows.Rows.Truncated || len(rows.Rows.Files) != 2 {
		t.Fatalf("structured patch lost changes: %+v, %v", rows, err)
	}
	legacyFile, textFile := rows.Rows.Files[0], rows.Rows.Files[1]
	if legacyFile.Path != legacy || legacyFile.Binary || !legacyFile.NonUTF8Patch || len(legacyFile.Rows) != 0 ||
		legacyFile.Added == nil || *legacyFile.Added != 1 || legacyFile.Removed == nil || *legacyFile.Removed != 1 {
		t.Fatalf("legacy file lost its identity or line statistics: %+v", legacyFile)
	}
	if textFile.Path != unicode || !slices.ContainsFunc(textFile.Rows, func(row protocol.DiffRow) bool {
		return row.Type == protocol.DiffRowAdded && row.Code != nil && *row.Code == "茶,2"
	}) {
		t.Fatalf("valid UTF-8 rows were lost: %+v", textFile)
	}
	visual, err := read(protocol.DiffFormatVisual)
	if err != nil || visual.Visual == nil || visual.Visual.Truncated || len(visual.Visual.Manifest) != 2 || !visual.Visual.Manifest[0].NonUTF8Patch ||
		!strings.Contains(visual.Visual.Patch, "+茶,2") || strings.Contains(visual.Visual.Patch, legacy) {
		t.Fatalf("visual patch lost valid text or retained undecodable bytes: %+v, %v", visual, err)
	}
	if _, err := read(protocol.DiffFormatRaw); !errors.Is(err, protocol.ErrUnsupportedMime) || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("raw patch refusal = %v, want the precise encoding failure", err)
	}
}

func TestWorkspaceGitDiffRecognizesTheStoredLFSContent(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const path = "asset.bin"
	const original = "hydrated LFS asset\n"
	nested := filepath.Join(source, "assets")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(nested, path)
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(source, ".gitattributes"), "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	write(asset, fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%x\nsize %d\n", sha256.Sum256([]byte(original)), len(original)))
	git("-c", "filter.lfs.process=", "-c", "filter.lfs.clean=", "-c", "filter.lfs.required=false", "add", ".")
	git("commit", "--quiet", "-m", "track an LFS asset")
	write(asset, original)
	touched := time.Now().Add(-time.Hour)
	if err := os.Chtimes(asset, touched, touched); err != nil {
		t.Fatal(err)
	}

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	workspace := protocol.WorkspaceRef{Path: nested}
	changes := func() []protocol.WorkspaceFileChange {
		return r.must(delivery.WorkspaceChangesList, protocol.WorkspaceQuery{Workspace: workspace}, "").(*protocol.List[protocol.WorkspaceFileChange]).Data
	}
	if listed := changes(); len(listed) != 0 {
		t.Fatalf("the original LFS object appeared changed after a metadata update: %+v", listed)
	}
	write(asset, "Hydrated LFS asset\n")
	if listed := changes(); len(listed) != 1 || listed[0].Path != path || listed[0].Status != protocol.FileStatusModified || !listed[0].Binary {
		t.Fatalf("the edited LFS asset disappeared or became a textual pointer diff: %+v", listed)
	}
	if unchanged := git("-C", nested, "ls-files", "-v", "--", path); unchanged != "H "+path {
		t.Fatalf("the comparison changed the user's source index: %q", unchanged)
	}
}

func TestWorkspaceChangesUseTheSameGitComparisonAsDiff(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		withCommit bool
	}{
		{name: "recreated tracked path", withCommit: true},
		{name: "initial staged path"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			source, git := taskWorktreeTestRepository(t)
			const material = "material.txt"
			path := filepath.Join(source, material)
			if err := os.WriteFile(path, []byte("first line\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			git("add", "--", material)
			if scenario.withCommit {
				git("commit", "--quiet", "-m", "initial material")
				git("rm", "--cached", "--", material)
				if err := os.WriteFile(path, []byte("new material\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(source, "asset.bin"), []byte("\x00asset"), 0o600); err != nil {
				t.Fatal(err)
			}

			cfg := testRuntimeConfig(t)
			cfg.defaultWorkspacePath = source
			r := poMCPOpen(t, cfg)
			workspace := protocol.WorkspaceRef{Path: source}
			visual := r.must(delivery.WorkspaceDiffGet, protocol.GetDiffRequest{
				Workspace: workspace, Format: protocol.DiffFormatVisual,
			}, "").(*protocol.Diff).Visual
			if visual == nil || visual.Truncated || len(visual.Manifest) != 2 {
				t.Fatalf("worktree comparison = %+v; want both files", visual)
			}
			listed := r.must(delivery.WorkspaceChangesList, protocol.WorkspaceQuery{Workspace: workspace}, "").(*protocol.List[protocol.WorkspaceFileChange])
			if !reflect.DeepEqual(listed.Data, visual.Manifest) {
				t.Fatalf("change list = %+v; want Git comparison %+v", listed.Data, visual.Manifest)
			}
		})
	}
}

func TestWorkspaceGitComparisonKeepsLinkedSplitIndexUntouched(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const tracked, draft = "tracked.txt", "draft.txt"
	write := func(dir, name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(source, tracked, "original\n")
	git("add", "--", tracked)
	git("commit", "--quiet", "-m", "original material")
	checkout := filepath.Join(t.TempDir(), "checkout")
	git("worktree", "add", "--quiet", "--detach", checkout, "HEAD")
	git("-C", checkout, "update-index", "--split-index")
	write(checkout, tracked, "updated material\n")
	git("-C", checkout, "add", "--", tracked)
	write(checkout, draft, "new draft\n")

	index := git("-C", checkout, "rev-parse", "--path-format=absolute", "--shared-index-path")
	if index == "" {
		t.Fatal("Git did not create a shared index for the linked checkout")
	}
	previous := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(index, previous, previous); err != nil {
		t.Fatal(err)
	}

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = checkout
	r := poMCPOpen(t, cfg)
	visual := r.must(delivery.WorkspaceDiffGet, protocol.GetDiffRequest{
		Workspace: protocol.WorkspaceRef{Path: checkout}, Format: protocol.DiffFormatVisual,
	}, "").(*protocol.Diff).Visual
	if visual == nil || len(visual.Manifest) != 2 || visual.Manifest[0].Path != draft || visual.Manifest[1].Path != tracked {
		t.Errorf("worktree comparison = %+v; want the draft and the staged edit", visual)
	}
	info, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(previous) {
		t.Errorf("source shared index modification time = %s; want %s", info.ModTime(), previous)
	}
}

func TestWorkspaceGitDiffPreservesFileIdentities(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const (
		tracked        = "client notes.txt"
		untracked      = "new draft.txt"
		modeOnly       = "scripts b/start.sh"
		binaryModeOnly = "assets and b/native.bin"
		binary         = "assets and b/blob.bin"
		before         = "previous name.txt"
		after          = "new name.txt"
	)
	write := func(path, contents string) {
		t.Helper()
		file := filepath.Join(source, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(tracked, "old notes\n")
	write(modeOnly, "#!/bin/sh\n")
	write(binaryModeOnly, "\x00unchanged executable\n")
	write(binary, "\x00old asset\n")
	write(before, "renamed without content changes\n")
	git("add", ".")
	git("commit", "--quiet", "-m", "original files")
	git("branch", "main")
	git("config", "core.filemode", "false")
	git("update-index", "--chmod=+x", "--", modeOnly, binaryModeOnly)
	git("mv", "--", before, after)
	write(tracked, "updated notes\n")
	write(binary, "\x00updated asset\n")
	write(untracked, "new draft\n")

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "diff"))
	workspace := protocol.WorkspaceRef{Path: source}
	read := protocol.GetDiffRequest{Workspace: workspace, Format: protocol.DiffFormatVisual, Mode: protocol.DiffModeWorktree}
	diff := r.must(delivery.WorkspaceDiffGet, read, "").(*protocol.Diff)
	if diff.Baseline.Type != protocol.DiffBaselineHead || diff.Baseline.Commit != git("rev-parse", "HEAD") {
		t.Fatalf("worktree baseline: %+v", diff.Baseline)
	}
	want := []struct {
		path, previous string
		status         protocol.FileStatus
		binary         bool
	}{
		{path: tracked, status: protocol.FileStatusModified},
		{path: untracked, status: protocol.FileStatusUntracked},
		{path: modeOnly, status: protocol.FileStatusModified},
		{path: binaryModeOnly, status: protocol.FileStatusModified, binary: true},
		{path: binary, status: protocol.FileStatusModified, binary: true},
		{path: after, previous: before, status: protocol.FileStatusRenamed},
	}
	if diff.Visual == nil || len(diff.Visual.Manifest) != len(want) {
		t.Fatalf("workspace diff has the wrong set of files: %+v", diff.Visual)
	}
	listed := r.must(delivery.WorkspaceChangesList, protocol.WorkspaceQuery{Workspace: workspace}, "").(*protocol.List[protocol.WorkspaceFileChange])
	if !reflect.DeepEqual(listed.Data, diff.Visual.Manifest) {
		t.Errorf("change list = %+v; want Git comparison %+v", listed.Data, diff.Visual.Manifest)
	}
	for _, expected := range want {
		if !slices.ContainsFunc(diff.Visual.Manifest, func(change protocol.WorkspaceFileChange) bool {
			return change.Path == expected.path && change.PreviousPath == expected.previous && change.Status == expected.status && change.Binary == expected.binary &&
				(!change.Binary || change.Added == nil && change.Removed == nil)
		}) {
			t.Errorf("workspace diff lacks %+v: %+v", expected, diff.Visual.Manifest)
		}
	}
	base := read
	base.Mode = protocol.DiffModeBase
	if got := r.must(delivery.WorkspaceDiffGet, base, "").(*protocol.Diff); got.Baseline.Type != protocol.DiffBaselineMergeBase || got.Baseline.Commit != diff.Baseline.Commit {
		t.Fatalf("base comparison: %+v", got.Baseline)
	}
	invalid := read
	invalid.Path = "../outside"
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrPathOutsideRoot)
	invalid = read
	invalid.Workspace.Path = t.TempDir()
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrVcsUnavailable)
	invalid = read
	invalid.Mode = "invalid"
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrInvalidParams)

	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID}, "disable-diff")
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-diff")
	if got := r.must(delivery.WorkspaceDiffGet, read, ""); !reflect.DeepEqual(got, diff) {
		t.Fatal("uninstall changed workspace evidence")
	}
	if data, err := os.ReadFile(filepath.Join(source, untracked)); err != nil || string(data) != "new draft\n" {
		t.Fatalf("uninstall changed the untracked file: %q, %v", data, err)
	}
}

func TestWorkspaceGitDiffProjectsTypeChangesAsOneFile(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const name, target = "material.txt", "target.txt"
	for _, file := range []string{name, target} {
		if err := os.WriteFile(filepath.Join(source, file), []byte("original\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("config", "core.symlinks", "true")
	git("add", "--", name, target)
	git("commit", "--quiet", "-m", "regular files")
	file := filepath.Join(source, name)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, file); err != nil {
		t.Fatal(err)
	}
	if got := git("diff", "--name-status", "HEAD"); got != "T\t"+name {
		t.Fatalf("Git changes = %q; want one type change for %q", got, name)
	}

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	request := protocol.GetDiffRequest{Workspace: protocol.WorkspaceRef{Path: source}, Format: protocol.DiffFormatRows}
	listed := r.must(delivery.WorkspaceChangesList, protocol.WorkspaceQuery{Workspace: request.Workspace}, "").(*protocol.List[protocol.WorkspaceFileChange])
	if len(listed.Data) != 1 || listed.Data[0].Path != name || listed.Data[0].Status != protocol.FileStatusModified ||
		listed.Data[0].Added == nil || *listed.Data[0].Added != 1 || listed.Data[0].Removed == nil || *listed.Data[0].Removed != 1 {
		t.Errorf("change list should contain one type change with both line counts: %+v", listed.Data)
	}
	read := r.must(delivery.WorkspaceDiffGet, request, "").(*protocol.Diff)
	if read.Rows == nil || read.Rows.Truncated || len(read.Rows.Files) != 1 {
		t.Errorf("type change should be one complete file: %+v", read.Rows)
	} else {
		change := read.Rows.Files[0]
		if change.Path != name || change.Status != protocol.FileStatusModified || change.Added == nil || *change.Added != 1 || change.Removed == nil || *change.Removed != 1 {
			t.Errorf("type change lost evidence from one of its fragments: %+v", change)
		}
	}

	request.Format = protocol.DiffFormatVisual
	request.Limit = new(2)
	bounded := r.must(delivery.WorkspaceDiffGet, request, "").(*protocol.Diff)
	if bounded.Visual == nil || !bounded.Visual.Truncated || len(bounded.Visual.Manifest) != 0 || bounded.Visual.Patch != "" {
		t.Errorf("row limit exposed a partial file type change: %+v", bounded.Visual)
	}
}
