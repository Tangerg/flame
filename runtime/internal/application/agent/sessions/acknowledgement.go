package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/samber/lo"
)

type transcriptItems interface {
	ItemsByID(context.Context, []identity.ItemID) (map[identity.ItemID]transcript.Item, error)
	ReplaceItem(ctx context.Context, change transcript.Replacement) error
}

// AcknowledgeOutcomes lets the Session go on without knowing what these calls
// did. Repeating it changes nothing.
func (c *Coordinator) AcknowledgeOutcomes(ctx context.Context, id identity.SessionID, history string, calls []identity.ItemID, complete operation.Reply[[]transcript.Item]) error {
	var runIDs []identity.RunID
	if err := complete(ctx, func(ctx context.Context) ([]transcript.Item, error) {
		if err := c.sessions.CheckHistory(ctx, id, history); err != nil {
			return nil, err
		}
		pending, err := c.mutations.SessionPending(ctx, id)
		if err != nil {
			return nil, err
		}
		if pending {
			return nil, ErrMaintenancePending
		}

		items, err := c.transcript.ItemsByID(ctx, calls)
		if err != nil {
			return nil, err
		}
		acknowledged := make([]transcript.Item, len(calls))
		for i, callID := range calls {
			item, found := items[callID]
			if !found || item.SessionID() != id {
				return nil, transcript.ErrNoUnknownOutcome
			}
			change, err := item.AcknowledgeOutcome(c.now())
			if err != nil {
				return nil, err
			}
			if change != nil {
				if err := c.transcript.ReplaceItem(ctx, *change); err != nil {
					return nil, err
				}
				item = change.State()
				runIDs = append(runIDs, item.RunID())
			}
			acknowledged[i] = item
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
