package delivery

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListWorkspaceFiles(ctx context.Context, in protocol.ListFilesRequest) (*protocol.FileListPage, error) {
	limit, err := pagination.ParseLimit(in.Limit)
	if err != nil {
		return nil, wireWorkspaceError(wirePageError(err))
	}
	page, err := s.workspaceFiles.List(ctx, workspaceapp.FileListInput{
		CWD: in.Workspace.Path,
		FileCatalogSelection: workspaceapp.FileCatalogSelection{
			Path: in.Path, Glob: in.Glob, IncludeIgnored: in.IncludeIgnored,
		},
		NameQuery: in.NameQuery,
		Recursive: in.Recursive,
		Cursor:    in.Cursor,
		Limit:     limit,
	})
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	data := make([]protocol.FileEntry, 0, len(page.Entries))
	for _, entry := range page.Entries {
		kind, ok := presentFileEntryType(entry.Kind)
		if !ok {
			return nil, fmt.Errorf("workspace.files.list: unsupported entry kind %q", entry.Kind)
		}
		var sizeBytes *int64
		if entry.Kind == workspaceapp.FileEntryFile {
			sizeBytes = &entry.SizeBytes
		}
		data = append(data, protocol.FileEntry{
			Path: entry.Path, Name: path.Base(entry.Path), Type: kind, SizeBytes: sizeBytes,
			ModifiedAt: entry.ModifiedAt,
		})
	}
	return &protocol.FileListPage{
		Data:             data,
		PageContinuation: protocol.PageContinuation{NextCursor: page.NextCursor},
		Coverage: protocol.FileListCoverage{
			ScannedEntries:  page.ScannedEntries,
			ExcludedEntries: page.ExcludedEntries,
			BudgetExhausted: page.BudgetExhausted,
		},
	}, nil
}

func presentFileEntryType(kind workspaceapp.FileEntryKind) (protocol.FileEntryType, bool) {
	switch kind {
	case workspaceapp.FileEntryFile:
		return protocol.FileEntryFile, true
	case workspaceapp.FileEntryDir:
		return protocol.FileEntryDir, true
	case workspaceapp.FileEntrySymlink:
		return protocol.FileEntrySymlink, true
	default:
		return "", false
	}
}

func (s *Handler) ReadWorkspaceFile(ctx context.Context, in protocol.ReadFileRequest) (*protocol.FileContent, error) {
	lineRange, err := fileLineRangeFromWire(in.StartLine, in.EndLine)
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	byteLimit := workspaceapp.DefaultFileReadByteLimit()
	if in.MaxBytes != nil {
		explicit, limitErr := workspaceapp.NewFileReadByteLimit(*in.MaxBytes)
		if limitErr != nil {
			return nil, wireWorkspaceError(limitErr)
		}
		byteLimit = explicit
	}
	read, err := s.workspaceFiles.Read(ctx, in.Workspace.Path, workspaceapp.FileReadInput{
		Path: in.Path, Range: lineRange, ByteLimit: byteLimit, FromEnd: in.FromEnd,
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, protocol.NewFailure(protocol.ErrWorkspaceFileNotFound, "the requested workspace file is missing", err)
	}
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	out := &protocol.FileContent{
		Content: read.Content, TotalLines: read.TotalLines, Truncated: read.Truncated,
		Version: protocol.FileVersion{Path: read.CanonicalPath, SHA256: read.SHA256},
	}
	if read.EndLine > read.StartLine {
		out.StartLine = read.StartLine + 1
		out.EndLine = read.EndLine
	}
	return out, nil
}

func (s *Handler) GrepWorkspace(ctx context.Context, in protocol.GrepRequest) (*protocol.GrepResult, error) {
	limit := workspaceapp.DefaultGrepResultLimit()
	if in.Limit != nil {
		explicit, err := workspaceapp.NewGrepResultLimit(*in.Limit)
		if err != nil {
			return nil, wireWorkspaceError(err)
		}
		limit = explicit
	}
	result, err := s.workspaceFiles.Grep(ctx, in.Workspace.Path, workspaceapp.GrepInput{Path: in.Path, Query: in.Query, Limit: limit, ScanAll: in.ScanAll})
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	matches := make([]protocol.GrepMatch, 0, len(result.Matches))
	for _, match := range result.Matches {
		matches = append(matches, protocol.GrepMatch{Path: match.Path, LineNumber: match.LineNumber, Text: match.Text})
	}
	return &protocol.GrepResult{Matches: matches, Total: result.Total, Complete: result.Coverage.Complete(), Coverage: protocol.GrepCoverage{
		ScannedFiles: result.Coverage.ScannedFiles, SkippedFiles: result.Coverage.SkippedFiles,
		RemainingPaths: result.Coverage.RemainingPaths, SourceBytes: result.Coverage.SourceBytes,
	}}, nil
}

func fileLineRangeFromWire(start, end *int) (workspaceapp.FileLineRange, error) {
	switch {
	case start == nil && end == nil:
		return workspaceapp.WholeFileRange(), nil
	case start != nil && end == nil:
		return workspaceapp.NewFileTailRange(*start)
	case start != nil && end != nil:
		return workspaceapp.NewFileLineRange(*start, *end)
	default:
		return workspaceapp.FileLineRange{}, workspaceapp.ErrInvalidFileRange
	}
}
