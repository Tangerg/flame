package runs

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type recoveryTree struct {
	activeTree
	latest   time.Time
	items    unsettledItems
	pending  *Pending
	attempts []OwnedToolAttempt
}

func (t *recoveryTree) observe(at time.Time) {
	if at.After(t.latest) {
		t.latest = at
	}
}

func (r *Recovery) readRecoveryTree(ctx context.Context, rootID identity.RunID, values []run.Run) (recoveryTree, error) {
	active, err := newActiveTree(rootID, values)
	if err != nil {
		return recoveryTree{}, err
	}
	tree := recoveryTree{activeTree: active}
	for _, member := range active.runsByID {
		tree.observe(member.UpdatedAt())
	}
	id := tree.root.SessionID()
	items, err := r.store.OpenItems(ctx, id)
	if err != nil {
		return recoveryTree{}, err
	}
	latest, err := r.store.LatestItemTime(ctx, id)
	if err != nil {
		return recoveryTree{}, err
	}
	tree.observe(latest)
	open := indexItems(items)
	tree.attempts, err = r.store.ListOpenToolInvocations(ctx, id)
	if err != nil {
		return recoveryTree{}, err
	}
	for _, attempt := range tree.attempts {
		owner, found := tree.runsByID[attempt.RunID]
		if !found || attempt.SegmentID != owner.ActiveSegmentID() {
			return recoveryTree{}, fmt.Errorf("tool invocation %q has no active segment %q", attempt.CallID, attempt.SegmentID)
		}
		item, found := open[attempt.ItemID]
		if !found || item.RunID() != owner.ID() || item.Kind() != transcript.ToolCall {
			return recoveryTree{}, fmt.Errorf("tool invocation %q has no running item %q", attempt.CallID, attempt.ItemID)
		}
		tree.observe(attempt.StartedAt)
	}
	if tree.root.State() == run.Waiting {
		pending, found, err := r.store.Pending(ctx, rootID)
		if err != nil {
			return recoveryTree{}, err
		}
		if found {
			if err := pending.validateTree(active); err != nil {
				return recoveryTree{}, err
			}
			tree.pending = &pending
			tree.observe(pending.CreatedAt)
			tree.items, err = pending.matchItems(id, open)
			return tree, err
		}
	}
	for _, item := range items {
		if item.Kind() == transcript.QuestionItem {
			tree.items.requests = append(tree.items.requests, item)
		} else {
			tree.items.tools = append(tree.items.tools, item)
		}
	}
	return tree, nil
}

func (r *Recovery) treeLoss(ctx context.Context, tree recoveryTree) (run.LossReason, bool, error) {
	if tree.pending == nil {
		return run.LossRestart, true, nil
	}
	id := tree.root.SessionID()
	sess, err := r.store.SessionByID(ctx, id)
	if err != nil {
		return "", false, fmt.Errorf("runs: load recovery session %q: %w", id, err)
	}
	return parkedTreeLoss(ctx, tree.activeTree, *tree.pending, sess, r.store, r.waiting)
}
