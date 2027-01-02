package segment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/scope/core/chat"
)

func (e *Effects) CommitOpening(ctx context.Context, opening runs.OpeningCommit) error {
	err := e.tx(ctx, func(ctx context.Context) error {
		return e.commitOpening(ctx, opening)
	})
	if err == nil {
		return nil
	}
	root := opening.Root()
	settled, settleErr := e.reconcileRunCommit(ctx, root.SessionID(), root.ID(), root.ActiveSegmentID(), opening.CommitID())
	if settled {
		return nil
	}
	return errors.Join(err, settleErr)
}

func (e *Effects) commitOpening(ctx context.Context, opening runs.OpeningCommit) error {
	root := opening.Root()
	admission, admitting := opening.Admission()
	if admitting {
		if err := e.admitOpening(ctx, admission); err != nil {
			return err
		}
	} else if resume, ok := opening.Resume(); ok {
		if err := e.acceptResumeAnswers(ctx, resume); err != nil {
			return err
		}
		if err := e.runState.ResumeTree(ctx, resume.Tree); err != nil {
			return err
		}
	}
	if input, ok := opening.UserInput(); ok {
		if err := e.transcript.AppendItem(ctx, input); err != nil {
			return err
		}
	}
	if message := admission.Message; message != nil {
		if err := e.appendConversation(ctx, root.SessionID(), []chat.Message{*message}); err != nil {
			return err
		}
	}
	if acceptance, present := opening.CommandAcceptance(); present {
		if err := e.commandAcceptances.Save(ctx, acceptance); err != nil {
			return fmt.Errorf("segment: record command acceptance: %w", err)
		}
	}
	if err := e.runState.RecordRunCommit(ctx, root.SessionID(), root.ID(), root.ActiveSegmentID(), opening.CommitID()); err != nil {
		return fmt.Errorf("segment: record opening commit receipt: %w", err)
	}
	return nil
}

func (e *Effects) admitOpening(ctx context.Context, opening runs.AdmissionCommit) error {
	// The Run row references its Session, so a created Session is inserted first.
	if initial := opening.InitialSession; initial != nil {
		if err := e.sessions.Insert(ctx, *initial); err != nil {
			return fmt.Errorf("segment: persist opening initial session: %w", err)
		}
	} else {
		if err := e.sessions.CheckOpening(ctx, opening.Admission.State().SessionID(), opening.Basis); err != nil {
			return err
		}
	}
	if err := e.runState.Admit(ctx, opening.Admission); err != nil {
		return err
	}
	if actor := opening.Actor; actor != nil {
		if err := e.actorAuthority.Admit(ctx, *actor); err != nil {
			return err
		}
		if source, captured := actor.Background(); captured {
			if err := e.runState.RecordProjectBackground(ctx, opening.Admission.State(), source); err != nil {
				return err
			}
		}
	}
	return nil
}

// A tree interruption must use CommitTreeBarrier so no individual Run can publish
// a partial barrier.
func (e *Effects) CommitEvent(ctx context.Context, commit runs.EventCommit) error {
	err := e.runCheckpointTx(ctx, commit.CommitID.String(), commit.ExecutionContext, func(ctx context.Context) error {
		if err := e.applyCommit(ctx, commit); err != nil {
			return err
		}
		if commit.ExecutionContext != nil {
			if err := e.executorCheckpoints.SaveCheckpoint(ctx, *commit.ExecutionContext); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, framehost.ErrRecoveryRequired) {
		return err
	}
	if err != nil {
		settled, settleErr := e.reconcileEventCommit(ctx, commit)
		if settled {
			e.invalidateCompactedContext(commit)
			return nil
		}
		if settleErr != nil {
			err = errors.Join(err, settleErr)
		}
		return err
	}
	e.invalidateCompactedContext(commit)
	return nil
}

func (e *Effects) invalidateCompactedContext(commit runs.EventCommit) {
	for _, write := range commit.Items {
		if write.Item().Kind() == transcript.Compaction {
			e.contextState.ForgetSessionContext(commit.SessionID)
			return
		}
	}
}

const runCommitReconciliationTimeout = 5 * time.Second

// SQLite can report an error after COMMIT crossed its durable boundary, so the
// exact marker decides the outcome; blindly retrying model/tool transitions is
// unsafe.
func (e *Effects) reconcileEventCommit(
	ctx context.Context,
	commit runs.EventCommit,
) (bool, error) {
	if receipt, ok := commit.ResultReceipt(); ok {
		reconcileCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), runCommitReconciliationTimeout)
		defer cancel()
		return e.runState.ResultPublicationCommitted(reconcileCtx, commit.SessionID, commit.RunID, commit.SegmentID, receipt)
	}

	return e.reconcileRunCommit(
		ctx, commit.SessionID, commit.RunID, commit.SegmentID, commit.CommitID,
	)
}

func (e *Effects) reconcileRunCommit(
	ctx context.Context,
	sessionID identity.SessionID,
	runID identity.RunID,
	segmentID identity.SegmentID,
	commitID runs.CommitID,
) (bool, error) {
	reconcileCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		runCommitReconciliationTimeout,
	)
	defer cancel()
	settled, err := e.runState.RunCommitCommitted(
		reconcileCtx, sessionID, runID, segmentID, commitID,
	)
	if err != nil {
		return false, fmt.Errorf("segment: reconcile run commit: %w", err)
	}
	return settled, nil
}

func (e *Effects) CommitTreeBarrier(ctx context.Context, barrier runs.TreeBarrierCommit) error {
	root := barrier.Events.Root()
	err := e.runCheckpointTx(ctx, root.CommitID.String(), &barrier.Checkpoint, func(ctx context.Context) error {
		if err := e.executorCheckpoints.SaveCheckpoint(ctx, barrier.Checkpoint); err != nil {
			return fmt.Errorf("segment: persist tree barrier executor checkpoint: %w", err)
		}
		if err := e.acceptedContinuations.Delete(ctx, root.RunID); err != nil {
			return err
		}
		if err := e.openInterrupt(ctx, barrier.Pending); err != nil {
			return err
		}
		if err := e.applyEvents(ctx, barrier.Events); err != nil {
			return err
		}
		// A checkpoint is indivisible. Validate the complete projection in
		// the writing transaction before the tree can become visibly parked.
		return e.checkRequests(ctx, root.SessionID, root.RunID)
	})
	return e.reconcileBoundary(ctx, root, err)
}

func (e *Effects) CommitTreeEnd(ctx context.Context, events runs.TreeBoundary) error {
	err := e.tx(ctx, func(ctx context.Context) error {
		return e.applyEvents(ctx, events)
	})
	return e.reconcileBoundary(ctx, events.Root(), err)
}

func (e *Effects) reconcileBoundary(ctx context.Context, root runs.EventCommit, err error) error {
	if err == nil || errors.Is(err, framehost.ErrRecoveryRequired) {
		return err
	}
	settled, settleErr := e.reconcileRunCommit(ctx, root.SessionID, root.RunID, root.SegmentID, root.CommitID)
	if settled {
		return nil
	}
	return errors.Join(err, settleErr)
}

func (e *Effects) acceptResumeAnswers(ctx context.Context, resume runs.ResumeCommit) error {
	acceptance := resume.Answers
	if err := e.interrupts.Accept(ctx, acceptance); err != nil {
		return fmt.Errorf("segment: accept interrupt set: %w", err)
	}
	for _, replacement := range acceptance.ItemReplacements() {
		if err := e.itemReplacer.ReplaceItem(ctx, replacement); err != nil {
			return fmt.Errorf("segment: record answered interrupt %q: %w", replacement.Expected().ID(), err)
		}
	}
	if err := e.rememberedRules.Remember(ctx, acceptance.RememberedRules()); err != nil {
		return fmt.Errorf("segment: persist remembered approval decisions: %w", err)
	}
	accepted := resume.Continuation
	if err := e.acceptedContinuations.Put(ctx, accepted); err != nil {
		return fmt.Errorf("segment: persist accepted continuation %q: %w", accepted.RootRunID(), err)
	}
	return nil
}

func (e *Effects) runCheckpointTx(ctx context.Context, checkpointID string, checkpoint *runs.ExecutorCheckpoint, fn func(context.Context) error) error {
	if checkpoint == nil || len(checkpoint.Plugins) == 0 {
		return e.tx(ctx, fn)
	}
	return e.pluginBindings(ctx, checkpointID, checkpoint.Clone(), fn)
}

func (e *Effects) openInterrupt(ctx context.Context, p runs.Pending) error {
	if err := e.interrupts.Open(ctx, p); err != nil {
		return fmt.Errorf("segment: persist interrupt: %w", err)
	}
	return nil
}
