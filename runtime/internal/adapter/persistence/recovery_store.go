package persistence

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

// A recovery commit applies all of its repairs in one transaction, so a crash
// during startup recovery leaves every repair or none.
type RecoveryStore struct {
	sessions   *SessionStore
	runs       *RunStore
	interrupts *InterruptStore
	transcript *TranscriptStore
	messages   *ConversationStore
	runs.CheckpointReader
	toolInvocations *ToolInvocationStore
	tx              Transactor
}

func (b *Bundle) Recovery() *RecoveryStore {
	return &RecoveryStore{
		sessions:         b.Sessions,
		runs:             b.Runs,
		interrupts:       b.Interrupts,
		transcript:       b.Transcript,
		messages:         b.Conversations,
		CheckpointReader: b.ExecutorCheckpoints,
		toolInvocations:  b.ToolInvocations,
		tx:               b.Transactor,
	}
}

func (s *RecoveryStore) SessionByID(ctx context.Context, sessionID identity.SessionID) (session.Session, error) {
	return s.sessions.Get(ctx, sessionID)
}

func (s *RecoveryStore) Pending(ctx context.Context, rootID identity.RunID) (runs.Pending, bool, error) {
	return s.interrupts.Get(ctx, rootID)
}

func (s *RecoveryStore) ListOpenToolInvocations(ctx context.Context, id identity.SessionID) ([]runs.OwnedToolAttempt, error) {
	return s.toolInvocations.ListOpenToolInvocations(ctx, id)
}

func (s *RecoveryStore) OpenItems(ctx context.Context, sessionID identity.SessionID) ([]transcript.Item, error) {
	return s.transcript.listMatching(ctx, activeRunItems+` AND json_extract(h.payload,'$.status')=?`, sessionID, transcript.ItemRunning)
}

func (s *RecoveryStore) LatestItemTime(ctx context.Context, id identity.SessionID) (time.Time, error) {
	const query = `SELECT MAX(` + settledAtSQL + `) FROM history_items h WHERE ` + activeRunItems
	db := s.transcript.db
	return scopedValue(ctx, db.read, func(ctx context.Context) (time.Time, error) {
		var latest *int64
		if err := db.connection(ctx).QueryRowContext(ctx, query, id).Scan(&latest); err != nil {
			return time.Time{}, fmt.Errorf("persistence: read latest item time: %w", err)
		}
		if latest == nil {
			return time.Time{}, nil
		}
		return time.Unix(0, *latest).UTC(), nil
	})
}

func (s *RecoveryStore) UnpublishedToolResults(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]chat.ToolResult, error) {
	return s.runs.UnpublishedToolResults(ctx, sessionID, runID)
}

func (s *RecoveryStore) ConversationHead(ctx context.Context, sessionID identity.SessionID) (chat.Message, int, error) {
	return scopedPair(ctx, s.messages.db.read, func(ctx context.Context) (chat.Message, int, error) {
		count, err := s.messages.Count(ctx, sessionID)
		if err != nil || count == 0 {
			return chat.Message{}, 0, err
		}
		newest, _, err := s.messages.Last(ctx, sessionID)
		return newest, count, err
	})
}

func (s *RecoveryStore) CommitRecovery(ctx context.Context, commit runs.RecoveryCommit) error {
	return s.tx(ctx, func(ctx context.Context) error {
		for attempt := range commit.ToolAttempts() {
			ended := runs.ToolInvocationCommit{ToolAttempt: attempt.ToolAttempt}
			if err := s.toolInvocations.RecordToolInvocation(ctx, attempt.SessionID, attempt.RunID, ended); err != nil {
				return fmt.Errorf("persistence: mark tool invocation %q incomplete: %w", attempt.CallID, err)
			}
		}
		for tree := range commit.LostTrees() {
			if err := s.writeTermination(ctx, tree); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *RecoveryStore) CommitParkedTermination(ctx context.Context, tree runs.TreeTermination) error {
	return s.tx(ctx, func(ctx context.Context) error {
		return s.writeTermination(ctx, tree)
	})
}

func (s *RecoveryStore) writeTermination(ctx context.Context, tree runs.TreeTermination) error {
	if err := s.closeRecoveryConversation(ctx, tree); err != nil {
		return err
	}
	for replacement := range tree.ItemReplacements() {
		if err := s.transcript.ReplaceItem(ctx, replacement); err != nil {
			return fmt.Errorf("persistence: replace transcript item %q: %w", replacement.Expected().ID(), err)
		}
	}
	for replacement := range tree.RunReplacements() {
		if err := s.runs.Terminalize(ctx, replacement); err != nil {
			return fmt.Errorf("persistence: end run %q: %w", replacement.State().ID(), err)
		}
	}
	// An abandoned log can contain a continuation with no valid executor.
	// A live writer losing its fence must never erase the successor's head.
	root := tree.Root()
	if _, lost := root.Loss(); lost {
		if _, err := s.runs.db.connection(ctx).ExecContext(ctx, `DELETE FROM execution_log WHERE run_id=?`, root.ID()); err != nil {
			return fmt.Errorf("persistence: discard abandoned execution for run %q: %w", root.ID(), err)
		}
	}
	return nil
}

func (s *RecoveryStore) closeRecoveryConversation(ctx context.Context, tree runs.TreeTermination) error {
	root := tree.Root()
	expectedCount, messages := tree.ConversationClosure()
	count, err := s.messages.Count(ctx, root.SessionID())
	if err != nil {
		return fmt.Errorf("persistence: count conversation for root run %q: %w", root.ID(), err)
	}
	if count != expectedCount {
		return fmt.Errorf("persistence: conversation for root run %q moved from %d to %d messages", root.ID(), expectedCount, count)
	}
	if err := s.messages.Write(ctx, root.SessionID(), messages...); err != nil {
		return fmt.Errorf("persistence: close conversation for root run %q: %w", root.ID(), err)
	}
	return nil
}

var _ runs.RecoveryStore = (*RecoveryStore)(nil)
