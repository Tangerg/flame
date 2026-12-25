package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentEffect(item transcript.Item) protocol.Effect {
	call, _ := item.ToolCall()
	inv := call.Invocation
	return protocol.Effect{
		ID: item.ID().String(), Tool: presentToolID(inv.Source, inv.SourceFingerprint), Title: inv.Title,
		Target: callTarget(call), AcknowledgedAt: call.AcknowledgedAt,
	}
}

func presentEffects(items []transcript.Item) []protocol.Effect {
	effects := make([]protocol.Effect, len(items))
	for i, item := range items {
		effects[i] = presentEffect(item)
	}
	return effects
}

func (s *Handler) commitAcknowledgement(ctx context.Context, in protocol.AcknowledgeEffectsRequest, outcome atomicOutcome) error {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	calls := make([]identity.ItemID, len(in.EffectIDs))
	for i, effect := range in.EffectIDs {
		if calls[i], err = wireIdentity("effectIds", effect, identity.ParseItem); err != nil {
			return err
		}
	}
	reply := atomicReply(outcome.complete, func(acknowledged []transcript.Item) ([]byte, error) {
		return encodeAtomicResult(outcome.method, &protocol.AcknowledgedEffects{Effects: presentEffects(acknowledged)})
	})
	err = s.sessions.AcknowledgeOutcomes(ctx, id, in.HistoryID, calls, reply)
	switch {
	case errors.Is(err, sessions.ErrOutcomeKnown):
		return protocol.ErrNotFound
	case errors.Is(err, sessions.ErrMaintenancePending):
		return protocol.ErrMaintenancePending
	default:
		return wireSessionErr(err)
	}
}
