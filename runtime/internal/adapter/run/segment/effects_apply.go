package segment

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
)

func (e *Effects) applyCommit(ctx context.Context, commit runs.EventCommit) error {
	if receipt, ok := commit.ResultReceipt(); ok {
		applied, err := e.runState.ResultPublicationCommitted(ctx, commit.SessionID, commit.RunID, commit.SegmentID, receipt)
		if err != nil || applied {
			return err
		}
	} else if err := e.runState.RequireActiveSegment(ctx, commit.SessionID, commit.RunID, commit.SegmentID); err != nil {
		return fmt.Errorf("segment: require active event Segment: %w", err)
	}
	// A published result names the response it answers, so it is recorded while
	// that response is still the newest message.
	for _, apply := range []func(context.Context, runs.EventCommit) error{
		e.applyCompaction,
		e.applyItems,
		e.applyToolInvocations,
		e.applyConversation,
		e.closeToolRound,
		e.applyModelInvocations,
		e.applyRun,
		recordChildCancellation,
		e.recordRunCommit,
	} {
		if err := apply(ctx, commit); err != nil {
			return err
		}
	}
	return nil
}

// closeToolRound answers the newest response with the result that settles its
// last call, or with what its root Run leaves behind.
func (e *Effects) closeToolRound(ctx context.Context, commit runs.EventCommit) error {
	_, published := commit.ResultReceipt()
	ends := commit.EndsRun() && commit.Run.Lineage().IsRoot()
	if !published && !ends {
		return nil
	}
	newest, found, err := e.conversation.Last(ctx, commit.SessionID)
	if err != nil {
		return fmt.Errorf("segment: read the newest message: %w", err)
	}
	if !found {
		return nil
	}
	var closure []chat.Message
	if ends {
		ending, _ := commit.Run.Ending()
		closure, err = runs.TerminalConversation(ctx, e.runState, commit.SessionID, commit.RunID, []chat.Message{newest}, ending)
	} else {
		closure, err = runs.SettledToolRound(ctx, e.runState, commit.SessionID, commit.RunID, []chat.Message{newest})
	}
	if err != nil {
		return err
	}
	return e.appendConversation(ctx, commit.SessionID, closure)
}

func (e *Effects) applyCompaction(ctx context.Context, commit runs.EventCommit) error {
	if commit.Compaction == nil {
		return nil
	}
	return e.compactions.ApplyCompaction(ctx, *commit.Compaction)
}

func (e *Effects) applyItems(ctx context.Context, commit runs.EventCommit) error {
	for _, write := range commit.Items {
		if err := e.writeItem(ctx, write); err != nil {
			return err
		}
	}
	return nil
}

func (e *Effects) applyConversation(ctx context.Context, commit runs.EventCommit) error {
	return e.appendConversation(ctx, commit.SessionID, commit.ConversationMessages)
}

func (e *Effects) appendConversation(ctx context.Context, sessionID identity.SessionID, messages []chat.Message) error {
	if len(messages) == 0 {
		return nil
	}
	if err := e.conversation.Write(ctx, sessionID, messages...); err != nil {
		return fmt.Errorf("segment: append conversation messages: %w", err)
	}
	return nil
}

func recordChildCancellation(ctx context.Context, commit runs.EventCommit) error {
	if err := commit.RecordChildCancellation(ctx); err != nil {
		return fmt.Errorf("segment: record confirmed active child cancellation: %w", err)
	}
	return nil
}

func (e *Effects) recordRunCommit(ctx context.Context, commit runs.EventCommit) error {
	if commit.CommitID.IsZero() || commit.Run != nil {
		return nil
	}
	if err := e.runState.RecordRunCommit(ctx, commit.SessionID, commit.RunID, commit.SegmentID, commit.CommitID); err != nil {
		return fmt.Errorf("segment: record event commit receipt: %w", err)
	}
	return nil
}

func (e *Effects) applyModelInvocations(ctx context.Context, commit runs.EventCommit) error {
	for _, invocation := range commit.ModelInvocations {
		if err := e.modelInvocations.RecordModelInvocation(ctx, commit.SessionID, commit.RunID, invocation); err != nil {
			return fmt.Errorf("segment: record model invocation %q: %w", invocation.CallID, err)
		}
	}
	return nil
}

func (e *Effects) applyToolInvocations(ctx context.Context, commit runs.EventCommit) error {
	for _, invocation := range commit.ToolInvocations {
		if err := e.toolInvocations.RecordToolInvocation(ctx, commit.SessionID, commit.RunID, invocation); err != nil {
			return fmt.Errorf("segment: record Tool invocation %q: %w", invocation.CallID, err)
		}
	}
	return nil
}

func (e *Effects) writeItem(ctx context.Context, write runs.ItemWrite) error {
	if settlement, ok := write.Settlement(); ok {
		return e.transcript.SettleItem(ctx, settlement)
	}
	return e.transcript.AppendItem(ctx, write.Item())
}

func (e *Effects) applyRun(ctx context.Context, commit runs.EventCommit) error {
	if commit.Run == nil {
		return nil
	}
	switch commit.Run.State() {
	case run.Running:
		if err := e.runState.UpdateProgress(ctx, *commit.Run, commit.CommitID); err != nil {
			return fmt.Errorf("segment: update Run progress: %w", err)
		}
		return nil
	case run.Waiting:
		return e.runState.Suspend(ctx, *commit.Run, commit.SegmentID, commit.CommitID)
	case run.Finished:
		return e.terminalize(ctx, commit)
	default:
		return fmt.Errorf("segment: unknown Run state %q", commit.Run.State())
	}
}

func (e *Effects) terminalize(ctx context.Context, commit runs.EventCommit) error {
	finished, err := e.finishedRun(ctx, *commit.Run)
	if err != nil {
		return err
	}
	if err := e.runState.TerminalizeEvent(ctx, finished, commit.SegmentID, commit.CommitID, commit.WinningCancellationKey()); err != nil {
		return err
	}
	if err := commit.RecordRootCancellation(ctx, finished); err != nil {
		return fmt.Errorf("segment: record confirmed root cancellation: %w", err)
	}
	if finished.Lineage().IsChild() {
		return nil
	}
	if ending, ok := finished.Ending(); ok && ending.Outcome() == runoutcome.Completed {
		if err := e.captureMaintenance(ctx, finished.SessionID(), finished.ID()); err != nil {
			return fmt.Errorf("segment: capture completed Run maintenance: %w", err)
		}
	}
	if err := e.acceptedContinuations.Delete(ctx, finished.ID()); err != nil {
		return err
	}
	if commit.ObsoleteCheckpointRootID == "" {
		return nil
	}
	if err := e.executorCheckpoints.DeleteCheckpoints(ctx, commit.SessionID, []string{commit.ObsoleteCheckpointRootID}); err != nil {
		return fmt.Errorf("segment: delete terminal executor checkpoint %q: %w", commit.ObsoleteCheckpointRootID, err)
	}
	if err := e.interrupts.Delete(ctx, commit.RunID); err != nil {
		return fmt.Errorf("segment: delete terminal interrupt for root Run %q: %w", commit.RunID, err)
	}
	if err := e.childRunStarts.DeleteSession(ctx, commit.SessionID); err != nil {
		return fmt.Errorf("segment: delete terminal child Run start reservations: %w", err)
	}
	return nil
}

func (e *Effects) finishedRun(ctx context.Context, record run.Run) (run.Run, error) {
	mark, needed, err := e.terminalMessageMark(ctx, record)
	if err != nil || !needed {
		return record, err
	}
	finalized, err := record.WithMessageMark(mark)
	if err != nil {
		return run.Run{}, fmt.Errorf("segment: apply terminal message watermark: %w", err)
	}
	return finalized, nil
}

func (e *Effects) terminalMessageMark(ctx context.Context, record run.Run) (int, bool, error) {
	if _, known := record.MessageMark().Count(); !record.Lineage().IsRoot() || known {
		return 0, false, nil
	}
	mark, err := e.conversation.Count(ctx, record.SessionID())
	if err != nil {
		return 0, false, fmt.Errorf("segment: resolve terminal message watermark: %w", err)
	}
	return mark, true, nil
}
