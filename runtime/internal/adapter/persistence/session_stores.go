package persistence

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	runsapp "github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/scope/core/chat"
)

type SessionStores struct {
	db                  *database
	commandAcceptances  *commandAcceptanceStore
	resourceRetirements *ResourceRetirementStore
	sessions            *SessionStore
	transcript          *TranscriptStore
	interrupts          *InterruptStore
	runs                *RunStore
	executorCheckpoints *ExecutorCheckpointStore
	history             *runsapp.ConversationHistory
	plan                *PlanStore
	approvalRules       *ApprovalRuleStore
	modes               *ModeStore
	toolResults         *ToolResultStore
	childRunStarts      *ChildRunStartReservationStore
	goals               *GoalStore
	replay              *idempotencyStore
	tx                  Transactor
	readSnapshot        Transactor
}

func (b *Bundle) SessionStores(history *runsapp.ConversationHistory) (*SessionStores, error) {
	if history == nil {
		return nil, errors.New("persistence: session conversation history is required")
	}
	return &SessionStores{
		db:                  b.db,
		commandAcceptances:  b.CommandAcceptances,
		resourceRetirements: b.ResourceRetirements,
		sessions:            b.Sessions,
		transcript:          b.Transcript,
		interrupts:          b.Interrupts,
		runs:                b.Runs,
		executorCheckpoints: b.ExecutorCheckpoints,
		history:             history,
		plan:                b.Plan,
		approvalRules:       b.ApprovalRules,
		modes:               b.ApprovalModes,
		toolResults:         b.ToolResults,
		childRunStarts:      b.ChildRunStarts,
		goals:               b.Goals,
		replay:              b.Idempotency,
		tx:                  b.Transactor,
		readSnapshot:        b.ReadSnapshot,
	}, nil
}

var (
	_ sessions.SnapshotReader         = (*SessionStores)(nil)
	_ sessions.MaterialSnapshotReader = (*SessionStores)(nil)
	_ sessions.WriteSets              = (*SessionStores)(nil)
)

func (s *SessionStores) ReadMaterialSnapshot(ctx context.Context, sessionID identity.SessionID, window sessions.ItemWindow) (sessions.MaterialSnapshot, error) {
	var snapshot sessions.MaterialSnapshot
	err := s.readSnapshot(ctx, func(ctx context.Context) error {
		entry, err := s.sessions.CatalogEntry(ctx, sessionID)
		if err != nil {
			return err
		}
		interrupts, err := s.interrupts.List(ctx, sessionID)
		if err != nil {
			return err
		}
		page, err := s.readSessionItems(ctx, sessionID, window, interrupts)
		if err != nil {
			return err
		}
		failedChildren := make([]identity.RunID, len(entry.ChildFailures))
		for i, failure := range entry.ChildFailures {
			failedChildren[i] = failure.RunID
		}
		runs, err := s.runs.SessionRecoveryRuns(ctx, sessionID, page.ItemIDs(), failedChildren)
		if err != nil {
			return err
		}
		steerInputs, err := s.commandAcceptances.UnappliedSteerInputs(ctx, sessionID, runs)
		if err != nil {
			return err
		}
		state, err := s.plan.State(ctx, sessionID)
		if err != nil {
			return err
		}
		current, err := s.goals.Get(ctx, sessionID)
		if err != nil {
			return err
		}
		var currentGoal *goal.Goal
		if stored, found := current.Goal(); found {
			stored = stored.Clone()
			currentGoal = &stored
		}
		snapshot = sessions.MaterialSnapshot{
			UnappliedSteerInputs: steerInputs,
			CatalogEntry:         entry, Items: page.Items, BeforeItems: page.NextCursor, Runs: runs, Interrupts: interrupts, Plan: state,
			Goal: currentGoal,
		}
		return nil
	})
	return snapshot, err
}

func (s *SessionStores) readSessionItems(ctx context.Context, sessionID identity.SessionID, window sessions.ItemWindow, interrupts []runsapp.Pending) (sessions.ItemPage, error) {
	page, err := window.ReadSessionTail(sessionID, func(limit int, visit transcript.ItemVisitor) error {
		return s.transcript.WalkSessionItems(ctx, sessionID, transcript.NewestFirst, 0, limit, visit)
	})
	if err != nil {
		return sessions.ItemPage{}, err
	}
	if page.NextCursor != "" {
		var pendingIDs []identity.ItemID
		for _, pending := range interrupts {
			for _, open := range pending.Interrupts {
				pendingIDs = append(pendingIDs, open.ItemID)
			}
		}
		openItems, err := s.transcript.OpenSessionItems(ctx, sessionID, pendingIDs)
		if err != nil {
			return sessions.ItemPage{}, err
		}
		current := make(map[identity.ItemID]struct{}, len(page.Items))
		for _, item := range page.Items {
			current[item.ID()] = struct{}{}
		}
		for _, item := range openItems {
			if _, shown := current[item.ID()]; !shown {
				page.Items = append(page.Items, item)
			}
		}
	}
	slices.Reverse(page.Items)
	return page, nil
}

func (s *SessionStores) ReadSnapshot(ctx context.Context, sessionID identity.SessionID) (sessions.Snapshot, error) {
	var snapshot sessions.Snapshot
	err := s.readSnapshot(ctx, func(ctx context.Context) error {
		history, err := s.readHistory(ctx, sessionID)
		if err != nil {
			return err
		}
		planHead, err := s.plan.State(ctx, sessionID)
		if err != nil {
			return err
		}
		snapshot.HistorySnapshot = history
		if p, ok := planHead.State(); ok {
			doc := p.Document()
			snapshot.Plan, snapshot.PlanSource = doc.Steps, doc.Source
		}
		return nil
	})
	return snapshot, err
}

func (s *SessionStores) ReadForkMaterial(ctx context.Context, sessionID identity.SessionID) (sessions.ForkMaterial, error) {
	var material sessions.ForkMaterial
	err := s.readSnapshot(ctx, func(ctx context.Context) error {
		history, err := s.readHistory(ctx, sessionID)
		if err != nil {
			return err
		}
		boundaries, err := s.plan.ListBoundaries(ctx, sessionID)
		if err != nil {
			return err
		}
		material = sessions.ForkMaterial{HistorySnapshot: history, PlanBoundaries: boundaries}
		return nil
	})
	return material, err
}

func (s *SessionStores) readHistory(ctx context.Context, sessionID identity.SessionID) (sessions.HistorySnapshot, error) {
	ses, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	messages, err := s.history.Read(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	items, err := s.transcript.ListStored(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	runs, err := s.runs.ListRuns(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	toolResults, err := s.toolResults.List(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	return sessions.HistorySnapshot{
		Session: ses, Messages: messages, Items: items, Runs: runs, ToolResults: toolResults,
	}, nil
}

func (s *SessionStores) ApplyFork(ctx context.Context, fork sessions.ForkPlan) (sessions.CatalogEntry, error) {
	return scopedValue(ctx, s.tx, func(ctx context.Context) (sessions.CatalogEntry, error) {
		if err := s.requireForkParent(ctx, fork); err != nil {
			return sessions.CatalogEntry{}, err
		}
		return s.insertFork(ctx, fork.History(), fork.PlanBoundaries(), fork.PlanReplacement())
	})
}

func (s *SessionStores) requireForkParent(ctx context.Context, fork sessions.ForkPlan) error {
	parent, err := s.sessions.Get(ctx, fork.ParentID())
	if err != nil {
		return err
	}
	if !fork.ParentMatches(parent) {
		return session.ErrRevisionConflict
	}
	return nil
}

func (s *SessionStores) insertFork(ctx context.Context, snapshot sessions.HistorySnapshot, boundaries []sessions.RunPlanBoundary, replacement *plan.Replacement) (sessions.CatalogEntry, error) {
	child := snapshot.Session
	if err := s.sessions.Insert(ctx, child); err != nil {
		if isPrimaryKeyViolation(err) {
			return sessions.CatalogEntry{}, session.ErrRevisionConflict
		}
		return sessions.CatalogEntry{}, err
	}
	if err := s.restorePlanAndHistory(ctx, child.ID(), snapshot.Messages, replacement); err != nil {
		return sessions.CatalogEntry{}, err
	}
	if err := s.restoreRuns(ctx, snapshot.Runs); err != nil {
		return sessions.CatalogEntry{}, err
	}
	if err := s.plan.RestoreBoundaries(ctx, boundaries); err != nil {
		return sessions.CatalogEntry{}, err
	}
	if err := s.restoreTranscript(ctx, snapshot.Items, snapshot.ToolResults); err != nil {
		return sessions.CatalogEntry{}, err
	}
	return s.sessions.entryFor(ctx, child)
}

func (s *SessionStores) ApplyRollback(ctx context.Context, rollback sessions.RollbackPlan) error {
	sessionID := rollback.SessionID()
	dropRunIDs := rollback.DropRunIDs()
	checkpointRootIDs := rollback.CheckpointRootIDs()
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.republishRollbackState(ctx, rollback); err != nil {
			return err
		}
		if err := s.deleteRolledBackRuns(ctx, sessionID, dropRunIDs); err != nil {
			return err
		}
		if len(checkpointRootIDs) > 0 {
			if err := s.executorCheckpoints.DeleteCheckpoints(ctx, sessionID, checkpointRootIDs); err != nil {
				return err
			}
		}
		if err := s.deleteChildRunStarts(ctx, sessionID); err != nil {
			return err
		}
		return nil
	})
}

func (s *SessionStores) republishRollbackState(ctx context.Context, rollback sessions.RollbackPlan) error {
	sessionID := rollback.SessionID()
	if err := s.savePlanReplacement(ctx, sessionID, rollback.PlanReplacement()); err != nil {
		return err
	}
	if err := s.goals.Clear(ctx, sessionID); err != nil {
		return err
	}
	if mark, known := rollback.TruncationMark(); known {
		return s.history.Truncate(ctx, sessionID, mark)
	}
	return nil
}

func (s *SessionStores) deleteRolledBackRuns(ctx context.Context, sessionID identity.SessionID, runIDs []identity.RunID) error {
	for _, runID := range runIDs {
		if err := s.transcript.DeleteRun(ctx, sessionID, runID); err != nil {
			return err
		}
		if err := s.runs.Delete(ctx, sessionID, runID); err != nil {
			return err
		}
		if err := s.interrupts.Delete(ctx, runID); err != nil {
			return err
		}
	}
	return nil
}

func (s *SessionStores) ApplyRestore(ctx context.Context, restore sessions.RestorePlan) (sessions.CatalogEntry, error) {
	sessionReplacement := restore.SessionReplacement()
	snapshot := restore.History()
	planReplacement := restore.PlanReplacement()
	return scopedValue(ctx, s.tx, func(ctx context.Context) (sessions.CatalogEntry, error) {
		restoredSession := sessionReplacement.State()
		sessionID := restoredSession.ID()
		if err := s.requireAvailableResources(ctx, sessionID); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if err := s.saveSessionReplacement(ctx, sessionReplacement); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if err := s.clearSessionOwnedStateExceptPlan(ctx, sessionID); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if err := s.restorePlanAndHistory(ctx, sessionID, snapshot.Messages, planReplacement); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if err := s.restoreRuns(ctx, snapshot.Runs); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if err := s.restoreTranscript(ctx, snapshot.Items, snapshot.ToolResults); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if retirement, replaced := restore.Retirement(); replaced {
			if err := s.resourceRetirements.record(ctx, retirement); err != nil {
				return sessions.CatalogEntry{}, err
			}
		}
		return s.sessions.entryFor(ctx, restoredSession)
	})
}

func (s *SessionStores) saveSessionReplacement(
	ctx context.Context,
	replacement session.Replacement,
) error {
	if _, replacing := replacement.Expected(); !replacing {
		return s.sessions.Insert(ctx, replacement.State())
	}
	return s.sessions.Save(ctx, replacement)
}

func (s *SessionStores) restorePlanAndHistory(
	ctx context.Context,
	sessionID identity.SessionID,
	messages []chat.Message,
	planReplacement *plan.Replacement,
) error {
	if err := s.savePlanReplacement(ctx, sessionID, planReplacement); err != nil {
		return err
	}
	return s.history.Seed(ctx, sessionID, messages)
}

func (s *SessionStores) savePlanReplacement(ctx context.Context, sessionID identity.SessionID, replacement *plan.Replacement) error {
	if replacement == nil {
		return nil
	}
	return s.plan.Save(ctx, sessionID, *replacement)
}

func (s *SessionStores) restoreRuns(ctx context.Context, restored []rundomain.Run) error {
	for _, run := range restored {
		if err := s.runs.Restore(ctx, run); err != nil {
			return err
		}
	}
	return nil
}

func (s *SessionStores) ApplyDelete(ctx context.Context, deletion sessions.DeletePlan) error {
	sessionID := deletion.SessionID()
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.requireAvailableResources(ctx, sessionID); err != nil {
			return err
		}
		if err := s.deleteSession(ctx, sessionID); err != nil {
			return err
		}
		return s.resourceRetirements.record(ctx, deletion.Retirement())
	})
}

func (s *SessionStores) requireAvailableResources(ctx context.Context, sessionID identity.SessionID) error {
	pending, err := s.resourceRetirements.pending(ctx, sessionID)
	if err != nil {
		return err
	}
	if pending {
		return rundomain.ErrSessionBusy
	}
	return nil
}

func (s *SessionStores) deleteSession(ctx context.Context, sessionID identity.SessionID) error {
	if err := s.clearSessionOwnedState(ctx, sessionID); err != nil {
		return err
	}
	return s.sessions.Delete(ctx, sessionID)
}

func (s *SessionStores) clearSessionOwnedState(ctx context.Context, sessionID identity.SessionID) error {
	if err := s.clearSessionOwnedStateExceptPlan(ctx, sessionID); err != nil {
		return err
	}
	return s.plan.DeleteSession(ctx, sessionID)
}

func (s *SessionStores) clearSessionOwnedStateExceptPlan(ctx context.Context, sessionID identity.SessionID) error {
	if err := s.transcript.DeleteSession(ctx, sessionID); err != nil {
		return err
	}
	if err := s.history.Clear(ctx, sessionID); err != nil {
		return err
	}
	if err := s.deleteInterrupts(ctx, sessionID); err != nil {
		return err
	}
	if err := s.executorCheckpoints.DeleteSessionCheckpoints(ctx, sessionID); err != nil {
		return err
	}
	if err := s.runs.DeleteForSession(ctx, sessionID); err != nil {
		return err
	}
	if err := s.approvalRules.DeleteSession(ctx, sessionID); err != nil {
		return err
	}
	if err := s.modes.DeleteSession(ctx, sessionID); err != nil {
		return err
	}
	if err := s.goals.Clear(ctx, sessionID); err != nil {
		return err
	}
	if err := s.deleteChildRunStarts(ctx, sessionID); err != nil {
		return err
	}
	return nil
}

func (s *SessionStores) ApplyTerminal(ctx context.Context, terminal sessions.TerminalPlan, winningCancellationKey string) error {
	root, _ := terminal.RootRun()
	items := terminal.Items()
	messages := terminal.Messages()
	runs := terminal.Runs()
	return s.tx(ctx, func(ctx context.Context) error {
		for _, item := range items {
			if err := s.transcript.ReplaceItem(ctx, item); err != nil {
				return err
			}
		}
		if len(messages) != 0 {
			if err := s.history.Append(ctx, root.SessionID(), messages...); err != nil {
				return fmt.Errorf("persistence: append terminal conversation messages: %w", err)
			}
		}
		if err := s.clearParkedRunState(
			ctx,
			root,
			terminal.CheckpointRootID(),
		); err != nil {
			return err
		}
		return s.terminalizeParkedRuns(ctx, runs, root.ID(), winningCancellationKey)
	})
}

func (s *SessionStores) restoreTranscript(ctx context.Context, items []transcript.Item, bodies []transcript.ToolResultBlob) error {
	byID := make(map[transcript.ToolResultID]*transcript.ToolResultBlob, len(bodies))
	for index := range bodies {
		byID[bodies[index].ID] = &bodies[index]
	}
	for _, item := range items {
		call, _ := item.ToolCall()
		var body *transcript.ToolResultBlob
		if ref := call.Invocation.Offload; ref != nil {
			body = byID[ref.ID]
		}
		if err := s.transcript.writeItem(ctx, item, appendPrecondition(), body); err != nil {
			return err
		}
	}
	return nil
}

func (s *SessionStores) clearParkedRunState(
	ctx context.Context,
	root rundomain.Run,
	checkpointRootID string,
) error {
	if checkpointRootID != "" {
		if err := s.executorCheckpoints.DeleteCheckpoints(ctx, root.SessionID(), []string{checkpointRootID}); err != nil {
			return err
		}
	}
	// Delete the interrupt before the terminal write: while it exists the Run is
	// parked on it, and a Run cannot be both finished and waiting.
	if err := s.interrupts.Delete(ctx, root.ID()); err != nil {
		return err
	}
	return s.deleteChildRunStarts(ctx, root.SessionID())
}

func (s *SessionStores) deleteChildRunStarts(ctx context.Context, sessionID identity.SessionID) error {
	if err := s.childRunStarts.DeleteSession(ctx, sessionID); err != nil {
		return fmt.Errorf("persistence: delete child Run start reservations for Session %q: %w", sessionID, err)
	}
	return nil
}

func (s *SessionStores) terminalizeParkedRuns(ctx context.Context, runs []rundomain.Replacement, rootRunID identity.RunID, winningCancellationKey string) error {
	for _, replacement := range runs {
		run := replacement.State()
		outcome, terminal := run.Outcome()
		if !terminal {
			return fmt.Errorf("persistence: terminal Run %q outcome is required", run.ID())
		}
		switch outcome {
		case runoutcome.Canceled:
			key := ""
			if run.ID() == rootRunID {
				key = winningCancellationKey
			}
			if err := s.runs.Terminalize(ctx, replacement, key); err != nil {
				return err
			}
		case runoutcome.Lost:
			if err := s.runs.RecoverLost(ctx, replacement); err != nil {
				return err
			}
		default:
			return fmt.Errorf("persistence: unsupported parked terminal outcome %s", outcome)
		}
	}
	return nil
}

func (s *SessionStores) deleteInterrupts(ctx context.Context, sessionID identity.SessionID) error {
	pending, err := s.interrupts.List(ctx, sessionID)
	if err != nil {
		return err
	}
	for _, interrupt := range pending {
		if err := s.interrupts.Delete(ctx, interrupt.Root().RunID); err != nil {
			return err
		}
	}
	return nil
}
