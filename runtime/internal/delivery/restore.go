package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type restoreReview struct {
	Request   protocol.PreviewRestoreRequest
	Basis     sessions.HistoryBasis
	BlockedBy string
}

func (s *Handler) PreviewRestore(ctx context.Context, in protocol.PreviewRestoreRequest) (*protocol.RestorePreview, error) {
	if in.Mode != protocol.RestoreCreate && in.Mode != protocol.RestoreReplace || (in.Mode == protocol.RestoreReplace) != (in.Existing != nil) || in.WorkspaceID == "" || in.Ref == "" || in.SHA256 == "" {
		return nil, protocol.ErrInvalidParams
	}
	snapshot, err := s.restoreSnapshot(ctx, in)
	if err != nil {
		return nil, err
	}
	review := restoreReview{Request: in}
	result := &protocol.RestorePreview{PreviewRestoreRequest: in, SessionID: snapshot.Session.ID().String(), Items: len(snapshot.Items)}
	result.Roots, result.Unresolved = archiveOverview(snapshot)
	review.Basis, err = s.sessions.CheckRestore(ctx, snapshot)
	if err != nil {
		if !errors.Is(err, sessions.ErrUnresolvedHistory) && !errors.Is(err, run.ErrSessionBusy) {
			return nil, restoreError(err)
		}
		review.BlockedBy = protocol.ProblemType(restoreError(err))
		result.BlockedBy = []string{review.BlockedBy}
	} else if in.Existing == nil && review.Basis.HistoryID != "" || in.Existing != nil && (in.Existing.HistoryID == "" || in.Existing.HistoryID != review.Basis.HistoryID) {
		return nil, protocol.ErrIdentityConflict
	}
	result.Preview, err = s.issuePreview(ctx, historyRestore, in.Existing, review)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Handler) restoreSnapshot(ctx context.Context, in protocol.PreviewRestoreRequest) (sessions.Snapshot, error) {
	var zero sessions.Snapshot
	stored, err := readStagedContent(ctx, s.content, in.Ref)
	if errors.Is(err, ErrContentGone) {
		return zero, protocol.ErrContentGone
	}
	if err != nil {
		return zero, err
	}
	if stored.Purpose != "restore" || stored.SHA256 != in.SHA256 || protocol.ContentDigest(stored.Data) != in.SHA256 {
		return zero, protocol.ErrArchiveInvalid
	}
	art, err := loadArchive(stored.Data)
	if err != nil {
		return zero, err
	}
	if in.Existing != nil && in.Existing.SessionID != art.Session.ID {
		return zero, protocol.ErrIdentityConflict
	}
	workspace, err := s.sessionWorkspace(ctx, in.WorkspaceID, art.Session.Isolated)
	if errors.Is(err, protocol.ErrIsolationUnavailable) {
		return zero, protocol.ErrCapabilityUnavailable
	}
	if err != nil {
		return zero, err
	}
	snapshot, err := decodeArchive(art, workspace)
	if err != nil {
		return zero, protocol.NewFailure(protocol.ErrArchiveInvalid, err.Error(), err)
	}
	return snapshot, nil
}

func archiveOverview(snapshot sessions.Snapshot) (int, []protocol.Effect) {
	var roots int
	for _, r := range snapshot.Runs {
		if r.Lineage().IsRoot() {
			roots++
		}
	}
	var unresolved []protocol.Effect
	for _, item := range snapshot.Items {
		if call, ok := item.ToolCall(); ok && call.OutcomeUnknown() && call.AcknowledgedAt.IsZero() {
			unresolved = append(unresolved, presentEffect(item))
		}
	}
	return roots, unresolved
}

func (s *Handler) commitRestore(ctx context.Context, in protocol.Confirmation, outcome atomicOutcome) error {
	var review restoreReview
	if err := s.inspectPreview(ctx, historyRestore, in.Preview, &review); err != nil {
		return err
	}
	switch review.BlockedBy {
	case "":
	case protocol.ErrEffectUnresolved.Code():
		return wireSessionErr(sessions.ErrUnresolvedHistory)
	case protocol.ErrSessionBusy.Code():
		return protocol.ErrSessionBusy
	default:
		return protocol.ErrPreviewChanged
	}
	snapshot, err := s.restoreSnapshot(ctx, review.Request)
	if err != nil {
		return restoreCommitError(err)
	}
	reply := atomicReply(outcome.complete, func(info sessions.Info) ([]byte, error) {
		result := &protocol.Restored{Session: presentSession(info.CatalogEntry), Items: len(snapshot.Items)}
		result.Roots, result.Unresolved = archiveOverview(snapshot)
		if state, authored := info.Plan.Authored(); authored {
			result.Plan = new(presentPlanRef(result.Session.ID, state.Snapshot()))
		}
		return encodeAtomicResult(outcome.method, result)
	})
	err = s.sessions.RestoreSession(ctx, snapshot, review.Basis, reply)
	return restoreCommitError(restoreError(err))
}

func restoreError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, run.ErrIdentityConflict), errors.Is(err, transcript.ErrIdentityConflict), errors.Is(err, transcript.ErrToolResultIdentityConflict):
		return protocol.ErrIdentityConflict
	case errors.Is(err, run.ErrSessionBusy):
		return protocol.ErrSessionBusy
	case errors.Is(err, sessions.ErrRestoreChanged):
		return protocol.ErrPreviewChanged
	default:
		return wireSessionErr(err)
	}
}

func restoreCommitError(err error) error {
	if errors.Is(err, protocol.ErrWorkspaceUnavailable) || errors.Is(err, protocol.ErrBindingInvalid) {
		return protocol.ErrPreviewChanged
	}
	return err
}
