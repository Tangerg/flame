package bootstrap

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceFileWindowsAndRawSnapshot(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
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

func TestMissingFileIsNotAMissingWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(root, 0700); err != nil {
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
	if err := os.WriteFile(file, []byte("猫.x\r\nnot-x\nαβ.x\n"), 0600); err != nil {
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
	if err := os.WriteFile(file, []byte("different.x"), 0600); err != nil {
		t.Fatal(err)
	}
	req.In = protocol.SearchContent
	req.Cursor = first.NextCursor
	if _, err := r.api.query[*protocol.Search](ctx, "files.search", req); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("stale continuation: %v", err)
	}
}

func TestWorkspaceDirectoryCursorRejectsInPlaceChanges(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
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
	if err := os.WriteFile(filepath.Join(root, "b"), []byte("new body"), 0600); err != nil {
		t.Fatal(err)
	}
	req.Cursor = first.NextCursor
	if _, err := r.api.query[*protocol.Files](ctx, "files.list", req); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("mixed directory versions: %v", err)
	}
}
