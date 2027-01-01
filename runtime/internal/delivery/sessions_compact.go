package delivery

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func compactionAdmission(evidence operation.CommandEvidence) (*protocol.CompactionStarted, error) {
	return &protocol.CompactionStarted{
		SessionKey: protocol.SessionKey{SessionID: evidence.SessionID, HistoryID: evidence.HistoryID},
		RunID:      evidence.RunID,
	}, nil
}

func (h *handler) admitCompaction(ctx context.Context, in protocol.CompactSessionRequest, intent runs.CommandIdentity) error {
	basis, err := h.openingBasis(ctx, in.SessionKey, in.Condition)
	if err != nil {
		return err
	}
	opening, actor := operation.DetachActor(ctx)
	if err := h.RunOpenings.Compact(opening, runs.CompactCommand{
		SessionID: basis.SessionID, Basis: basis, Actor: actor, Direction: in.Direction, Acceptance: intent,
	}); err != nil {
		return wireRunStartError(err)
	}
	return nil
}

func presentCompaction(request *run.CompactionRequest) *protocol.RunCompaction {
	if request == nil {
		return nil
	}
	return &protocol.RunCompaction{Direction: request.Direction}
}
