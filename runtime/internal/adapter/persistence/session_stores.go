package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

type SessionStores struct {
	db                  *database
	resourceRetirements *ResourceRetirementStore
	sessions            *SessionStore
	transcript          *TranscriptStore
	interrupts          *InterruptStore
	runs                *RunStore
	executorCheckpoints *ExecutorCheckpointStore
	history             *ConversationStore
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

func (b *Bundle) SessionStores() *SessionStores {
	return &SessionStores{
		db:                  b.db,
		resourceRetirements: b.ResourceRetirements,
		sessions:            b.Sessions,
		transcript:          b.Transcript,
		interrupts:          b.Interrupts,
		runs:                b.Runs,
		executorCheckpoints: b.ExecutorCheckpoints,
		history:             b.Conversations,
		plan:                b.Plan,
		approvalRules:       b.ApprovalRules,
		modes:               b.ApprovalModes,
		toolResults:         b.ToolResults,
		childRunStarts:      b.ChildRunStarts,
		goals:               b.Goals,
		replay:              b.Idempotency,
		tx:                  b.Transactor,
		readSnapshot:        b.ReadSnapshot,
	}
}

var (
	_ sessions.SnapshotReader = (*SessionStores)(nil)
	_ sessions.MaterialReader = (*SessionStores)(nil)
	_ sessions.WriteSets      = (*SessionStores)(nil)
)

func (s *SessionStore) CheckExecution(ctx context.Context, id identity.SessionID) error {
	var info sessions.Info
	if err := s.readOpening(ctx, id, &info); err != nil {
		return err
	}
	return info.CheckExecution()
}

func (s *SessionStore) CheckOpening(ctx context.Context, id identity.SessionID, expected *runs.OpeningBasis) error {
	var info sessions.Info
	if err := s.readOpening(ctx, id, &info); err != nil {
		return err
	}
	if expected != nil && info.HistoryID != expected.HistoryID {
		return sessions.ErrHistoryChanged
	}
	current, err := info.OpeningBasis()
	if err != nil {
		return err
	}
	if expected != nil && current != *expected {
		return runs.ErrOpeningChanged
	}
	return nil
}

func (s *SessionStore) readOpening(ctx context.Context, id identity.SessionID, info *sessions.Info) error {
	entry, err := s.CatalogEntry(ctx, id)
	if err != nil {
		return err
	}
	info.CatalogEntry = entry
	if !entry.Session.Project().IsZero() {
		info.Project, err = s.db.sessionProject(ctx, id)
		if err != nil {
			return err
		}
	}
	info.Unresolved, err = newTranscriptStore(s.db).Unresolved(ctx, id)
	if err != nil {
		return err
	}
	var operationID string
	err = s.db.connection(ctx).QueryRowContext(ctx, `SELECT operation_id FROM pending_workspace_mutations WHERE session_id=?`, id).Scan(&operationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := s.db.readMaintenance(ctx, id, operationID)
	if err != nil {
		return err
	}
	info.Maintenance = &m
	return nil
}

func (s *SessionStores) ReadInfo(ctx context.Context, id identity.SessionID) (sessions.Info, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) (sessions.Info, error) {
		return s.readInfo(ctx, id)
	})
}
func (s *SessionStores) readInfo(ctx context.Context, id identity.SessionID) (sessions.Info, error) {
	var info sessions.Info
	if err := s.sessions.readOpening(ctx, id, &info); err != nil {
		return info, err
	}
	var err error
	if err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT count(*) FROM session_annotations WHERE session_id=?`, id).Scan(&info.AnnotationCount); err != nil {
		return info, err
	}
	info.Policy, err = s.modes.Policy(ctx, id)
	if err != nil {
		return info, err
	}
	info.Plan, err = s.plan.State(ctx, id)
	if err != nil {
		return info, err
	}
	current, err := s.goals.Get(ctx, id)
	if err != nil {
		return info, err
	}
	if stored, found := current.Goal(); found {
		info.Goal = new(stored.Clone())
	}
	return info, nil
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
		snapshot.Plan = planHead.Document()
		return nil
	})
	return snapshot, err
}

func (s *SessionStores) ReadHistoryIndex(ctx context.Context, id identity.SessionID, scope sessions.HistoryScope) (sessions.HistoryIndex, error) {
	var index sessions.HistoryIndex
	err := s.readSnapshot(ctx, func(ctx context.Context) error {
		var err error
		if index.Info, err = s.readInfo(ctx, id); err != nil {
			return err
		}
		if index.Runs, err = s.runs.ListRuns(ctx, id); err != nil {
			return err
		}
		if index.MessageCount, err = s.history.Count(ctx, id); err != nil {
			return err
		}
		if scope == sessions.FilesOnly {
			return nil
		}
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT i.run_id, i.item_id, i.origin,
    (SELECT count(*) FROM json_each(i.blocks) b WHERE b.value ->> 'kind' IN (?, ?))
    FROM session_inputs i WHERE i.session_id=? ORDER BY i.seq`, transcript.ImageContent, transcript.AttachmentContent, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var input sessions.IndexedInput
			if err := rows.Scan(&input.Root, &input.Item, &input.Origin, &input.Attachments); err != nil {
				return err
			}
			index.Inputs = append(index.Inputs, input)
		}
		return rows.Err()
	})
	return index, err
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
		info, err := s.readInfo(ctx, sessionID)
		if err != nil {
			return err
		}
		history.Inputs, err = s.listInputs(ctx, inputSelect, sessionID)
		if err != nil {
			return err
		}
		material = sessions.ForkMaterial{Info: info, HistorySnapshot: history, PlanBoundaries: boundaries}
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
	history, err := s.runs.History(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	toolResults, err := s.toolResults.List(ctx, sessionID)
	if err != nil {
		return sessions.HistorySnapshot{}, err
	}
	return sessions.HistorySnapshot{
		Session: ses, Messages: messages, Items: items, Runs: history, ToolResults: toolResults,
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
	parent, err := s.readInfo(ctx, fork.ParentID())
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
	if err := s.restoreInputs(ctx, snapshot.Session.ID(), snapshot.Inputs); err != nil {
		return sessions.CatalogEntry{}, err
	}
	if err := s.restoreTranscript(ctx, snapshot.Items, snapshot.ToolResults); err != nil {
		return sessions.CatalogEntry{}, err
	}
	return s.sessions.CatalogEntry(ctx, child.ID())
}

func (s *SessionStores) ApplyRollback(ctx context.Context, rollback sessions.RollbackPlan) error {
	ids, err := idList(rollback.DropRunIDs)
	if err != nil {
		return err
	}
	id := rollback.SessionID
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.replaceHistory(ctx, id, nil); err != nil {
			return err
		}
		if err := s.savePlanReplacement(ctx, id, rollback.PlanReplacement); err != nil {
			return err
		}
		if err := s.goals.Clear(ctx, id); err != nil {
			return err
		}
		if err := s.history.Truncate(ctx, id, rollback.KeepMessages); err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM runs WHERE session_id=? AND run_id IN (SELECT value FROM json_each(?))`, id, ids)
		if err != nil {
			return fmt.Errorf("persistence: delete rolled back runs: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != int64(len(rollback.DropRunIDs)) {
			return sessions.ErrHistoryChanged
		}
		return s.deleteChildRunStarts(ctx, id)
	})
}

func (s *SessionStores) ApplyRestore(ctx context.Context, restore sessions.RestorePlan) (sessions.Info, error) {
	sessionReplacement := restore.SessionReplacement()
	snapshot := restore.History()
	planReplacement := restore.PlanReplacement()
	return scopedValue(ctx, s.tx, func(ctx context.Context) (sessions.Info, error) {
		restoredSession := sessionReplacement.State()
		sessionID := restoredSession.ID()
		if err := s.requireAvailableResources(ctx, sessionID); err != nil {
			return sessions.Info{}, err
		}
		if err := s.checkRestoreBasis(ctx, sessionID, restore.Basis()); err != nil {
			return sessions.Info{}, err
		}
		if err := s.CheckIdentities(ctx, snapshot); err != nil {
			return sessions.Info{}, err
		}
		if err := s.prepareRestore(ctx, sessionReplacement, restore.Favorite()); err != nil {
			return sessions.Info{}, err
		}
		if err := s.restorePlanAndHistory(ctx, sessionID, snapshot.Messages, planReplacement); err != nil {
			return sessions.Info{}, err
		}
		if err := s.restoreRuns(ctx, snapshot.Runs); err != nil {
			return sessions.Info{}, err
		}
		if err := s.restoreInputs(ctx, snapshot.Session.ID(), snapshot.Inputs); err != nil {
			return sessions.Info{}, err
		}
		if err := s.restoreTranscript(ctx, snapshot.Items, snapshot.ToolResults); err != nil {
			return sessions.Info{}, err
		}
		if retirement, replaced := restore.Retirement(); replaced {
			if err := s.resourceRetirements.record(ctx, retirement); err != nil {
				return sessions.Info{}, err
			}
		}
		return s.readInfo(ctx, sessionID)
	})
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
	return s.history.Write(ctx, sessionID, messages...)
}

func (s *SessionStores) savePlanReplacement(ctx context.Context, sessionID identity.SessionID, replacement *plan.Replacement) error {
	if replacement == nil {
		return nil
	}
	return s.plan.Save(ctx, sessionID, *replacement)
}

func (s *SessionStores) restoreRuns(ctx context.Context, restored []sessions.HistoryRun) error {
	for _, restoring := range restored {
		if err := s.runs.Restore(ctx, restoring); err != nil {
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
		if err := s.sessions.Delete(ctx, sessionID); err != nil {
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
		return run.ErrSessionBusy
	}
	return nil
}

// Replacement retains the Session and its Plan revision until the new Plan is committed.
func (s *SessionStores) prepareRestore(ctx context.Context, replacement session.Replacement, favorite bool) error {
	if _, replacing := replacement.Expected(); !replacing {
		return s.sessions.insert(ctx, replacement.State(), favorite)
	}
	if err := s.sessions.Save(ctx, replacement); err != nil {
		return err
	}
	sessionID := replacement.State().ID()
	if _, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM staged_content WHERE session_id=?`, sessionID.String()); err != nil {
		return err
	}
	prior, _ := replacement.Expected()
	defaults := replacement.State().Defaults()
	defaults.Version = prior.Defaults().Version
	if _, err := s.sessions.SetDefaults(ctx, sessionID, defaults); err != nil {
		return err
	}
	if err := s.replaceHistory(ctx, sessionID, new(favorite)); err != nil {
		return err
	}
	if err := s.history.Clear(ctx, sessionID); err != nil {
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
	if _, err := s.modes.ClearPlanMode(ctx, sessionID); err != nil {
		return err
	}
	if err := s.goals.Clear(ctx, sessionID); err != nil {
		return err
	}
	return s.deleteChildRunStarts(ctx, sessionID)
}

func (s *SessionStores) ApplyTerminal(ctx context.Context, terminal sessions.TerminalPlan) error {
	root, _ := terminal.RootRun()
	items := terminal.Items()
	messages := terminal.Messages()
	return s.tx(ctx, func(ctx context.Context) error {
		for _, item := range items {
			if err := s.transcript.ReplaceItem(ctx, item); err != nil {
				return err
			}
		}
		if len(messages) != 0 {
			if err := s.history.Write(ctx, root.SessionID(), messages...); err != nil {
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
		for _, replacement := range terminal.Runs() {
			if err := s.runs.Terminalize(ctx, replacement); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SessionStores) restoreTranscript(ctx context.Context, items []transcript.Item, bodies []transcript.ToolResultBlob) error {
	byID := make(map[transcript.ToolResultID]*transcript.ToolResultBlob, len(bodies))
	for index := range bodies {
		byID[bodies[index].ID] = &bodies[index]
	}
	for _, item := range items {
		var body *transcript.ToolResultBlob
		if ref, ok := item.ToolResultRef(); ok {
			body = byID[ref.ID]
		}
		if err := s.transcript.insertItem(ctx, item); err != nil {
			return err
		}
		if err := s.transcript.writeToolResult(ctx, item, body); err != nil {
			return err
		}
	}
	return nil
}

func (s *SessionStores) clearParkedRunState(
	ctx context.Context,
	root run.Run,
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
		return fmt.Errorf("persistence: delete child run start reservations for session %q: %w", sessionID, err)
	}
	return nil
}
