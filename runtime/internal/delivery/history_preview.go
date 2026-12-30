package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type historyIntent struct {
	Proposal         protocol.HistoryProposal
	Source           sessions.HistoryBasis
	Boundary         sessions.ReviewedBoundary
	TargetID         string
	CheckoutRevision string
	Task             workspace.ForkApproval
	Evidence         sessions.CheckpointEvidence
}

func (h *handler) PreviewHistory(ctx context.Context, in protocol.HistoryProposal) (*protocol.HistoryPreview, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	runID, err := wireIdentity("runId", in.Boundary.RunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, protocol.ErrBoundaryInvalid
	}
	selection := sessions.HistorySelection{
		SessionID: id, HistoryID: in.HistoryID, RunID: runID,
		Position: transcript.Position(in.Boundary.Position),
	}
	switch in.Scope {
	case protocol.RollbackFiles:
		selection.Scope = sessions.FilesOnly
	case protocol.RollbackHistoryAndFiles:
		selection.Scope = sessions.HistoryAndFiles
	}
	method := sessionsRollback
	intent := historyIntent{Proposal: in}
	if in.Kind == protocol.HistoryFork {
		method = sessionsFork
		if in.Destination == nil {
			return nil, protocol.ErrInvalidParams
		}
		draft, err := h.sessionDestination(ctx, *in.Destination)
		if err != nil {
			return nil, wireBoundaryError(err)
		}
		selection.SourceVersion = in.SourceVersion
		selection.Destination = &draft
		intent.TargetID = draft.Workspace.ID()
	}
	review, err := h.Sessions.ReviewHistory(ctx, selection)
	if err != nil {
		return nil, wireBoundaryError(err)
	}
	intent.Boundary = review.Boundary
	intent.Source = review.Basis
	out := &protocol.HistoryPreview{Proposal: in, Retained: review.Retained, Removed: review.Removed, Attachments: review.Attachments, OpeningItemID: review.Boundary.Opening.String(), AffectedRoots: make([]string, len(review.AffectedRoots))}
	for i, root := range review.AffectedRoots {
		out.AffectedRoots[i] = root.String()
	}
	if selection.Scope != sessions.HistoryOnly {
		intent.TargetID = review.Workspace.ID()
		comparison, observed, err := h.comparison(ctx, intent.TargetID, protocol.CompareAll)
		if err != nil {
			return nil, wireBoundaryError(err)
		}
		if observed == nil {
			return nil, protocol.ErrBoundaryInvalid
		}
		out.Files = &comparison
		intent.CheckoutRevision = comparison.Revision
		intent.Evidence = review.Evidence
	}
	files := stagedFiles{expires: time.Now().UTC().Truncate(time.Millisecond).Add(operation.StagingLifetime)}
	if in.NewTask {
		if intent.TargetID != review.Workspace.ID() {
			return nil, protocol.ErrInvalidParams
		}
		tree, err := h.previewForkTree(ctx, &intent, &files)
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
		manifest := files.add(protocol.ContentResult, "affected-roots.json", "application/json", roots)
		out.Manifest = &manifest
		out.AffectedRoots = []string{}
	}
	out.Preview, err = h.issuePreview(ctx, method, &in.SessionKey, intent, files.parts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (h *handler) previewForkTree(ctx context.Context, intent *historyIntent, files *stagedFiles) (*protocol.ForkCheckout, error) {
	source, err := h.WorkspaceDiscovery.ResolveRepository(ctx, intent.TargetID)
	if err != nil {
		return nil, wireBoundaryError(wireWorkspaceError(err))
	}
	checkout, err := h.checkout(ctx, protocol.WorkspaceRequest{WorkspaceID: source.Workspace.ID()})
	if err != nil {
		return nil, wireBoundaryError(err)
	}
	if checkout == nil {
		return nil, protocol.ErrBoundaryInvalid
	}
	tree, approval, err := h.TaskWorktrees.ReviewFork(ctx, source.Workspace, "")
	if err != nil {
		return nil, wireBoundaryError(err)
	}
	patch := files.add(protocol.ContentResult, "worktree.patch", "text/x-diff", []byte(tree.Patch))
	intent.Task = approval
	intent.CheckoutRevision = checkout.Revision
	return &protocol.ForkCheckout{
		Source:      *checkout,
		PlannedRoot: protocol.Root{ID: tree.ID, Label: tree.Path, HostPath: tree.Path},
		Patch:       patch,
	}, nil
}

// wireBoundaryError is for a rollback or a fork, which start from a point in the
// history.
func wireBoundaryError(err error) error {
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
		err = wireRestoreError(wireTaskWorktreeError(err))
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
