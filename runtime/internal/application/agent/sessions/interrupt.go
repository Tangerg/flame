package sessions

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// The caller holds Session admission from the Pending read through publication.
func (c *Coordinator) CommitParkedTermination(
	ctx context.Context,
	sessionID identity.SessionID,
	pending runs.Pending,
	finishedAt time.Time,
	ending run.Ending,
) error {
	snapshot, err := c.snapshots.ReadSnapshot(ctx, sessionID)
	if err != nil {
		return err
	}
	messages, err := runs.TerminalConversation(ctx, c.runs, sessionID, pending.Root().RunID, snapshot.Messages, ending, nil)
	if err != nil {
		return err
	}
	plan, err := (parkedRunTerminalization{
		sessionID: sessionID, finishedAt: finishedAt,
		ending: ending, pending: pending, snapshot: snapshot,
		conversationMessages: messages,
	}).build()
	if err != nil {
		return err
	}
	if err := c.writes.ApplyTerminal(ctx, plan); err != nil {
		return err
	}
	terminalRuns := plan.Runs()
	runIDs := make([]identity.RunID, len(terminalRuns))
	for index, replacement := range terminalRuns {
		runIDs[index] = replacement.State().ID()
	}
	notices := []invalidation.Notice{
		invalidation.InSession(invalidation.Runs, sessionID, runIDs...),
		invalidation.InSession(invalidation.Interrupts, sessionID, pending.Root().RunID),
		invalidation.InSession(invalidation.Sessions, sessionID),
	}
	if rootRun, _ := plan.RootRun(); !rootRun.GoalIncarnationID().IsZero() {
		notices = append(notices, invalidation.InSession(invalidation.Goals, sessionID))
	}
	c.invalidations.Notify(notices...)
	return nil
}
