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
			tree.items, err = pending.matchItems(open)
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

func (r *Recovery) planTree(ctx context.Context, tree recoveryTree, at time.Time) (recoveryTreeOutcome, error) {
	root := tree.root
	loss := run.LossRestart
	if tree.pending != nil {
		sess, err := r.store.SessionByID(ctx, root.SessionID())
		if err != nil {
			return nil, fmt.Errorf("runs: load recovery session %q: %w", root.SessionID(), err)
		}
		reason, lost, err := parkedTreeLoss(ctx, tree.activeTree, *tree.pending, sess, r.store, r.waiting)
		if err != nil {
			return nil, err
		}
		if !lost {
			return preservedRecoveryTree{session: root.SessionID()}, nil
		}
		loss = reason
	}
	ending := run.Lost{Loss: run.Loss{Reason: loss}}
	return tree.terminate(ctx, r.store, ending, at, tree.items, tree.attempts)
}
