package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var comparisonModes = wireVocabulary[diff.Mode, protocol.ComparisonMode]{
	{diff.Worktree, protocol.CompareAll}, {diff.Staged, protocol.CompareStaged}, {diff.Unstaged, protocol.CompareUnstaged}, {diff.Base, protocol.CompareBase},
}
var changeKinds = wireVocabulary[diff.Status, protocol.ChangeKind]{
	{diff.StatusAdded, protocol.ChangeAdded}, {diff.StatusModified, protocol.ChangeModified}, {diff.StatusDeleted, protocol.ChangeDeleted}, {diff.StatusRenamed, protocol.ChangeRenamed}, {diff.StatusUntracked, protocol.ChangeUntracked}, {diff.StatusConflict, protocol.ChangeConflict},
}
var rowKinds = wireVocabulary[diff.RowType, protocol.DiffRowKind]{
	{diff.RowHunk, protocol.DiffRowHunk}, {diff.RowContext, protocol.DiffRowContext}, {diff.RowAdded, protocol.DiffRowAdded}, {diff.RowDeleted, protocol.DiffRowDeleted},
}

func (h *handler) comparison(ctx context.Context, directory string, mode protocol.ComparisonMode) (protocol.Comparison, *workspace.Comparison, error) {
	kind, ok := comparisonModes.domain(mode)
	if !ok || directory == "" {
		return protocol.Comparison{}, nil, protocol.ErrInvalidParams
	}
	value, err := h.WorkspaceVCS.Compare(ctx, directory, kind)
	if err != nil || value == nil {
		return protocol.Comparison{}, nil, wireComparisonError(err)
	}
	out, err := presentComparison(directory, mode, value.Checkout, value.Revision)
	return out, value, err
}

func (h *handler) checkoutRevision(ctx context.Context, directory string) (*protocol.Comparison, error) {
	if directory == "" {
		return nil, protocol.ErrInvalidParams
	}
	state, err := h.WorkspaceVCS.Revision(ctx, directory)
	if err != nil || state == nil {
		return nil, wireComparisonError(err)
	}
	out, err := presentComparison(directory, protocol.CompareAll, state.Checkout, state.Revision)
	return &out, err
}

func presentComparison(directory string, mode protocol.ComparisonMode, value workspace.Checkout, revision diff.Revision) (protocol.Comparison, error) {
	out := protocol.Comparison{
		WorkspaceID: directory, RepositoryID: value.RepositoryID, Mode: mode, Branch: value.Branch, Head: value.Head,
		IndexDigest: revision.IndexDigest, TreeDigest: revision.TreeDigest, After: protocol.AfterWorktree, Before: protocol.BeforeHead,
	}
	if value.Head == "" {
		out.Before = protocol.BeforeEmpty
	}
	switch mode {
	case protocol.CompareBase:
		out.Before = protocol.BeforeMergeBase
		out.BaseCommit = revision.Baseline.Commit
	case protocol.CompareUnstaged:
		out.Before = protocol.BeforeIndex
	case protocol.CompareStaged:
		out.After = protocol.AfterIndex
	}
	encoded, err := json.Marshal(out, json.Deterministic(true))
	if err != nil {
		return out, err
	}
	out.Revision = protocol.ContentDigest(encoded)
	return out, nil
}

func wireComparisonError(err error) error {
	return wireWorkspaceError(wireWorkspaceTargetError(err, protocol.ErrWorkspaceChanged))
}

func (h *handler) GetWorkspaceCheckout(ctx context.Context, in protocol.WorkspaceRequest) (*protocol.Checkout, error) {
	checkout, err := h.checkout(ctx, in)
	if errors.Is(err, protocol.ErrWorkspaceChanged) || errors.Is(err, protocol.ErrVcsUnavailable) {
		return nil, protocol.NewFailure(protocol.ErrWorkspaceUnavailable, "the current checkout is unavailable", err)
	}
	return checkout, err
}

func (h *handler) checkout(ctx context.Context, in protocol.WorkspaceRequest) (*protocol.Checkout, error) {
	if in.WorkspaceID == "" {
		return nil, protocol.ErrInvalidParams
	}
	state, err := h.WorkspaceVCS.Status(ctx, in.WorkspaceID)
	if err != nil || state == nil {
		return nil, wireComparisonError(err)
	}
	comparison, err := presentComparison(in.WorkspaceID, protocol.CompareAll, state.Checkout, state.Revision)
	if err != nil {
		return nil, err
	}
	return &protocol.Checkout{
		WorkspaceID: in.WorkspaceID, RepositoryID: state.RepositoryID, Revision: comparison.Revision,
		Branch: state.Branch, Head: state.Head, Detached: state.Branch == "" && state.Head != "",
		Linked: state.Linked, Dirty: state.Dirty,
		UpstreamBranch: state.UpstreamBranch, UpstreamURL: state.UpstreamURL, ObservedAt: time.Now().UTC(),
	}, nil
}

func (h *handler) checkCheckoutRevision(ctx context.Context, workspaceID, revision string) error {
	comparison, err := h.checkoutRevision(ctx, workspaceID)
	if err != nil {
		return err
	}
	if comparison == nil || comparison.Revision != revision {
		return protocol.ErrWorkspaceChanged
	}
	return nil
}

func presentChange(comparison protocol.Comparison, value diff.Change) protocol.FileChange {
	change := protocol.FileChange{ID: protocol.ContentDigest([]byte(comparison.Revision + "\x00" + value.PreviousPath + "\x00" + value.Path)), Path: value.Path, OldPath: value.PreviousPath, Kind: changeKinds.mustWire(value.Status), Staged: value.Staged, Unstaged: value.Unstaged, Binary: value.Binary, NonUTF8: value.NonUTF8Patch, BeforeDigest: value.BeforeDigest, AfterDigest: value.AfterDigest}
	if !value.Binary && !value.Repository && value.Status != diff.StatusConflict {
		change.AddedLines, change.DeletedLines = new(value.Added), new(value.Removed)
	}
	return change
}

func (h *handler) currentComparison(ctx context.Context, workspaceID string, mode protocol.ComparisonMode, revision string) (protocol.Comparison, []diff.File, error) {
	comparison, state, err := h.comparison(ctx, workspaceID, mode)
	if err != nil {
		return protocol.Comparison{}, nil, err
	}
	if state == nil {
		return protocol.Comparison{}, nil, protocol.ErrVcsUnavailable
	}
	if revision != "" && comparison.Revision != revision {
		return protocol.Comparison{}, nil, protocol.ErrWorkspaceChanged
	}
	return comparison, state.Files, nil
}

func (h *handler) ListChanges(ctx context.Context, in protocol.ListChangesRequest) (*protocol.Changes, error) {
	size, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	comparison, files, err := h.currentComparison(ctx, in.WorkspaceID, in.Mode, in.Revision)
	if err != nil {
		return nil, err
	}
	page, err := revisionPage(ctx, h, WorkspaceChangesList, position, comparison.Revision, []string{in.WorkspaceID, string(in.Mode)}, len(files), size, func(i int) protocol.FileChange { return presentChange(comparison, files[i].Change) })
	if errors.Is(err, protocol.ErrCursorExpired) {
		return nil, protocol.ErrWorkspaceChanged
	}
	if err != nil {
		return nil, err
	}
	return &protocol.Changes{Page: *page, Comparison: comparison}, nil
}

func revisionPage[T any](ctx context.Context, s *handler, method Name, cursor, revision string, filters []string, count, size int, at func(int) T) (*protocol.Page[T], error) {
	keys, err := pagination.Decode(cursor, method.String(), filters)
	if err != nil {
		return nil, protocol.ErrCursorInvalid
	}
	start := 0
	if len(keys) != 0 {
		if len(keys) != 2 {
			return nil, protocol.ErrCursorInvalid
		}
		if keys[0] != revision {
			return nil, protocol.ErrCursorExpired
		}
		start, err = strconv.Atoi(keys[1])
		if err != nil || start <= 0 || start >= count {
			return nil, protocol.ErrCursorInvalid
		}
	}
	end := min(count, start+size)
	rows := make([]T, end-start)
	for i := range rows {
		rows[i] = at(start + i)
	}
	var next string
	if end < count {
		next, err = pagination.Encode(method.String(), filters, []string{revision, strconv.Itoa(end)})
		if err != nil {
			return nil, wirePageError(err)
		}
	}
	return protocol.NewPageWithCursor(rows, s.pageCursor(ctx, next)), nil
}

func (h *handler) GetDiff(ctx context.Context, in protocol.GetDiffRequest) (*protocol.Diff, error) {
	if in.Format != protocol.DiffFormatRows && in.Format != protocol.DiffFormatUnified && in.Format != protocol.DiffFormatSummary {
		return nil, protocol.ErrInvalidParams
	}
	comparison, files, err := h.currentComparison(ctx, in.WorkspaceID, in.Mode, in.Revision)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, id := range in.ChangeIDs {
		if id == "" || wanted[id] {
			return nil, protocol.ErrChangeInvalid
		}
		wanted[id] = true
	}
	out := &protocol.Diff{Comparison: comparison, Format: in.Format, Files: []protocol.DiffFile{}}
	for _, file := range files {
		change := presentChange(comparison, file.Change)
		if in.ChangeIDs != nil && !wanted[change.ID] {
			continue
		}
		delete(wanted, change.ID)
		value := protocol.DiffFile{Change: change}
		switch {
		case file.Status == diff.StatusConflict:
			value.Reason = protocol.DiffReasonConflict
		case file.Binary:
			value.Reason = protocol.DiffReasonBinary
		case file.NonUTF8Patch:
			value.Reason = protocol.DiffReasonNonUTF8
		case file.Repository:
			value.Reason = protocol.DiffReasonRepository
		case in.Format == protocol.DiffFormatSummary:
			value.Reason = protocol.DiffReasonSummary
		case file.Patch == "":
			value.Reason = protocol.DiffReasonEmpty
		case in.Format == protocol.DiffFormatUnified:
			value.Text = file.Patch
		case len(file.Rows) == 0:
			value.Reason = protocol.DiffReasonEmpty
		default:
			value.Rows = make([]protocol.DiffRow, len(file.Rows))
			for i, row := range file.Rows {
				value.Rows[i] = protocol.DiffRow{Kind: rowKinds.mustWire(row.Type), LeftLine: row.LeftLine, RightLine: row.RightLine, Text: row.Text, NoNewline: row.NoNewline}
			}
		}
		out.Files = append(out.Files, value)
	}
	if len(wanted) > 0 {
		return nil, protocol.ErrChangeInvalid
	}
	data, err := json.Marshal(out.Files, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	if len(data) > maxInlineWindowBytes {
		manifest, err := h.publishContent(ctx, protocol.SessionKey{}, protocol.ContentResult, "diff.json", "application/json", data)
		if err != nil {
			return nil, err
		}
		out.Manifest = &manifest
		out.Files = nil
	}
	return out, nil
}

func (h *handler) checkedComparison(ctx context.Context, expected protocol.Comparison) ([]diff.File, error) {
	current, value, err := h.comparison(ctx, expected.WorkspaceID, expected.Mode)
	if err != nil {
		return nil, err
	}
	if value == nil || current != expected {
		return nil, protocol.ErrWorkspaceChanged
	}
	return value.Files, nil
}

func (h *handler) validateReviewLocation(ctx context.Context, key protocol.SessionKey, location protocol.ReviewLocation) error {
	if location.FirstLine < 1 || location.LastLine < location.FirstLine {
		return protocol.ErrLocationInvalid
	}
	session, err := sessionParameter(key.SessionID)
	if err != nil {
		return err
	}
	info, err := h.Sessions.Info(ctx, session)
	if err != nil {
		return wireSessionError(err)
	}
	if info.Session.Workspace().ID() != location.Comparison.WorkspaceID {
		return protocol.ErrLocationInvalid
	}
	files, err := h.checkedComparison(ctx, location.Comparison)
	if err != nil {
		return err
	}
	for _, file := range files {
		change := presentChange(location.Comparison, file.Change)
		if change.ID != location.ChangeID {
			continue
		}
		if change.NonUTF8 || change.Binary || change.Kind == protocol.ChangeConflict {
			return protocol.ErrLocationInvalid
		}
		path, lines := file.Path, file.RightLines
		switch location.Side {
		case protocol.SideBefore:
			if file.PreviousPath != "" {
				path = file.PreviousPath
			}
			lines = file.LeftLines
		case protocol.SideAfter:
		default:
			return protocol.ErrLocationInvalid
		}
		if location.Path != path || location.LastLine > lines {
			return protocol.ErrLocationInvalid
		}
		return nil
	}
	return protocol.ErrLocationInvalid
}
