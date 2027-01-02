package bootstrap

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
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
	client := connectRuntimeHTTP(t, r.Instance, 0)
	request := protocol.GetDiffRequest{WorkspaceID: testWorkspaceID(t, r.api, source), Mode: protocol.CompareAll, Format: protocol.DiffFormatRows}
	rows, err := client.GetDiff(t.Context(), request)
	if err != nil || len(rows.Files) != 2 {
		t.Fatalf("structured patch lost changes: %+v, %v", rows, err)
	}
	legacyFile, textFile := rows.Files[0].Change, rows.Files[1]
	if legacyFile.Path != legacy || legacyFile.Binary || !legacyFile.NonUTF8 || rows.Files[0].Reason != protocol.DiffReasonNonUTF8 || len(rows.Files[0].Rows) != 0 ||
		legacyFile.AddedLines == nil || *legacyFile.AddedLines != 1 || legacyFile.DeletedLines == nil || *legacyFile.DeletedLines != 1 {
		t.Fatalf("legacy file lost identity or counts: %+v", legacyFile)
	}
	if textFile.Change.Path != unicode || !slices.ContainsFunc(textFile.Rows, func(row protocol.DiffRow) bool { return row.Kind == protocol.DiffRowAdded && row.Text == "茶,2" }) {
		t.Fatalf("valid UTF-8 rows were lost: %+v", textFile)
	}
	request.Revision, request.Format = rows.Comparison.Revision, protocol.DiffFormatUnified
	unified, err := client.GetDiff(t.Context(), request)
	if err != nil || len(unified.Files) != 2 || unified.Files[0].Reason != protocol.DiffReasonNonUTF8 || unified.Files[0].Text != "" || !strings.Contains(unified.Files[1].Text, "+茶,2") {
		t.Fatalf("unified diff lost valid text or retained undecodable bytes: %+v, %v", unified, err)
	}
	write(unicode, "new bytes of the same shape\n")
	if _, err := client.GetDiff(t.Context(), request); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("the old revision authorized new file contents: %v", err)
	}
}

func TestWorkspaceChangesNameTheRepositoriesInside(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	bare, _ := taskWorktreeTestRepository(t)
	write := func(root, path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(source, "tracked.txt", "one\n")
	git("add", "--", "tracked.txt")
	git("commit", "--quiet", "-m", "start")
	write(source, "tracked.txt", "two\n")
	const committed, fresh = "vendored/committed", "fresh"
	for _, inside := range []string{filepath.Join(source, committed), filepath.Join(source, fresh), filepath.Join(bare, fresh)} {
		write(inside, "inside.txt", "inside\n")
		git("-C", inside, "init", "--quiet", "--template=")
	}
	git("-C", filepath.Join(source, committed), "add", "--all")
	git("-C", filepath.Join(source, committed), "commit", "--quiet", "-m", "inside")

	r := poMCPOpen(t, testRuntimeConfig(t))
	request := protocol.GetDiffRequest{WorkspaceID: testWorkspaceID(t, r.api, source), Mode: protocol.CompareUnstaged, Format: protocol.DiffFormatRows}
	compared, err := r.api.query[*protocol.Diff](t.Context(), delivery.WorkspaceDiffGet, request)
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, file := range compared.Files {
		shown = append(shown, fmt.Sprintf("%s %s %s %d", file.Change.Path, file.Change.Kind, file.Reason, len(file.Rows)))
	}
	if want := []string{fresh + " untracked repository 0", "tracked.txt modified  3", committed + " untracked repository 0"}; !slices.Equal(shown, want) {
		t.Fatalf("changes beside two repositories = %q; want %q", shown, want)
	}
	if err := os.RemoveAll(filepath.Join(source, fresh)); err != nil {
		t.Fatal(err)
	}
	request.Revision = compared.Comparison.Revision
	if _, err := r.api.query[*protocol.Diff](t.Context(), delivery.WorkspaceDiffGet, request); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("the old revision still stood for a repository that is gone: %v", err)
	}
	if listed := r.changes(bare, protocol.CompareAll).Data; len(listed) != 1 || listed[0].Path != fresh || listed[0].Kind != protocol.ChangeUntracked || listed[0].AddedLines != nil {
		t.Fatalf("changes of a folder with nothing but a repository = %+v", listed)
	}
}

func (r *poMCPRuntime) changes(path string, mode protocol.ComparisonMode) *protocol.Changes {
	r.t.Helper()
	return r.must(delivery.WorkspaceChangesList, protocol.ListChangesRequest{WorkspaceID: testWorkspaceID(r.t, r.api, path), Mode: mode}, "").(*protocol.Changes)
}

func diffChanges(value *protocol.Diff) []protocol.FileChange {
	rows := make([]protocol.FileChange, len(value.Files))
	for i, file := range value.Files {
		rows[i] = file.Change
	}
	return rows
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
	twin := filepath.Join(nested, "copy.bin")
	other := filepath.Join(nested, "other.bin")
	plain := filepath.Join(nested, "unconverted.bin")
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(source, ".gitattributes"), "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	pointer := func(data string) string {
		return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%x\nsize %d\n", sha256.Sum256([]byte(data)), len(data))
	}
	write(asset, pointer(original))
	write(twin, pointer(original))
	write(other, pointer("other asset"))
	write(plain, strings.Repeat("non-pointer", 200))
	git("-c", "filter.lfs.process=", "-c", "filter.lfs.clean=", "-c", "filter.lfs.required=false", "add", ".")
	git("commit", "--quiet", "-m", "track an LFS asset")
	write(asset, original)
	write(twin, original)
	write(other, "other asset")
	touched := time.Now().Add(-time.Hour)
	if err := os.Chtimes(asset, touched, touched); err != nil {
		t.Fatal(err)
	}

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	changes := func() []protocol.FileChange { return r.changes(nested, protocol.CompareAll).Data }
	if listed := changes(); len(listed) != 0 {
		t.Fatalf("the original LFS object appeared changed after a metadata update: %+v", listed)
	}
	write(asset, "Hydrated LFS asset\n")
	if listed := changes(); len(listed) != 1 || listed[0].Path != path || listed[0].Kind != protocol.ChangeModified || !listed[0].Binary {
		t.Fatalf("the edited LFS asset disappeared or became a textual pointer diff: %+v", listed)
	}
	write(plain, "replaced")
	if listed := changes(); len(listed) != 2 || listed[0].Path != path || listed[1].Path != "unconverted.bin" || !listed[1].Binary {
		t.Fatalf("an ordinary file with an LFS attribute disappeared: %+v", listed)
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
		{name: "recreated_tracked_path", withCommit: true},
		{name: "initial_staged_path"},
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

			listed := r.changes(source, protocol.CompareAll)
			visual := r.must(delivery.WorkspaceDiffGet, protocol.GetDiffRequest{WorkspaceID: listed.Comparison.WorkspaceID, Mode: protocol.CompareAll, Format: protocol.DiffFormatUnified}, "").(*protocol.Diff)
			if len(visual.Files) != 2 || !reflect.DeepEqual(listed.Data, diffChanges(visual)) {
				t.Fatalf("files for recreated or initial content: %+v, want %+v", visual, listed.Data)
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
	listed := r.changes(checkout, protocol.CompareAll)
	read := r.must(delivery.WorkspaceDiffGet, protocol.GetDiffRequest{WorkspaceID: listed.Comparison.WorkspaceID, Mode: protocol.CompareAll, Format: protocol.DiffFormatUnified}, "").(*protocol.Diff)
	if len(read.Files) != 2 || read.Files[0].Change.Path != draft || read.Files[1].Change.Path != tracked || !read.Files[0].Change.Unstaged || !read.Files[1].Change.Staged {
		t.Errorf("worktree comparison = %+v, want draft and staged edit", read)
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
	listed := r.changes(source, protocol.CompareAll)
	read := protocol.GetDiffRequest{WorkspaceID: listed.Comparison.WorkspaceID, Mode: protocol.CompareAll, Revision: listed.Comparison.Revision, Format: protocol.DiffFormatUnified}
	diff := r.must(delivery.WorkspaceDiffGet, read, "").(*protocol.Diff)
	if diff.Comparison.Before != protocol.BeforeHead || diff.Comparison.Head != git("rev-parse", "HEAD") {
		t.Fatalf("worktree baseline: %+v", diff.Comparison)
	}
	want := []struct {
		path, previous string
		status         protocol.ChangeKind
		binary         bool
	}{
		{path: tracked, status: protocol.ChangeModified},
		{path: untracked, status: protocol.ChangeUntracked},
		{path: modeOnly, status: protocol.ChangeModified},
		{path: binaryModeOnly, status: protocol.ChangeModified, binary: true},
		{path: binary, status: protocol.ChangeModified, binary: true},
		{path: after, previous: before, status: protocol.ChangeRenamed},
	}
	manifest := diffChanges(diff)
	if len(manifest) != len(want) {
		t.Fatalf("workspace diff has the wrong set of files: %+v", manifest)
	}
	if !reflect.DeepEqual(listed.Data, manifest) {
		t.Errorf("change list = %+v; want Git comparison %+v", listed.Data, manifest)
	}
	for _, expected := range want {
		if !slices.ContainsFunc(manifest, func(change protocol.FileChange) bool {
			return change.Path == expected.path && change.OldPath == expected.previous && change.Kind == expected.status && change.Binary == expected.binary &&
				(!change.Binary || change.AddedLines == nil && change.DeletedLines == nil)
		}) {
			t.Errorf("workspace diff lacks %+v: %+v", expected, manifest)
		}
	}
	base := read
	base.Mode, base.Revision = protocol.CompareBase, ""
	if got := r.must(delivery.WorkspaceDiffGet, base, "").(*protocol.Diff); got.Comparison.Before != protocol.BeforeMergeBase || got.Comparison.BaseCommit != diff.Comparison.Head {
		t.Fatalf("base comparison: %+v", got.Comparison)
	}
	invalid := read
	invalid.ChangeIDs = []string{"../outside"}
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrChangeInvalid)
	invalid = read
	invalid.Mode = protocol.CompareUnstaged
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrWorkspaceChanged)
	invalid = read
	invalid.WorkspaceID = testWorkspaceID(t, r.api, t.TempDir())
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrVcsUnavailable)
	invalid = read
	invalid.Mode = "invalid"
	r.mustFail(delivery.WorkspaceDiffGet, invalid, "", protocol.ErrInvalidParams)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-diff"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(installed.ID), fixtureCommandKey("uninstall-diff"))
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
	listed := r.changes(source, protocol.CompareAll)
	request := protocol.GetDiffRequest{WorkspaceID: listed.Comparison.WorkspaceID, Mode: protocol.CompareAll, Format: protocol.DiffFormatRows}
	if len(listed.Data) != 1 || listed.Data[0].Path != name || listed.Data[0].Kind != protocol.ChangeModified ||
		listed.Data[0].AddedLines == nil || *listed.Data[0].AddedLines != 1 || listed.Data[0].DeletedLines == nil || *listed.Data[0].DeletedLines != 1 {
		t.Errorf("change list should contain one type change with both line counts: %+v", listed.Data)
	}
	read := r.must(delivery.WorkspaceDiffGet, request, "").(*protocol.Diff)
	if len(read.Files) != 1 {
		t.Errorf("type change should be one complete file: %+v", read.Files)
	} else {
		change := read.Files[0].Change
		if change.Path != name || change.Kind != protocol.ChangeModified || change.AddedLines == nil || *change.AddedLines != 1 || change.DeletedLines == nil || *change.DeletedLines != 1 {
			t.Errorf("type change lost evidence from one of its fragments: %+v", change)
		}
	}

	request.Format = protocol.DiffFormatUnified
	unified := r.must(delivery.WorkspaceDiffGet, request, "").(*protocol.Diff)
	if len(unified.Files) != 1 || strings.Count(unified.Files[0].Text, "diff --git ") != 2 {
		t.Fatalf("type change lost a file fragment: %+v", unified)
	}
}

func TestWorkspaceDiffCountsOnlyRowsSelectedForDisplay(t *testing.T) {
	root, git := taskWorktreeTestRepository(t)
	note := filepath.Join(root, "note.txt")
	if err := os.WriteFile(note, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "note.txt")
	git("commit", "--quiet", "-m", "old note")
	if err := os.WriteFile(note, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	const lines = 1_000_001
	if err := os.WriteFile(filepath.Join(root, "data.csv"), bytes.Repeat([]byte("1\n"), lines), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	list := r.changes(root, protocol.CompareAll)
	if len(list.Data) != 2 || list.Data[0].AddedLines == nil || *list.Data[0].AddedLines != lines || list.Data[1].Path != "note.txt" {
		t.Fatalf("changes beside a large file = %+v", list.Data)
	}
	request := protocol.GetDiffRequest{WorkspaceID: list.Comparison.WorkspaceID, Revision: list.Comparison.Revision, Mode: list.Comparison.Mode, Format: protocol.DiffFormatSummary}
	summary := r.must(delivery.WorkspaceDiffGet, request, "").(*protocol.Diff)
	if !reflect.DeepEqual(diffChanges(summary), list.Data) {
		t.Fatalf("diff summary lost file identity: %+v", summary)
	}
	request.Format = protocol.DiffFormatRows
	request.ChangeIDs = []string{list.Data[1].ID}
	view := r.must(delivery.WorkspaceDiffGet, request, "").(*protocol.Diff)
	want := []protocol.DiffRow{
		{Kind: protocol.DiffRowDeleted, LeftLine: 1, Text: "old", NoNewline: true},
		{Kind: protocol.DiffRowAdded, RightLine: 1, Text: "new", NoNewline: true},
	}
	if len(view.Files) != 1 || view.Files[0].Change.ID != list.Data[1].ID || len(view.Files[0].Rows) != 3 || !slices.Equal(view.Files[0].Rows[1:], want) {
		t.Fatalf("selected note lost its last lines: %+v", view.Files)
	}
	request.ChangeIDs = nil
	r.mustFail(delivery.WorkspaceDiffGet, request, "", protocol.ErrInvalidParams)
}
