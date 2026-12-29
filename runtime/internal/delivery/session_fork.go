package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) reviewedFork(ctx context.Context, intent historyIntent) (sessions.ForkSpec, error) {
	proposal := intent.Proposal
	id, err := sessionParameter(proposal.SessionID)
	if err != nil {
		return sessions.ForkSpec{}, err
	}
	draft, err := h.sessionDestination(ctx, *proposal.Destination)
	if errors.Is(err, protocol.ErrWorkspaceUnavailable) || errors.Is(err, protocol.ErrIsolationUnavailable) {
		return sessions.ForkSpec{}, protocol.ErrBindingInvalid
	}
	if err != nil {
		return sessions.ForkSpec{}, err
	}
	if draft.Workspace.ID() != intent.TargetID {
		return sessions.ForkSpec{}, protocol.ErrWorkspaceChanged
	}
	return sessions.ForkSpec{ParentID: id, FromRunID: intent.Boundary.Through, Basis: intent.Source, Destination: draft}, nil
}

func (h *handler) replayFork(ctx context.Context, in protocol.Confirmation, call keyedCall) protocol.OperationResult {
	var intent historyIntent
	reviewErr := h.inspectPreview(ctx, sessionsFork, in.Preview, &intent)
	if reviewErr == nil && !intent.Proposal.NewTask {
		return call.invokeAtomic(ctx, func(outcome atomicOutcome) error {
			spec, err := h.reviewedFork(ctx, intent)
			if err != nil {
				return err
			}
			err = h.Sessions.Fork(ctx, spec, atomicWriteReply(outcome.complete, func(ctx context.Context, child sessions.ForkResult) ([]byte, error) {
				return encodeFork(ctx, h.Store, child, call.method)
			}))
			return wireForkError(err)
		})
	}
	submission := call.workflow()
	payload, err := call.replay.InvokeRecoverable(ctx, call.key, call.fingerprint, call.admit, func(retained bool) error {
		if retained {
			return h.WorktreeForks.Resume(call.dispatch(), submission.Receipt)
		}
		if reviewErr != nil {
			return reviewErr
		}
		spec, err := h.reviewedFork(ctx, intent)
		if err != nil {
			return err
		}
		source, err := h.WorkspaceDiscovery.ResolveRepository(ctx, intent.TargetID)
		if err != nil {
			return wireBoundaryError(wireWorkspaceError(err))
		}
		if err := h.checkCheckoutRevision(ctx, source.Workspace.ID(), intent.CheckoutRevision); err != nil {
			return wireBoundaryError(err)
		}
		return wireForkError(h.WorktreeForks.Fork(ctx, spec, source.Workspace, intent.Task, submission))
	}, encodeAcknowledgement)
	return call.result(ctx, payload, err)
}

// The mapping is frozen alongside the child. A later replay must not look
// up the parent, whose history may have been replaced or removed.
func ForkReceipt(content operation.ContentStore) sessions.ForkEncoder {
	method, _ := contract.lookup(sessionsFork)
	return func(ctx context.Context, result sessions.ForkResult) ([]byte, error) {
		return encodeFork(ctx, content, result, method)
	}
}
func encodeFork(ctx context.Context, content operation.ContentStore, result sessions.ForkResult, method *Method) ([]byte, error) {
	origin := result.Original
	parent := origin.SessionID.String()
	child := presentSession(result.Child)
	ids := []protocol.IdentityMap{{Kind: protocol.MapSession, Original: parent, Copy: child.ID}}
	for _, r := range origin.Runs {
		ids = append(ids, protocol.IdentityMap{Kind: protocol.MapRun, Original: r.Original.String(), Copy: r.Copy.String()})
	}
	for _, item := range origin.Items {
		ids = append(ids, protocol.IdentityMap{Kind: protocol.MapItem, Original: item.Original.String(), Copy: item.Copy.String()})
		if item.Request {
			ids = append(ids, protocol.IdentityMap{Kind: protocol.MapRequest, Original: requestID(item.Original), Copy: requestID(item.Copy)})
		}
	}
	if origin.Plan {
		ids = append(ids, protocol.IdentityMap{Kind: protocol.MapPlan, Original: planID(parent), Copy: planID(child.ID)})
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	mapping, err := publishFor(ctx, content, origin.Owner, protocol.SessionKey{SessionID: child.ID, HistoryID: child.HistoryID}, protocol.ContentResult, "identities.json", "application/json", data, time.Now().UTC().Add(operation.StagingLifetime))
	if err != nil {
		return nil, err
	}
	return encodeAtomicResult(method, &protocol.Forked{Session: child, Source: protocol.SessionKey{SessionID: parent, HistoryID: origin.HistoryID}, ThroughRunID: origin.ThroughRunID.String(), Remap: mapping})
}

func wireForkError(err error) error {
	switch {
	case errors.Is(err, session.ErrBindingInvalid), errors.Is(err, project.ErrNotFound):
		return protocol.ErrBindingInvalid
	default:
		return wireBoundaryError(err)
	}
}
