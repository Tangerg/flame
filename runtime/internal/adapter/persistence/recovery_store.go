package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

// A recovery commit applies all of its repairs in one transaction, so a crash
// during startup recovery leaves every repair or none.
type RecoveryStore struct {
	sessions            *SessionStore
	runs                *RunStore
	interrupts          *InterruptStore
	transcript          *TranscriptStore
	messages            *ConversationStore
	executorCheckpoints *ExecutorCheckpointStore
	toolInvocations     *ToolInvocationStore
	childRunStarts      *ChildRunStartReservationStore
	tx                  Transactor
}

func (b *Bundle) Recovery() *RecoveryStore {
	return &RecoveryStore{
		sessions:            b.Sessions,
		runs:                b.Runs,
		interrupts:          b.Interrupts,
		transcript:          b.Transcript,
		messages:            b.Conversations,
		executorCheckpoints: b.ExecutorCheckpoints,
		toolInvocations:     b.ToolInvocations,
		childRunStarts:      b.ChildRunStarts,
		tx:                  b.Transactor,
	}
}

func (s *RecoveryStore) SessionByID(ctx context.Context, sessionID identity.SessionID) (session.Session, error) {
	return s.sessions.Get(ctx, sessionID)
}

func (s *RecoveryStore) RecoveryTree(ctx context.Context, runID identity.RunID) ([]run.Run, error) {
	return s.runs.readTree(ctx, runID, withoutAcceptedContinuation)
}

func (s *RecoveryStore) ListPendingInterrupts(ctx context.Context) ([]runs.Pending, error) {
	return s.interrupts.ListOpen(ctx)
}

func (s *RecoveryStore) ListOpenToolInvocations(ctx context.Context) ([]runs.OwnedToolAttempt, error) {
	return s.toolInvocations.ListOpenToolInvocations(ctx)
}

func (s *RecoveryStore) ListTranscript(ctx context.Context, sessionID identity.SessionID) ([]transcript.Item, error) {
	return s.transcript.List(ctx, sessionID)
}

func (s *RecoveryStore) UnpublishedToolResults(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]chat.ToolResult, error) {
	return s.runs.UnpublishedToolResults(ctx, sessionID, runID)
}

func (s *RecoveryStore) ReadMessages(ctx context.Context, sessionID identity.SessionID) ([]chat.Message, error) {
	return s.messages.Read(ctx, sessionID)
}

func (s *RecoveryStore) LoadExecutorCheckpoint(
	ctx context.Context,
	rootMemberID string,
) (runs.ExecutorCheckpoint, error) {
	return s.executorCheckpoints.LoadCheckpoint(ctx, rootMemberID)
}

func (s *RecoveryStore) CommitRecovery(ctx context.Context, commit runs.RecoveryCommit) error {
	return s.tx(ctx, func(ctx context.Context) error { return s.applyRecovery(ctx, commit) })
}

func (s *RecoveryStore) applyRecovery(ctx context.Context, commit runs.RecoveryCommit) error {
	if err := s.markToolInvocationsIncomplete(ctx, commit); err != nil {
		return err
	}
	for tree := range commit.LostTrees() {
		if err := s.recoverLostTree(ctx, tree); err != nil {
			return err
		}
	}
	return s.deleteChildRunStartReservations(ctx, commit)
}

func (s *RecoveryStore) markToolInvocationsIncomplete(ctx context.Context, commit runs.RecoveryCommit) error {
	for _, attempt := range commit.ToolAttempts() {
		ended := runs.ToolInvocationCommit{ToolAttempt: attempt.ToolAttempt}
		if err := s.toolInvocations.RecordToolInvocation(ctx, attempt.SessionID, attempt.RunID, ended); err != nil {
			return fmt.Errorf("persistence: mark tool invocation %q incomplete: %w", attempt.CallID, err)
		}
	}
	return nil
}

func (s *RecoveryStore) recoverLostTree(ctx context.Context, tree runs.LostTreeRecovery) error {
	root := tree.Root()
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
			return fmt.Errorf("persistence: recover lost run %q: %w", replacement.State().ID(), err)
		}
	}
	if err := s.interrupts.Delete(ctx, root.ID()); err != nil {
		return fmt.Errorf("persistence: delete interrupt for root run %q: %w", root.ID(), err)
	}
	if err := s.executorCheckpoints.DeleteSessionCheckpoints(ctx, root.SessionID()); err != nil {
		return fmt.Errorf("persistence: delete executor checkpoints for session %q: %w", root.SessionID(), err)
	}
	return nil
}

func (s *RecoveryStore) closeRecoveryConversation(ctx context.Context, tree runs.LostTreeRecovery) error {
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

func (s *RecoveryStore) deleteChildRunStartReservations(ctx context.Context, commit runs.RecoveryCommit) error {
	for sessionID := range commit.RecoveredSessionIDs() {
		if err := s.childRunStarts.DeleteSession(ctx, sessionID); err != nil {
			return fmt.Errorf(
				"persistence: delete child run start reservations for session %q: %w",
				sessionID,
				err,
			)
		}
	}
	return nil
}

var _ runs.RecoveryStore = (*RecoveryStore)(nil)
