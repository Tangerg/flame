package delivery

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const draftLifetime = operation.StagingLifetime

func (h *handler) HistoryOperation(ctx context.Context, in protocol.HistoryOperationRequest) (*protocol.Maintenance, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	m, err := h.Sessions.HistoryOperation(ctx, id, in.OperationID)
	if errors.Is(err, sessions.ErrOperationNotFound) {
		return nil, protocol.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return new(presentMaintenance(m)), nil
}

func presentMaintenance(m sessions.Maintenance) protocol.Maintenance {
	return protocol.Maintenance{
		ID: m.ID, SessionID: m.SessionID.String(), PriorHistoryID: m.PriorHistoryID, HistoryID: m.HistoryID,
		State: protocol.MaintenanceState(m.State), Files: m.Files, UpdatedAt: m.UpdatedAt,
	}
}

func (h *handler) replayRollback(ctx context.Context, in protocol.Confirmation, call keyedCall) protocol.OperationResult {
	var intent historyIntent
	reviewErr := h.inspectPreview(ctx, sessionsRollback, in.Preview, &intent)
	owner := operation.ContentOwner(ctx)
	if reviewErr == nil && intent.Proposal.Scope == protocol.RollbackHistory {
		return call.invokeAtomic(ctx, func(outcome atomicOutcome) error {
			id, err := sessionParameter(intent.Proposal.SessionID)
			if err != nil {
				return err
			}
			reply := atomicWriteReply(outcome.complete, func(ctx context.Context, result sessions.RollbackResult) ([]byte, error) {
				return encodeRollback(ctx, h.Store, owner, result, call.method)
			})
			return wireBoundaryError(h.Sessions.RollbackHistory(ctx, id, intent.Boundary, intent.Source, reply))
		})
	}
	receipt := sessions.WorkspaceRollbackReceipt{Owner: owner, Key: call.key, Fingerprint: call.fingerprint}
	payload, err := call.replay.InvokeRecoverable(ctx, call.key, call.fingerprint, call.admit, func(retained bool) error {
		if retained {
			return h.Sessions.ResumeRollback(call.dispatch(), receipt)
		}
		if reviewErr != nil {
			return reviewErr
		}
		id, err := sessionParameter(intent.Proposal.SessionID)
		if err != nil {
			return err
		}
		current, err := h.Sessions.Info(ctx, id)
		if err != nil {
			return wireBoundaryError(err)
		}
		if current.Maintenance != nil {
			return protocol.ErrSessionBusy
		}
		if err := h.checkCheckoutRevision(ctx, intent.TargetID, intent.CheckoutRevision); err != nil {
			return wireBoundaryError(err)
		}
		spec := sessions.WorkspaceRollbackSpec{SessionID: id, Boundary: intent.Boundary, RestoreHistory: intent.Proposal.Scope == protocol.RollbackHistoryAndFiles, Receipt: receipt, Evidence: intent.Evidence}
		return wireBoundaryError(h.Sessions.RollbackWorkspace(ctx, spec, intent.Source, call.dispatch))
	}, encodeAcknowledgement)
	return call.result(ctx, payload, err)
}

func RollbackReceipt(content operation.ContentStore) sessions.RollbackReceiptEncoder {
	return func(ctx context.Context, owner string, result sessions.RollbackResult, cause error) ([]byte, error) {
		if cause != nil {
			return encodeAcknowledgement(wireBoundaryError(cause))
		}
		method, _ := contract.lookup(sessionsRollback)
		return encodeRollback(ctx, content, owner, result, method)
	}
}

func encodeRollback(ctx context.Context, content operation.ContentStore, owner string, result sessions.RollbackResult, method *Method) ([]byte, error) {
	out := &protocol.RollbackResult{Maintenance: presentMaintenance(result.Maintenance)}
	if opening := result.Opening; opening != nil {
		source := protocol.SessionKey{SessionID: out.Maintenance.SessionID, HistoryID: out.Maintenance.HistoryID}
		now := time.Now().UTC().Truncate(time.Millisecond)
		expires := now.Add(draftLifetime)
		project := itemProjection{reference: func(ctx context.Context, _ protocol.SessionKey, _ string, _ int, data []byte, media, name string) (*protocol.Content, error) {
			ref, err := publishFor(ctx, content, owner, source, protocol.ContentDraft, name, media, data, expires)
			return &ref, err
		}}
		blocks, err := project.blocks(ctx, protocol.SessionKey{}, opening.ItemID.String(), opening.Body.Content)
		if err != nil {
			return nil, err
		}
		out.Draft = &protocol.RestoredDraft{ID: rand.Text(), RunID: opening.RootRunID.String(), OpeningItemID: opening.ItemID.String(), Blocks: blocks, ExpiresAt: expires}
		if err := method.Meta.ValidateResult(out); err != nil {
			return nil, err
		}
		// The receipt keeps the decision and draft identity. The private body
		// and its attachments must be revoked in the same transaction.
		data, err := json.Marshal(blocks)
		if err != nil {
			return nil, err
		}
		if err := content.PublishContent(ctx, owner, operation.StagedContent{
			SessionID: source.SessionID, HistoryID: source.HistoryID,
			Ref: out.Draft.ID, Purpose: draftPurpose, MediaType: "application/json",
			SHA256: protocol.ContentDigest(data), Data: data, ExpiresAt: expires,
		}, now); err != nil {
			return nil, err
		}
		out.Draft.Blocks = nil
		return encodeStoredOutcome(protocol.OperationResult{Value: out})
	} else {
		out.Unavailable = protocol.DraftNoOpening
	}
	return encodeAtomicResult(method, out)
}

const draftPurpose = privatePurpose + "draft"

func discloseDraft(ctx context.Context, store operation.ContentStore, result *protocol.RollbackResult) error {
	draft := result.Draft
	if draft == nil {
		return nil
	}
	now := time.Now()
	if !now.Before(draft.ExpiresAt) {
		result.Draft = nil
		result.Unavailable = protocol.DraftExpired
		return nil
	}
	stored, found, err := store.ReadContent(ctx, draft.ID, now)
	if err != nil {
		return err
	}
	if !found {
		result.Draft = nil
		result.Unavailable = protocol.DraftRemoved
		return nil
	}
	if stored.Purpose != draftPurpose || !stored.ExpiresAt.Equal(draft.ExpiresAt) || stored.SHA256 != protocol.ContentDigest(stored.Data) {
		return operation.ErrOutcomeConflict
	}
	return decodeStoredJSON(stored.Data, &draft.Blocks)
}
