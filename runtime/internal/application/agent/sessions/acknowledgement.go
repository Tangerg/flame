package sessions

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/samber/lo"
)

var ErrOutcomeKnown = errors.New("sessions: item has no unknown outcome")

type transcriptItems interface {
	Item(ctx context.Context, id identity.ItemID) (transcript.Item, bool, error)
	ReplaceItem(ctx context.Context, change transcript.Replacement) error
}

// AcknowledgeOutcomes lets the Session go on without knowing what these calls
// did. Repeating it changes nothing.
func (c *Coordinator) AcknowledgeOutcomes(ctx context.Context, id identity.SessionID, history string, calls []identity.ItemID, complete operation.Reply[[]transcript.Item]) error {
	var runIDs []identity.RunID
	if err := complete(ctx, func(ctx context.Context) ([]transcript.Item, error) {
		info, err := c.Info(ctx, id)
		if err != nil {
			return nil, err
		}
		if info.HistoryID != history {
			return nil, ErrHistoryChanged
		}
		if info.Maintenance != nil {
			return nil, ErrMaintenancePending
		}
		acknowledged := make([]transcript.Item, len(calls))
		for i, callID := range calls {
			item, found, err := c.transcript.Item(ctx, callID)
			if err != nil {
				return nil, err
			}
			call, _ := item.ToolCall()
			if !found || item.SessionID() != id || !call.OutcomeUnknown() {
				return nil, ErrOutcomeKnown
			}
			if call.AcknowledgedAt.IsZero() {
				change, err := item.AcknowledgeOutcome(c.now())
				if err != nil {
					return nil, err
				}
				if err := c.transcript.ReplaceItem(ctx, change); err != nil {
					return nil, err
				}
				item = change.State()
			}
			acknowledged[i] = item
			runIDs = append(runIDs, item.RunID())
		}
		return acknowledged, nil
	}); err != nil {
		return err
	}
	if len(runIDs) > 0 {
		c.invalidations.Notify(
			invalidation.InSession(invalidation.Runs, id, lo.Uniq(runIDs)...),
			invalidation.InSession(invalidation.Sessions, id),
		)
	}
	return nil
}
