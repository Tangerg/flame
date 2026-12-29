package bootstrap

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceDirectoryPagesKeepNameOrder(t *testing.T) {
	workspace := t.TempDir()
	const count, limit = 850, 100
	wanted := []string{"guide", "spec"}
	for _, folder := range wanted {
		if err := os.Mkdir(filepath.Join(workspace, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= count; i++ {
		prefix := "report"
		if i == 2 {
			prefix = "REPORT"
		}
		wanted = append(wanted, fmt.Sprintf("%s-%03d.md", prefix, i))
	}
	for _, name := range slices.Backward(wanted[2:]) {
		if err := os.WriteFile(filepath.Join(workspace, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = workspace
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	request := protocol.ListFilesRequest{
		WorkspaceID:    testWorkspaceID(t, r.api, workspace),
		IncludeIgnored: true,
		PageQuery:      protocol.PageQuery{Limit: new(limit)},
	}
	pageIndex := 0
	for expected := range slices.Chunk(wanted, limit) {
		pageIndex++
		page, err := r.api.query[*protocol.Files](ctx, "files.list", request)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Data) != len(expected) {
			t.Fatalf("page %d has %d entries, want %d", pageIndex, len(page.Data), len(expected))
		}
		for index, entry := range page.Data {
			if filepath.Base(entry.Path) != expected[index] {
				t.Fatalf("page %d entry %d is %q, want %q", pageIndex, index, filepath.Base(entry.Path), expected[index])
			}
		}
		request.Cursor = page.NextCursor
	}
	if request.Cursor != "" {
		t.Fatal("a continuation followed the final directory entry")
	}
}

func TestWorkspaceDirectoryCursorRejectsReplacedDirectory(t *testing.T) {
	workspace := t.TempDir()
	selected := filepath.Join(workspace, "selected")
	replacement := filepath.Join(workspace, "replacement")
	stamp := time.Unix(1_700_000_000, 0)
	for _, directory := range []struct {
		path  string
		names [3]string
	}{
		{selected, [3]string{"a.txt", "b.txt", "c.txt"}},
		{replacement, [3]string{"d.txt", "e.txt", "f.txt"}},
	} {
		if err := os.Mkdir(directory.path, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, name := range directory.names {
			if err := os.WriteFile(filepath.Join(directory.path, name), []byte(name), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(directory.path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	firstInfo, err := os.Stat(selected)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = workspace
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	request := protocol.ListFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, workspace), Directory: "selected", IncludeIgnored: true,
		PageQuery: protocol.PageQuery{Limit: new(1)},
	}
	first, err := r.api.query[*protocol.Files](ctx, "files.list", request)
	if err != nil || first.NextCursor == "" || len(first.Data) != 1 {
		t.Fatalf("first page of the original directory = %+v, %v; want one entry and a continuation", first, err)
	}
	request.Cursor = first.NextCursor
	if page, err := r.api.query[*protocol.Files](ctx, "files.list", request); err != nil || len(page.Data) != 1 {
		t.Fatalf("second page of the original directory = %+v, %v; want one entry", page, err)
	}
	if err := os.Rename(selected, filepath.Join(workspace, "previous")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, selected); err != nil {
		t.Fatal(err)
	}
	secondInfo, err := os.Stat(selected)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(firstInfo, secondInfo) || !firstInfo.ModTime().Equal(secondInfo.ModTime()) || firstInfo.Size() != secondInfo.Size() {
		t.Fatal("the directories are not distinct ones of the same modification time and size")
	}
	if page, err := r.api.query[*protocol.Files](ctx, "files.list", request); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("accepted the original cursor on a different directory: %+v, %v", page, err)
	}
	request.Cursor = ""
	want := []string{"d.txt", "e.txt", "f.txt"}
	var names []string
	for range want {
		page, err := r.api.query[*protocol.Files](ctx, "files.list", request)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range page.Data {
			names = append(names, filepath.Base(entry.Path))
		}
		request.Cursor = page.NextCursor
		if request.Cursor == "" {
			break
		}
	}
	slices.Sort(names)
	if request.Cursor != "" || !slices.Equal(names, want) {
		t.Fatalf("listing of the replacement = %q, continued = %t; want all of %q", names, request.Cursor != "", want)
	}
}

func TestWorkspaceDirectoryCursorReportsRemainingScanWork(t *testing.T) {
	workspace, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	const directory, entriesAtBudget = "generated", 256
	if err := os.WriteFile(filepath.Join(workspace, ".gitignore"), []byte("/generated/*\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(workspace, directory), 0o700); err != nil {
		t.Fatal(err)
	}
	writeEntry := func(index int) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(workspace, directory, strconv.Itoa(index)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := range entriesAtBudget {
		writeEntry(i)
	}

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = workspace
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	request := protocol.ListFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, workspace), Directory: directory,
		PageQuery: protocol.PageQuery{Limit: new(1)},
	}
	page, err := r.api.query[*protocol.Files](ctx, "files.list", request)
	covered := func(page *protocol.Files, exhausted bool) bool {
		return page.Scanned == entriesAtBudget && page.Excluded == entriesAtBudget && page.BudgetExhausted == exhausted
	}
	if err != nil || len(page.Data) != 0 || page.NextCursor != "" || !covered(page, false) {
		t.Fatalf("directory ending at the scan budget = %+v, %v; want complete coverage", page, err)
	}

	writeEntry(entriesAtBudget)
	page, err = r.api.query[*protocol.Files](ctx, "files.list", request)

	if err != nil || len(page.Data) != 0 || page.NextCursor == "" || !covered(page, true) {
		t.Fatalf("directory extending beyond the scan budget = %+v, %v; want continuation", page, err)
	}
	request.Cursor = page.NextCursor
	page, err = r.api.query[*protocol.Files](ctx, "files.list", request)
	if err != nil || len(page.Data) != 0 || page.NextCursor != "" || page.Scanned != 1 || page.Excluded != 1 || page.BudgetExhausted {
		t.Fatalf("resumed directory listing = %+v, %v; want the last excluded entry", page, err)
	}
}

func TestWorkspaceFileListsUseTheSelectedGitRepository(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "outer checkout")
	const name = "nested"
	nested := filepath.Join(source, name)
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	git("-C", nested, "init", "--quiet", "--template=", "--initial-branch=main")
	const owned, ignored, rules = "notes.txt", "local.txt", ".gitignore"
	for _, file := range []struct{ name, content string }{
		{owned, "nested repository notes\n"},
		{ignored, "ignored locally\n"},
		{rules, ignored + "\n"},
	} {
		if err := os.WriteFile(filepath.Join(nested, file.name), []byte(file.content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("-C", nested, "add", "--", owned, rules)
	git("-C", nested, "commit", "--quiet", "-m", "nested checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	want := []string{name + "/" + rules, name + "/" + owned}

	verify := func(location string) {
		t.Helper()
		for _, recursive := range []bool{false, true} {
			page, err := r.api.query[*protocol.Files](ctx, "files.list", protocol.ListFilesRequest{
				WorkspaceID: testWorkspaceID(t, r.api, source), Directory: name, Recursive: recursive,
			})
			if err != nil {
				t.Errorf("list %s, recursive=%t: %v", location, recursive, err)
				continue
			}
			paths := make([]string, 0, len(page.Data))
			for _, entry := range page.Data {
				if entry.Kind != protocol.FileEntryFile {
					t.Errorf("list %s, recursive=%t returned a non-file: %+v", location, recursive, entry)
				}
				paths = append(paths, entry.Path)
			}
			slices.Sort(paths)
			if !slices.Equal(paths, want) {
				t.Errorf("list %s, recursive=%t returned %q; want %q", location, recursive, paths, want)
			}
		}
	}
	verify("untracked nested repository")
	git("add", "--", name)
	verify("tracked gitlink")
}

func TestWorkspaceDirectoryListingTreatsNamesAsLiteralPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not support colons in file names")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	const rules, hidden, visible = ".gitignore", ":(literal)hidden.txt", ":(glob)visible.txt"
	for _, file := range []struct{ name, content string }{
		{rules, hidden + "\ncache*/\nreport*\n"},
		{hidden, "ignored\n"},
		{visible, "visible\n"},
	} {
		if err := os.WriteFile(filepath.Join(source, file.name), []byte(file.content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, directory := range []string{"cache*", "cache-data"} {
		if err := os.Mkdir(filepath.Join(source, directory), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"cache-data/tracked", "report*", "report.txt"} {
		if err := os.WriteFile(filepath.Join(source, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--force", "--", "cache-data/tracked", "report.txt")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	page, err := r.api.query[*protocol.Files](t.Context(), "files.list", protocol.ListFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, source),
	})
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(page.Data))
	for _, entry := range page.Data {
		paths = append(paths, entry.Path)
	}
	slices.Sort(paths)
	if want := []string{rules, visible, "cache-data", "report.txt"}; !slices.Equal(paths, want) {
		t.Fatalf("directory listing = %q; want %q", paths, want)
	}
}

func TestWorkspaceFileCatalogPinsNamesAndVersionsAcrossPages(t *testing.T) {
	workspace, git := taskWorktreeTestRepository(t)
	for _, name := range []string{
		"needle", "needle-a", "needle-b", "needle-c", "needle-d", "where-needle/data.txt", "unrelated.txt",
	} {
		target := filepath.Join(workspace, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--all")
	if err := os.Remove(filepath.Join(workspace, "needle-b")); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = workspace
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	request := protocol.ListFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, workspace), Recursive: true,
		NameQuery: "needle", PageQuery: protocol.PageQuery{Limit: new(2)},
	}
	first, err := r.api.query[*protocol.Files](ctx, "files.list", request)
	if err != nil {
		t.Fatal(err)
	}
	if first.NextCursor == "" || len(first.Data) != 2 || first.Data[0].Path != "needle" || first.Data[0].Bytes != "6" || first.Data[0].Version == "" || first.Data[1].Path != "needle-a" || first.Revision == "" {
		t.Fatalf("first catalog page = %+v", first)
	}
	if first.Scanned != 7 || first.Excluded != 1 {
		t.Fatalf("first page coverage = %+v", first)
	}
	request.Cursor = first.NextCursor
	second, err := r.api.query[*protocol.Files](ctx, "files.list", request)
	if err != nil || second.Revision != first.Revision || len(second.Data) != 2 || second.Data[0].Path != "needle-c" || second.Data[1].Path != "needle-d" {
		t.Fatalf("second page = %+v, %v", second, err)
	}
	request.NameQuery = "unrelated"
	if _, err := r.api.query[*protocol.Files](ctx, "files.list", request); !errors.Is(err, protocol.ErrCursorInvalid) {
		t.Fatalf("another query accepted a cursor: %v", err)
	}
	request.NameQuery = "needle"
	for _, name := range []string{"needle-a", "needle-d"} {
		if err := os.Remove(filepath.Join(workspace, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.api.query[*protocol.Files](ctx, "files.list", request); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("catalog joined different revisions: %v", err)
	}
	request.Cursor = ""
	request.Revision = first.Revision
	if _, err := r.api.query[*protocol.Files](ctx, "files.list", request); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("stale explicit revision accepted: %v", err)
	}
	request.Revision = ""
	request.Glob = "needle-*"
	fresh, err := r.api.query[*protocol.Files](ctx, "files.list", request)
	if err != nil || len(fresh.Data) != 1 || fresh.Data[0].Path != "needle-c" || fresh.NextCursor != "" || fresh.Revision == first.Revision {
		t.Fatalf("filtered catalog: %+v, %v", fresh, err)
	}
	request.Glob, request.NameQuery = "", "Where data"
	inFolder, err := r.api.query[*protocol.Files](ctx, "files.list", request)
	if err != nil || len(inFolder.Data) != 1 || inFolder.Data[0].Path != "where-needle/data.txt" {
		t.Fatalf("words of a path: %+v, %v", inFolder, err)
	}
}
