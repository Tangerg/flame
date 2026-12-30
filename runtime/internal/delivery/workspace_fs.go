package delivery

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/samber/lo"
)

var fileKinds = wireVocabulary[workspace.FileEntryKind, protocol.FileKind]{
	{workspace.FileEntryFile, protocol.FileEntryFile},
	{workspace.FileEntryDir, protocol.FileEntryDirectory},
	{workspace.FileEntrySymlink, protocol.FileEntrySymlink},
}

func (h *handler) fileRoot(ctx context.Context, id, name string) (session.Workspace, error) {
	if id == "" {
		return session.Workspace{}, protocol.ErrInvalidParams
	}
	if name != "" && (!fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00")) {
		return session.Workspace{}, protocol.ErrPathForbidden
	}
	source, err := h.WorkspaceDiscovery.Require(ctx, id)
	if err != nil {
		return session.Workspace{}, wireWorkspaceError(err)
	}
	return source, nil
}

func (h *handler) verifyFileRead(ctx context.Context, id string, err error) error {
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case errors.Is(err, filesystem.ErrChanged):
		return protocol.ErrWorkspaceChanged
	case errors.Is(err, fs.ErrPermission):
		return protocol.NewFailure(protocol.ErrForbidden, "permission denied", err)
	case err != nil && !missing:
		return wireWorkspaceError(err)
	}
	// A file is only missing from a folder that is still there.
	if _, err := h.WorkspaceDiscovery.Require(ctx, id); err != nil {
		return wireWorkspaceError(err)
	}
	if missing {
		return protocol.ErrNotFound
	}
	return nil
}

func (h *handler) ListFiles(ctx context.Context, in protocol.ListFilesRequest) (*protocol.Files, error) {
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	root, err := h.fileRoot(ctx, in.WorkspaceID, in.Directory)
	if err != nil {
		return nil, err
	}
	page, err := h.WorkspaceFiles.List(ctx, root, workspace.FileListInput{
		FileCatalogSelection: workspace.FileCatalogSelection{Path: in.Directory, Glob: in.Glob, IncludeIgnored: in.IncludeIgnored},
		NameQuery:            in.NameQuery, Recursive: in.Recursive, Cursor: position, Limit: limit, Revision: in.Revision,
	})
	if err := h.verifyFileRead(ctx, in.WorkspaceID, err); err != nil {
		return nil, err
	}
	entries := make([]protocol.FileEntry, len(page.Entries))
	for i, entry := range page.Entries {
		value := protocol.FileEntry{Path: entry.Path, Version: entry.Version, Kind: fileKinds.mustWire(entry.Kind), Ignored: entry.Ignored, ModifiedAt: entry.ModifiedAt.UTC()}
		if entry.Kind == workspace.FileEntryFile {
			value.Bytes = strconv.FormatInt(entry.SizeBytes, 10)
		}
		entries[i] = value
	}
	return &protocol.Files{Page: *protocol.NewPageWithCursor(entries, h.pageCursor(ctx, page.NextCursor)), Revision: page.Revision, Directory: in.Directory, Scanned: page.ScannedEntries, Excluded: page.ExcludedEntries, BudgetExhausted: page.BudgetExhausted}, nil
}

func (h *handler) ListFilePaths(ctx context.Context, in protocol.ListFilePathsRequest) (*protocol.FilePaths, error) {
	root, err := h.fileRoot(ctx, in.WorkspaceID, in.Directory)
	if err != nil {
		return nil, err
	}
	names, err := h.WorkspaceFiles.Names(ctx, root, in.Directory)
	if err := h.verifyFileRead(ctx, in.WorkspaceID, err); err != nil {
		return nil, err
	}
	// JSON cannot carry a name in another encoding, and no request could ask for it.
	paths := slices.DeleteFunc(names.Paths, func(name string) bool { return !utf8.ValidString(name) })
	return &protocol.FilePaths{Paths: paths, Truncated: names.Truncated}, nil
}

func (h *handler) ReadFile(ctx context.Context, in protocol.ReadFileRequest) (*protocol.FileRead, error) {
	mode := workspace.ReadText
	switch in.Mode {
	case protocol.ReadText:
		if in.FirstLine != nil && (*in.FirstLine <= 0 || in.FromEnd) || in.LineCount != nil && *in.LineCount <= 0 || in.ByteLimit != nil && *in.ByteLimit <= 0 {
			return nil, protocol.ErrInvalidParams
		}
	case protocol.ReadRaw:
		mode = workspace.ReadRaw
		if in.FirstLine != nil || in.LineCount != nil || in.ByteLimit != nil || in.FromEnd {
			return nil, protocol.ErrInvalidParams
		}
	default:
		return nil, protocol.ErrInvalidParams
	}
	root, err := h.fileRoot(ctx, in.WorkspaceID, in.Path)
	if err != nil {
		return nil, err
	}
	read, err := h.WorkspaceFiles.Read(ctx, root, workspace.FileReadPlan{
		Path: in.Path, Version: in.Version, Mode: mode,
		FirstLine: lo.FromPtr(in.FirstLine), LineCount: lo.FromPtr(in.LineCount), MaxBytes: lo.FromPtr(in.ByteLimit), FromEnd: in.FromEnd,
	})
	if err := h.verifyFileRead(ctx, in.WorkspaceID, err); err != nil {
		return nil, err
	}
	out := protocol.FileRead{Path: read.Path, Version: read.Version, Bytes: strconv.FormatInt(read.Size, 10), Range: protocol.Range{Start: strconv.FormatInt(read.Start, 10), End: strconv.FormatInt(read.End, 10)}}
	if in.Mode == protocol.ReadRaw {
		file, err := h.publishContent(ctx, protocol.SessionKey{}, protocol.ContentFile, path.Base(read.Path), http.DetectContentType(read.Raw), read.Raw)
		if err != nil {
			return nil, err
		}
		out.SHA256, out.MediaType, out.File = file.SHA256, file.MediaType, &file
	} else {
		out.SHA256, out.MediaType, out.Text = read.SHA256, "text/plain; charset=utf-8", &read.Content
		out.FirstLine, out.LastLine, out.Truncated = read.FirstLine, read.LastLine, read.Truncated
	}
	return &out, nil
}

func (h *handler) SearchFiles(ctx context.Context, in protocol.SearchFilesRequest) (*protocol.Search, error) {
	if in.In != protocol.SearchName && in.In != protocol.SearchContent {
		return nil, protocol.ErrInvalidParams
	}
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	root, err := h.fileRoot(ctx, in.WorkspaceID, in.Directory)
	if err != nil {
		return nil, err
	}
	result, err := h.WorkspaceFiles.Search(ctx, root, workspace.SearchInput{
		Path: in.Directory, Query: in.Query, Names: in.In == protocol.SearchName, CaseSensitive: in.CaseSensitive, IncludeIgnored: in.IncludeIgnored, Limit: limit, ScanAll: in.ScanAll, Cursor: position, Revision: in.Revision,
	})
	if err := h.verifyFileRead(ctx, in.WorkspaceID, err); err != nil {
		return nil, err
	}
	entries := make([]protocol.Match, len(result.Matches))
	for i, match := range result.Matches {
		entries[i] = protocol.Match{Path: match.Path, Version: match.Version, Excerpt: match.Text}
		if match.LineNumber > 0 {
			entries[i].Span = &protocol.Span{StartLine: match.LineNumber, EndLine: match.LineNumber, StartColumn: match.StartColumn, EndColumn: match.EndColumn}
		}
	}
	coverage := result.Coverage
	out := protocol.Search{Page: *protocol.NewPageWithCursor(entries, h.pageCursor(ctx, result.NextCursor)), Revision: result.Revision, ScannedPaths: coverage.ScannedFiles + coverage.SkippedFiles, SkippedFiles: coverage.SkippedFiles, SourceBytes: strconv.FormatInt(coverage.SourceBytes, 10), RemainingPaths: coverage.RemainingPaths, Partial: !coverage.Complete()}
	if coverage.RemainingPaths != 0 {
		out.Reason = protocol.PartialBudget
	} else if coverage.SkippedFiles != 0 {
		out.Reason = protocol.PartialSkipped
	}
	return &out, nil
}
