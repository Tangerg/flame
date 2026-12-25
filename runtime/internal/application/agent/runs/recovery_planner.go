package runs

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type recoveryPlanner struct {
	ctx           context.Context
	store         RecoveryStore
	waiting       WaitingExecutions
	pendingByRoot map[identity.RunID]Pending
	trees         map[identity.RunID]recoveryRunTree
	transcripts   map[identity.SessionID][]transcript.Item
	commit        RecoveryCommit
	finishedAt    time.Time
}

func newRecoveryPlanner(ctx context.Context, recovery *Recovery, claims *recoverySessionClaims) (*recoveryPlanner, error) {
	activeRoots := claims.activeRoots()
	pending, err := recovery.store.ListPendingInterrupts(ctx)
	if err != nil {
		return nil, fmt.Errorf("runs: load pending interrupts for recovery: %w", err)
	}
	pending = slices.DeleteFunc(pending, func(open Pending) bool {
		_, active := activeRoots[open.Root().RunID]
		return !active
	})
	tools, err := recovery.store.ListOpenToolInvocations(ctx)
	if err != nil {
		return nil, fmt.Errorf("runs: load open Tool invocations for recovery: %w", err)
	}
	tools = slices.DeleteFunc(tools, func(open OwnedToolAttempt) bool { return !claims.includes(open.SessionID) })
	pendingByRun, err := indexRecoveryPending(pending, activeRoots)
	if err != nil {
		return nil, err
	}
	trees, err := groupRecoveryRunTrees(claims.active)
	if err != nil {
		return nil, err
	}
	planner := &recoveryPlanner{
		ctx:           ctx,
		store:         recovery.store,
		waiting:       recovery.waiting,
		pendingByRoot: pendingByRun,
		trees:         trees,
		transcripts:   make(map[identity.SessionID][]transcript.Item),
		commit:        RecoveryCommit{toolAttempts: tools},
		finishedAt:    recovery.now().UTC(),
	}
	// Wall time can move backward across a reboot, so the recovery timestamp
	// derives from what was recorded before it.
	for _, value := range claims.active {
		planner.observeTime(value.UpdatedAt())
	}
	for _, open := range pending {
		planner.observeTime(open.CreatedAt)
	}
	for _, open := range tools {
		planner.observeTime(open.StartedAt)
	}
	// Every active tree's Transcript is required by planTree anyway. Preload it
	// before constructing any terminal facts so a later Item in one tree cannot
	// advance the shared recovery timestamp after another tree was planned.
	for _, tree := range trees {
		items, err := planner.transcript(tree)
		if err != nil {
			return nil, err
		}
		if err := validateOpenToolAttempts(tree, items, tools); err != nil {
			return nil, err
		}
	}
	for index := range tools {
		tools[index].State, tools[index].FinishedAt = ToolInvocationIncomplete, planner.finishedAt
	}
	return planner, nil
}

func (r *recoveryPlanner) observeTime(value time.Time) {
	value = value.UTC()
	if value.After(r.finishedAt) {
		r.finishedAt = value
	}
}

func (r *recoveryPlanner) plan() (RecoveryCommit, error) {
	trees := slices.SortedFunc(maps.Values(r.trees), func(left, right recoveryRunTree) int {
		return left.root.SessionID().Compare(right.root.SessionID())
	})
	for _, tree := range trees {
		outcome, err := r.planTree(tree)
		if err != nil {
			return RecoveryCommit{}, err
		}
		r.commit.trees = append(r.commit.trees, outcome)
	}
	return r.commit, nil
}

func (r *recoveryPlanner) planTree(tree recoveryRunTree) (recoveryTreeOutcome, error) {
	root := tree.root
	items, err := r.transcript(tree)
	if err != nil {
		return nil, err
	}
	open, hasInterrupt := r.pendingByRoot[root.ID()]
	loss := rundomain.LossRestart
	if root.State() == rundomain.Waiting && hasInterrupt {
		sess, sessionErr := r.session(root.SessionID())
		if sessionErr != nil {
			return nil, sessionErr
		}
		waitingLoss, lost, lossErr := parkedTreeLoss(r.ctx, tree, open, sess, items, r.store, r.waiting)
		if lossErr != nil {
			return nil, lossErr
		}
		if !lost {
			return preservedRecoveryTree{session: root.SessionID()}, nil
		}
		loss = waitingLoss
	}
	history, err := r.store.ReadMessages(r.ctx, root.SessionID())
	if err != nil {
		return nil, fmt.Errorf("runs: load recovery conversation for Session %q: %w", root.SessionID(), err)
	}
	ending := rundomain.Lost{Loss: rundomain.Loss{Reason: loss}}
	unanswered := make(map[string]tool.Failure)
	for _, open := range r.commit.toolAttempts {
		if open.RunID == root.ID() {
			unanswered[open.SourceCallID] = interruptedToolCall(ending, open)
		}
	}
	messages, err := TerminalConversation(r.ctx, r.store, root.SessionID(), root.ID(), history, ending, unanswered)
	if err != nil {
		return nil, fmt.Errorf(
			"runs: close recovery conversation for root Run %q: %w",
			root.ID(),
			err,
		)
	}
	closure := recoveryConversationClosure{previousCount: len(history), messages: messages}
	return recoverLostTree(tree, items, closure, r.finishedAt, ending, r.commit.toolAttempts)
}

func (r *recoveryPlanner) transcript(tree recoveryRunTree) ([]transcript.Item, error) {
	sessionID := tree.root.SessionID()
	if items, ok := r.transcripts[sessionID]; ok {
		return items, nil
	}
	items, err := r.store.ListTranscript(r.ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("runs: load recovery transcript for Session %q: %w", sessionID, err)
	}
	if err := validateRecoveryTranscript(tree, items); err != nil {
		return nil, err
	}
	for _, item := range items {
		r.observeTime(item.OccurredAt())
		if call, ok := item.ToolCall(); ok {
			r.observeTime(call.FinishedAt)
		}
	}
	r.transcripts[sessionID] = items
	return items, nil
}

func (r *recoveryPlanner) session(sessionID identity.SessionID) (session.Session, error) {
	sess, err := r.store.SessionByID(r.ctx, sessionID)
	if err != nil {
		return session.Session{}, fmt.Errorf("runs: load recovery Session %q: %w", sessionID, err)
	}
	return sess, nil
}
