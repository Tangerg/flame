package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type historyIntent struct {
	Proposal         protocol.HistoryProposal
	Source           sessions.RestoreBasis
	Through          identity.RunID
	WorkspaceID      string
	TargetID         string
	CheckoutRevision string
	Task             sessions.WorktreeForkApproval
	Evidence         sessions.CheckpointEvidence
}

func (s *Handler) PreviewHistory(ctx context.Context, in protocol.HistoryProposal) (*protocol.HistoryPreview, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	runID, err := wireIdentity("runId", in.Boundary.RunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, protocol.ErrBoundaryInvalid
	}
	selection := sessions.HistorySelection{SessionID: id, HistoryID: in.HistoryID, RunID: runID, Before: in.Boundary.Position == protocol.BoundaryBefore, Latest: in.Boundary.Position == protocol.BoundaryLatest, Files: in.Scope == protocol.RollbackFiles || in.Scope == protocol.RollbackHistoryAndFiles, FilesOnly: in.Scope == protocol.RollbackFiles}
	method := sessionsRollback
	intent := historyIntent{Proposal: in}
	if in.Kind == protocol.HistoryFork {
		method = sessionsFork
		if in.Destination == nil {
			return nil, protocol.ErrInvalidParams
		}
		draft, err := s.sessionDestination(ctx, *in.Destination)
		if err != nil {
			return nil, historyError(err)
		}
		selection.Destination = &draft
		intent.TargetID = draft.Workspace.ID()
	}
	review, err := s.sessions.ReviewHistory(ctx, selection)
	if err != nil {
		return nil, historyError(err)
	}
	intent.Through = review.Through
	intent.Source = review.Basis
	intent.WorkspaceID = review.Workspace.ID()
	out := &protocol.HistoryPreview{Proposal: in, Retained: review.Retained, Removed: review.Removed, Attachments: review.Attachments, OpeningItemID: review.Opening.String(), AffectedRoots: make([]string, len(review.AffectedRoots)), Effects: []protocol.Effect{}}
	for i, root := range review.AffectedRoots {
		out.AffectedRoots[i] = root.String()
	}
	if selection.Files {
		comparison, observed, err := s.comparison(ctx, intent.WorkspaceID, protocol.CompareAll)
		if err != nil {
			return nil, historyError(err)
		}
		if observed == nil {
			return nil, protocol.ErrBoundaryInvalid
		}
		out.Files = &comparison
		intent.CheckoutRevision = comparison.Revision
		intent.Evidence = review.Evidence
	}
	if in.NewTask {
		if intent.TargetID != intent.WorkspaceID {
			return nil, protocol.ErrInvalidParams
		}
		tree, err := s.previewForkTree(ctx, id, &intent, *selection.Destination)
		if err != nil {
			return nil, err
		}
		out.Worktree = tree
	}
	roots, err := json.Marshal(out.AffectedRoots)
	if err != nil {
		return nil, err
	}
	if len(roots) > maxInlineWindowBytes {
		manifest, err := s.publishSessionContent(ctx, in.SessionKey, "result", "affected-roots.json", "application/json", roots)
		if err != nil {
			return nil, err
		}
		out.Manifest = &manifest
		out.AffectedRoots = []string{}
	}
	out.Preview, err = s.issuePreview(ctx, method, &in.SessionKey, intent)
	if err != nil {
		return nil, err
	}
	if out.Worktree != nil {
		out.Worktree.Preview = out.Preview
	}
	return out, nil
}

func (s *Handler) previewForkTree(ctx context.Context, id identity.SessionID, intent *historyIntent, draft session.Draft) (*protocol.Handoff, error) {
	spec := sessions.ForkSpec{ParentID: id, FromRunID: intent.Through, Basis: intent.Source, Destination: draft}
	checkout, err := s.checkout(ctx, protocol.WorkspaceRequest{WorkspaceID: intent.WorkspaceID})
	if err != nil {
		return nil, historyError(err)
	}
	if checkout == nil {
		return nil, protocol.ErrBoundaryInvalid
	}
	review, err := s.worktreeForks.Preview(ctx, spec)
	if err != nil {
		return nil, historyError(err)
	}
	tree := review.Checkout
	patch, err := s.publishSessionContent(ctx, intent.Proposal.SessionKey, "result", "worktree.patch", "text/x-diff", []byte(tree.Patch))
	if err != nil {
		return nil, err
	}
	intent.Task = sessions.WorktreeForkApproval{ID: tree.ID, Digest: review.Digest}
	intent.CheckoutRevision = checkout.Revision
	return &protocol.Handoff{
		Task:   protocol.TaskTree{ID: tree.ID, SourceID: intent.WorkspaceID, Version: review.Digest, State: protocol.TreePreparing, BaseCommit: tree.Head, Effects: []protocol.Effect{}},
		Target: *checkout, Digest: review.Digest, Patch: patch, Conflicts: []string{},
		PlannedRoot: &protocol.Root{ID: tree.ID, Label: tree.Path, HostPath: tree.Path},
	}, nil
}

func (s *Handler) checkReviewedWorkspace(ctx context.Context, intent historyIntent) error {
	if intent.CheckoutRevision == "" {
		return nil
	}
	checkout, err := s.checkout(ctx, protocol.WorkspaceRequest{WorkspaceID: intent.WorkspaceID})
	if err != nil {
		return historyError(err)
	}
	if checkout == nil || checkout.Revision != intent.CheckoutRevision {
		return protocol.ErrWorkspaceChanged
	}
	return nil
}

func historyError(err error) error {
	switch {
	case errors.Is(err, transcript.ErrRunNotFound), errors.Is(err, transcript.ErrNotRoot):
		return protocol.ErrBoundaryInvalid
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, sessions.ErrWorkspaceChanged), errors.Is(err, workspace.ErrTaskWorktreeChanged):
		return protocol.ErrWorkspaceChanged
	case errors.Is(err, sessions.ErrWorkspaceMutationPending):
		return protocol.ErrSessionBusy
	case errors.Is(err, sessions.ErrCheckpointUnavailable):
		return protocol.ErrBoundaryInvalid
	case errors.Is(err, sessions.ErrCheckpointConflict):
		return protocol.ErrWorkspaceChanged
	default:
		err = restoreError(taskWorktreeError(err))
		switch {
		case errors.Is(err, protocol.ErrBindingInvalid), errors.Is(err, protocol.ErrIsolationUnavailable):
			return protocol.ErrInvalidParams
		case errors.Is(err, protocol.ErrWorkspaceUnavailable), errors.Is(err, protocol.ErrVcsUnavailable), errors.Is(err, protocol.ErrPathForbidden):
			return protocol.ErrWorkspaceChanged
		default:
			return err
		}
	}
}
