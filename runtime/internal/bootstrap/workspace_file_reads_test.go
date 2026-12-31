package bootstrap

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceFileWindowsAndRawSnapshot(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const source = "\ufeffα\r\n猫.x\r\nlast"
	write([]byte(source))
	r := poMCPOpen(t, testRuntimeConfig(t))
	id := testWorkspaceID(t, r.api, root)
	ctx := t.Context()
	page, err := r.api.query[*protocol.Files](ctx, "files.list", protocol.ListFilesRequest{WorkspaceID: id})
	if err != nil || len(page.Data) != 1 {
		t.Fatalf("list source: %+v %v", page, err)
	}
	req := protocol.ReadFileRequest{WorkspaceID: id, Path: "notes.txt", Mode: protocol.ReadText, Version: page.Data[0].Version, FirstLine: new(2), LineCount: new(1)}
	window, err := r.api.query[*protocol.FileRead](ctx, "files.read", req)
	if err != nil || window.Text == nil || *window.Text != "猫.x" || window.File != nil || window.FirstLine != 2 || window.LastLine != 2 || window.Range.Start != "7" || window.Range.End != "12" || window.Version != req.Version || !window.Truncated || window.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(source))) {
		t.Fatalf("read line: %+v %v", window, err)
	}
	req.FirstLine = nil
	req.LineCount = new(2)
	req.FromEnd = true
	tail, err := r.api.query[*protocol.FileRead](ctx, "files.read", req)
	if err != nil || tail.Text == nil || *tail.Text != "猫.x\r\nlast" || tail.FirstLine != 2 || tail.LastLine != 3 || tail.Range.Start != "7" || tail.Range.End != tail.Bytes || !tail.Truncated {
		t.Fatalf("tail: %+v %v", tail, err)
	}
	req.ByteLimit = new(4)
	tail, err = r.api.query[*protocol.FileRead](ctx, "files.read", req)
	if err != nil || tail.Text == nil || *tail.Text != "last" || tail.FirstLine != 3 || tail.Range.Start != "14" {
		t.Fatalf("byte-limited tail: %+v %v", tail, err)
	}
	req.FirstLine = new(1)
	if _, err := r.api.query[*protocol.FileRead](ctx, "files.read", req); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("tail with first line: %v", err)
	}
	req.FirstLine = nil
	req.Mode = protocol.ReadRaw
	if _, err := r.api.query[*protocol.FileRead](ctx, "files.read", req); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("raw with text options: %v", err)
	}
	blob := []byte{0, 0xff, '\n', 0x80}
	write(blob)
	req = protocol.ReadFileRequest{WorkspaceID: id, Path: "notes.txt", Mode: protocol.ReadText, Version: page.Data[0].Version}
	if _, err := r.api.query[*protocol.FileRead](ctx, "files.read", req); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("stale read: %v", err)
	}
	req.Version = ""
	if _, err := r.api.query[*protocol.FileRead](ctx, "files.read", req); !errors.Is(err, protocol.ErrMediaUnsupported) {
		t.Fatalf("binary text: %v", err)
	}
	req.Mode = protocol.ReadRaw
	raw, err := r.api.query[*protocol.FileRead](ctx, "files.read", req)
	if err != nil || raw.Text != nil || raw.File == nil || raw.SHA256 != raw.File.SHA256 || raw.Range.Start != "0" || raw.Range.End != "4" || raw.Truncated {
		t.Fatalf("raw snapshot=%+v, %v", raw, err)
	}
	write([]byte("new\n"))
	content, err := r.Endpoint().ReadContent(ctx, raw.File.Ref)
	if err != nil || !bytes.Equal(content.Data, blob) {
		t.Fatalf("changed snapshot=%+v, %v", content, err)
	}
	req.Mode = protocol.ReadText
	req.FirstLine = new(2)
	empty, err := r.api.query[*protocol.FileRead](ctx, "files.read", req)
	if err != nil || empty.Text == nil || *empty.Text != "" || empty.FirstLine != 2 || empty.LastLine != 2 || empty.Range.Start != "4" || empty.Range.End != "4" {
		t.Fatalf("trailing line=%+v, %v", empty, err)
	}
}

func TestWorkspaceFileWindowKeepsTheRequestedLine(t *testing.T) {
	root := t.TempDir()
	const source = "\ufefftoo-long\r\nabcd\r\n猫\r\nz\r\nend"
	if err := os.WriteFile(filepath.Join(root, "lines.txt"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	req := protocol.ReadFileRequest{
		WorkspaceID: testWorkspaceID(t, r.api, root), Path: "lines.txt", Mode: protocol.ReadText,
		Focus: &protocol.FileFocus{Line: 3, Before: 200}, ByteLimit: new(7),
	}
	read := func() (*protocol.FileRead, error) {
		return r.api.query[*protocol.FileRead](t.Context(), "files.read", req)
	}
	window, err := read()
	if err != nil || window.Text == nil || *window.Text != "猫\r\nz" || window.FirstLine != 3 || window.LastLine != 4 ||
		window.Range != (protocol.Range{Start: "19", End: "25"}) || !window.Truncated || window.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(source))) {
		t.Fatalf("focus lost to earlier or later lines: %+v %v", window, err)
	}
	req.Focus = &protocol.FileFocus{Line: 1}
	empty, err := read()
	if err != nil || empty.Text == nil || *empty.Text != "" || empty.FirstLine != 0 || empty.LastLine != 0 || !empty.Truncated || empty.Range != (protocol.Range{Start: "3", End: "3"}) {
		t.Fatalf("oversized focus: %+v %v", empty, err)
	}
	req.Focus.Line = 5
	req.ByteLimit = nil
	whole, err := read()
	if err != nil || whole.Text == nil || *whole.Text != strings.TrimPrefix(source, "\ufeff") || whole.FirstLine != 1 || whole.LastLine != 5 || whole.Truncated {
		t.Fatalf("small file: %+v %v", whole, err)
	}
	req.Focus.Line = 6
	if _, err := read(); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("missing line: %v", err)
	}
}

func TestWorkspaceFileVersionsFollowTheSelectedDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "file.txt"), []byte("needle"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("docs", filepath.Join(root, "reading")); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	id := testWorkspaceID(t, r.api, root)
	check := func(path, version string) {
		t.Helper()
		file, err := r.api.query[*protocol.FileRead](t.Context(), "files.read", protocol.ReadFileRequest{WorkspaceID: id, Mode: protocol.ReadText, Path: path, Version: version})
		if err != nil || file.Text == nil || *file.Text != "needle" || file.Path != "docs/file.txt" || file.Version != version {
			t.Errorf("open %q under its supplied version: %+v %v", path, file, err)
		}
	}
	for _, recursive := range []bool{false, true} {
		page, err := r.api.query[*protocol.Files](t.Context(), "files.list", protocol.ListFilesRequest{WorkspaceID: id, Directory: "reading", Recursive: recursive})
		if err != nil || len(page.Data) != 1 {
			t.Fatalf("list: %+v %v", page, err)
		}
		check(page.Data[0].Path, page.Data[0].Version)
	}
	for _, field := range []protocol.SearchField{protocol.SearchContent, protocol.SearchName} {
		word := "needle"
		if field == protocol.SearchName {
			word = "file"
		}
		found, err := r.api.query[*protocol.Search](t.Context(), "files.search", protocol.SearchFilesRequest{WorkspaceID: id, Directory: "reading", Query: word, In: field})
		if err != nil || len(found.Data) != 1 {
			t.Fatalf("search: %+v %v", found, err)
		}
		check(found.Data[0].Path, found.Data[0].Version)
	}
}

func TestMissingFileIsNotAMissingWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	id := testWorkspaceID(t, r.api, root)
	read := func() error {
		_, err := r.api.query[*protocol.FileRead](t.Context(), "files.read", protocol.ReadFileRequest{WorkspaceID: id, Path: "notes.txt", Mode: protocol.ReadText})
		return err
	}
	list := func() error {
		_, err := r.api.query[*protocol.Files](t.Context(), "files.list", protocol.ListFilesRequest{WorkspaceID: id, Directory: "docs"})
		return err
	}
	search := func() error {
		_, err := r.api.query[*protocol.Search](t.Context(), "files.search", protocol.SearchFilesRequest{WorkspaceID: id, Directory: "docs", In: protocol.SearchContent, Query: "x"})
		return err
	}
	for name, request := range map[string]func() error{"read": read, "list": list, "search": search} {
		if err := request(); !errors.Is(err, protocol.ErrNotFound) {
			t.Errorf("%s of a missing path: %v", name, err)
		}
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := read(); !errors.Is(err, protocol.ErrWorkspaceUnavailable) {
		t.Errorf("read in a missing workspace: %v", err)
	}
}

func TestWorkspaceFileSearchResumesAtTheFirstUnservedLine(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "match.x")
	if err := os.WriteFile(file, []byte("猫.x\r\nnot-x\nαβ.x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	ctx := t.Context()
	req := protocol.SearchFilesRequest{WorkspaceID: testWorkspaceID(t, r.api, root), In: protocol.SearchContent, Query: ".X", PageQuery: protocol.PageQuery{Limit: new(1)}}
	first, err := r.api.query[*protocol.Search](ctx, "files.search", req)
	if err != nil || len(first.Data) != 1 || first.NextCursor == "" || first.Data[0].Span == nil || *first.Data[0].Span != (protocol.Span{StartLine: 1, EndLine: 1, StartColumn: 2, EndColumn: 4}) || first.Data[0].Excerpt != "猫.x" || first.Data[0].Version == "" {
		t.Fatalf("first hit: %+v %v", first, err)
	}
	req.Cursor = first.NextCursor
	next, err := r.api.query[*protocol.Search](ctx, "files.search", req)
	if err != nil || len(next.Data) != 1 || next.NextCursor != "" || next.Data[0].Span == nil || next.Data[0].Span.StartLine != 3 || next.Data[0].Span.StartColumn != 3 || next.Data[0].Version != first.Data[0].Version {
		t.Fatalf("second hit: %+v %v", next, err)
	}
	req.Cursor = ""
	req.CaseSensitive = true
	if page, err := r.api.query[*protocol.Search](ctx, "files.search", req); err != nil || len(page.Data) != 0 || page.Partial {
		t.Fatalf("case-sensitive search: %+v %v", page, err)
	}
	req.In = protocol.SearchName
	req.CaseSensitive = false
	if page, err := r.api.query[*protocol.Search](ctx, "files.search", req); err != nil || len(page.Data) != 1 || page.Data[0].Span != nil || page.Data[0].Path != "match.x" || page.SourceBytes != "0" {
		t.Fatalf("name search: %+v %v", page, err)
	}
	if err := os.WriteFile(file, []byte("different.x"), 0o600); err != nil {
		t.Fatal(err)
	}
	req.In = protocol.SearchContent
	req.Cursor = first.NextCursor
	if _, err := r.api.query[*protocol.Search](ctx, "files.search", req); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("stale continuation: %v", err)
	}
}

func TestWorkspaceSearchCanContinueAtTheQueryLimit(t *testing.T) {
	root := t.TempDir()
	query := strings.Repeat("q", workspace.MaxGrepQueryBytes)
	if err := os.WriteFile(filepath.Join(root, "hits.txt"), []byte(query+"\n"+query+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	req := protocol.SearchFilesRequest{WorkspaceID: testWorkspaceID(t, r.api, root), In: protocol.SearchContent, Query: query, CaseSensitive: true, PageQuery: protocol.PageQuery{Limit: new(1)}}
	search := func() (*protocol.Search, error) {
		return r.api.query[*protocol.Search](t.Context(), "files.search", req)
	}
	first, err := search()
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Data) != 1 || first.Data[0].Span == nil || first.Data[0].Span.StartLine != 1 || first.NextCursor == "" {
		t.Fatal("missing first match or continuation")
	}
	req.Cursor = first.NextCursor
	req.Query = query[:len(query)-1]
	if _, err = search(); !errors.Is(err, protocol.ErrCursorInvalid) {
		t.Fatalf("cursor accepted for another query: %v", err)
	}
	req.Query = query
	last, err := search()
	if err != nil {
		t.Fatal(err)
	}
	if len(last.Data) != 1 || last.Data[0].Span == nil || last.Data[0].Span.StartLine != 2 || last.NextCursor != "" {
		t.Fatal("did not finish at the second match")
	}
}

func TestWorkspaceSearchReportsOriginalColumnsAcrossCaseVariants(t *testing.T) {
	root := t.TempDir()
	const text = "🙂KkKſΣ!\n"
	if err := os.WriteFile(filepath.Join(root, "source.txt"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	found, err := r.api.query[*protocol.Search](t.Context(), "files.search", protocol.SearchFilesRequest{
		WorkspaceID: testWorkspaceID(t, r.api, root), In: protocol.SearchContent, Query: "kksς",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := protocol.Span{StartLine: 1, EndLine: 1, StartColumn: 3, EndColumn: 7}
	if len(found.Data) != 1 || found.Data[0].Span == nil || *found.Data[0].Span != want || found.Data[0].Excerpt != strings.TrimSuffix(text, "\n") {
		t.Fatalf("case-folded search changed the source span: %+v", found.Data)
	}
}

func TestWorkspaceDirectoryCursorRejectsInPlaceChanges(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	ctx := t.Context()
	req := protocol.ListFilesRequest{WorkspaceID: testWorkspaceID(t, r.api, root), PageQuery: protocol.PageQuery{Limit: new(1)}}
	first, err := r.api.query[*protocol.Files](ctx, "files.list", req)
	if err != nil || first.NextCursor == "" {
		t.Fatalf("first directory page: %+v %v", first, err)
	}
	if err := os.WriteFile(filepath.Join(root, "b"), []byte("new body"), 0o600); err != nil {
		t.Fatal(err)
	}
	req.Cursor = first.NextCursor
	if _, err := r.api.query[*protocol.Files](ctx, "files.list", req); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("mixed directory versions: %v", err)
	}
}

func TestWorkspaceFilePathsNameWhatCanBeRead(t *testing.T) {
	repository, git := taskWorktreeTestRepository(t)
	folder, outside := t.TempDir(), t.TempDir()
	for path, content := range map[string]string{
		filepath.Join(repository, ".gitignore"):          "ignored.txt\n",
		filepath.Join(repository, "ignored.txt"):         "ignored\n",
		filepath.Join(repository, "docs", "guide.md"):    "guide\n",
		filepath.Join(repository, "deleted.txt"):         "deleted\n",
		filepath.Join(repository, "nested", "inside.go"): "package inside\n",
		filepath.Join(folder, "notes.txt"):               "notes\n",
		filepath.Join(folder, "closed", "secret.txt"):    "secret\n",
		filepath.Join(folder, "project", ".gitignore"):   "ignored.txt\n",
		filepath.Join(folder, "project", "ignored.txt"):  "ignored\n",
		filepath.Join(folder, "project", "main.go"):      "package main\n",
		filepath.Join(outside, "outside.txt"):            "outside\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--", ".gitignore", "deleted.txt")
	git("-C", filepath.Join(repository, "nested"), "init", "--quiet", "--template=")
	git("-C", filepath.Join(folder, "project"), "init", "--quiet", "--template=")
	for name, target := range map[string]string{
		"guide-link.md": "docs/guide.md", "docs-link": "docs", "broken-link": "missing.txt",
		"outside-link.txt": filepath.Join(outside, "outside.txt"),
	} {
		if err := os.Symlink(target, filepath.Join(repository, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(repository, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	closed := filepath.Join(folder, "closed")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	r := poMCPOpen(t, testRuntimeConfig(t))
	for _, test := range []struct {
		root, directory string
		want            []string
	}{
		{repository, "", []string{".gitignore", "docs/guide.md", "guide-link.md", "nested/inside.go"}},
		{repository, "docs", []string{"docs/guide.md"}},
		{folder, "", []string{"notes.txt", "project/.gitignore", "project/main.go"}},
	} {
		named, err := r.api.query[*protocol.FilePaths](t.Context(), "files.paths", protocol.ListFilePathsRequest{
			WorkspaceID: testWorkspaceID(t, r.api, test.root), Directory: test.directory,
		})
		if err != nil {
			t.Fatal(err)
		}
		if named.Truncated || !slices.Equal(named.Paths, test.want) {
			t.Errorf("paths below %q of %s = %+v; want %q", test.directory, filepath.Base(test.root), named, test.want)
		}
	}
}
