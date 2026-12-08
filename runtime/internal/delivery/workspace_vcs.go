package delivery

import (
	"context"
	"fmt"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var diffFormats = wireVocabulary[diff.Format, protocol.DiffFormat]{
	{diff.Rows, protocol.DiffFormatRows},
	{diff.Raw, protocol.DiffFormatRaw},
	{diff.Visual, protocol.DiffFormatVisual},
}

var diffModes = wireVocabulary[diff.Mode, protocol.DiffMode]{
	{diff.Worktree, protocol.DiffModeWorktree},
	{diff.Base, protocol.DiffModeBase},
}

var diffBaselines = wireVocabulary[diff.BaselineType, protocol.DiffBaselineType]{
	{diff.BaselineHead, protocol.DiffBaselineHead},
	{diff.BaselineMergeBase, protocol.DiffBaselineMergeBase},
	{diff.BaselineEmptyTree, protocol.DiffBaselineEmptyTree},
}

func (s *Handler) GetWorkspaceCheckout(ctx context.Context, in protocol.WorkspaceQuery) (*protocol.WorkspaceCheckoutResult, error) {
	checkout, err := s.workspaceVCS.Checkout(ctx, in.Workspace.Path)
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	result := &protocol.WorkspaceCheckoutResult{}
	if checkout != nil {
		result.Checkout = &protocol.WorkspaceCheckout{
			Root: checkout.Root, Head: checkout.Head, Branch: checkout.Branch, Linked: checkout.Linked,
			UpstreamBranch: checkout.UpstreamBranch, UpstreamURL: checkout.UpstreamURL,
		}
	}
	return result, nil
}

func (s *Handler) ListWorkspaceFileChanges(ctx context.Context, in protocol.WorkspaceQuery) (*protocol.List[protocol.WorkspaceFileChange], error) {
	changes, err := s.workspaceVCS.Changes(ctx, in.Workspace.Path)
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	out := make([]protocol.WorkspaceFileChange, 0, len(changes))
	for _, change := range changes {
		entry, err := presentFileChange(change)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return protocol.NewList(out), nil
}

func (s *Handler) GetWorkspaceDiff(ctx context.Context, in protocol.GetDiffRequest) (*protocol.Diff, error) {
	input, err := workspaceDiffInput(in)
	if err != nil {
		return nil, err
	}
	result, err := s.workspaceVCS.Diff(ctx, input)
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	return presentDiff(result)
}

func workspaceDiffInput(in protocol.GetDiffRequest) (workspaceapp.DiffInput, error) {
	format, known := diffFormats.domain(in.Format)
	if !known && in.Format != "" {
		return workspaceapp.DiffInput{}, protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("unknown diff format %q", in.Format))
	}
	mode, known := diffModes.domain(in.Mode)
	if !known && in.Mode != "" {
		return workspaceapp.DiffInput{}, protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("unknown mode %q", in.Mode))
	}
	return workspaceapp.DiffInput{
		CWD: in.Workspace.Path, Path: in.Path, Mode: mode, Format: format, RowLimit: in.Limit,
	}, nil
}

func presentDiff(result diff.Result) (*protocol.Diff, error) {
	baseline := protocol.DiffBaseline{Type: diffBaselines.mustWire(result.Baseline.Type), Commit: result.Baseline.Commit}
	if result.Format == diff.Raw {
		return &protocol.Diff{Type: protocol.DiffFormatRaw, Baseline: baseline, Patch: &result.Patch}, nil
	}
	budget := protocol.DiffBudget{Files: result.Budget.Files, Rows: result.Budget.Rows, Bytes: result.Budget.Bytes}
	if result.Format == diff.Visual {
		manifest, err := presentDiffManifest(result.Files)
		if err != nil {
			return nil, err
		}
		return &protocol.Diff{Type: protocol.DiffFormatVisual, Baseline: baseline, Visual: &protocol.VisualDiff{
			Patch: result.Patch, Manifest: manifest, Truncated: result.Truncated, Budget: budget,
		}}, nil
	}
	files, err := presentDiffFiles(result.Files)
	if err != nil {
		return nil, err
	}
	return &protocol.Diff{Type: protocol.DiffFormatRows, Baseline: baseline, Rows: &protocol.DiffRows{
		Files: files, Truncated: result.Truncated, Budget: budget,
	}}, nil
}

func presentDiffManifest(files []diff.File) ([]protocol.WorkspaceFileChange, error) {
	manifest := make([]protocol.WorkspaceFileChange, 0, len(files))
	for _, file := range files {
		entry, err := presentFileChange(file.Change)
		if err != nil {
			return nil, err
		}
		manifest = append(manifest, entry)
	}
	return manifest, nil
}

func presentDiffFiles(files []diff.File) ([]protocol.FileDiff, error) {
	out := make([]protocol.FileDiff, 0, len(files))
	for _, file := range files {
		change, err := presentFileChange(file.Change)
		if err != nil {
			return nil, err
		}
		rows, err := presentDiffRows(file.Rows)
		if err != nil {
			return nil, err
		}
		out = append(out, protocol.FileDiff{WorkspaceFileChange: change, Rows: rows})
	}
	return out, nil
}

func presentDiffRows(rows []diff.Row) ([]protocol.DiffRow, error) {
	out := make([]protocol.DiffRow, 0, len(rows))
	for _, row := range rows {
		kind, ok := presentDiffRowType(row.Type)
		if !ok {
			return nil, fmt.Errorf("workspace.diff.get: unsupported row type %q", row.Type)
		}
		entry := protocol.DiffRow{
			Type: kind, Text: row.Text, LeftLine: row.LeftLine, RightLine: row.RightLine, NoNewline: row.NoNewline,
		}
		if kind != protocol.DiffRowHunk {
			entry.Code = new(row.Code)
		}
		out = append(out, entry)
	}
	return out, nil
}

func presentFileChange(change diff.Change) (protocol.WorkspaceFileChange, error) {
	entry := protocol.WorkspaceFileChange{
		Path: change.Path, PreviousPath: change.PreviousPath, Binary: change.Binary, NonUTF8Patch: change.NonUTF8Patch,
	}
	switch change.Status {
	case diff.StatusAdded:
		entry.Status = protocol.FileStatusAdded
	case diff.StatusModified:
		entry.Status = protocol.FileStatusModified
	case diff.StatusDeleted:
		entry.Status = protocol.FileStatusDeleted
	case diff.StatusRenamed:
		entry.Status = protocol.FileStatusRenamed
	case diff.StatusUntracked:
		entry.Status = protocol.FileStatusUntracked
	default:
		return protocol.WorkspaceFileChange{}, fmt.Errorf("workspace: unsupported file status %q", change.Status)
	}
	if !change.Binary {
		entry.Added, entry.Removed = new(change.Added), new(change.Removed)
	}
	return entry, nil
}

func presentDiffRowType(kind diff.RowType) (protocol.DiffRowType, bool) {
	switch kind {
	case diff.RowHunk:
		return protocol.DiffRowHunk, true
	case diff.RowContext:
		return protocol.DiffRowContext, true
	case diff.RowAdded:
		return protocol.DiffRowAdded, true
	case diff.RowDeleted:
		return protocol.DiffRowDeleted, true
	default:
		return "", false
	}
}
