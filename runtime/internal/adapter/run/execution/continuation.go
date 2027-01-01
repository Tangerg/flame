package execution

import (
	"context"
	"fmt"
	"slices"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// Called only after the fresh Segment opening commits, so accepting the Signal
// cannot start work ahead of the durable lifecycle boundary.
func (i *InteractionExecutor) BeginContinuation(
	ctx context.Context,
	ref runs.ExecutorRef,
	answers []runs.InterruptAnswer,
	input *runs.ResumeInput,
) error {
	session, err := i.session(ref)
	if err != nil {
		return err
	}
	restore, err := session.beginContinuation()
	if err != nil {
		return err
	}
	planned, err := session.prepareContinuationRelease(ctx, answers)
	if err != nil {
		return err
	}
	if restore {
		if err := session.recoverInputHandoff(ctx); err != nil {
			return err
		}
	}
	if input != nil {
		if err := session.queueResumeInput(ctx, *input); err != nil {
			return err
		}
	}
	if err := session.deliverContinuationAnswers(ctx, planned); err != nil {
		return err
	}
	if err := session.resumeTree(ctx); err != nil {
		return err
	}
	session.releaseContinuation()
	if restore {
		session.startWorkers()
	}
	return nil
}

func (i *interactionSession) prepareContinuationRelease(
	ctx context.Context,
	answers []runs.InterruptAnswer,
) ([]continuationAnswer, error) {
	i.state.mu.Lock()
	checkpoint := i.state.waitingCheckpoint.Clone()
	i.state.mu.Unlock()
	checkpointState, err := decodeExecutorCheckpoint(checkpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: decode staged interaction checkpoint: %w", runs.ErrExecutorStateLost, err)
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return nil, err
	}
	i.state.mu.Lock()
	retired := checkpointState.handoff.retired(i.state.bindings.members)
	i.state.mu.Unlock()
	return planContinuationRelease(checkpointState.handoff, inspection, retired, answers)
}

type continuationAnswer struct {
	target  scoperun.WaitID
	payload scoperun.Payload
	pending bool
}

func planContinuationRelease(cut interactionHandoff, inspection scoperun.TreeInspection, retired retiredSubtrees, answers []runs.InterruptAnswer) ([]continuationAnswer, error) {
	if err := acceptedReleaseBoundary(cut, inspection, retired); err != nil {
		return nil, err
	}
	waits, err := cut.continuationWaits(inspection, retired)
	if err != nil {
		return nil, err
	}
	if len(answers) != len(waits) {
		return nil, fmt.Errorf("%w: answer set does not cover the accepted inputs", runs.ErrExecutorStateLost)
	}
	plans := make([]continuationAnswer, 0, len(answers))
	for _, answer := range answers {
		wait, found := waits[answer.WaitID]
		if !found || interactionMember(answer.WaitID.Process) != answer.MemberID {
			return nil, fmt.Errorf("%w: answer does not address one accepted input", runs.ErrExecutorStateLost)
		}
		delete(waits, answer.WaitID)
		payload, err := runinput.EncodeResolution(answer.Resolution)
		if err != nil {
			return nil, err
		}
		if wait.Valid() {
			if original := answer.Approval; original != nil {
				captured, err := runinput.DecodePrompt(wait.Question.JSON())
				if err != nil {
					return nil, fmt.Errorf("%w: approval prompt: %w", runs.ErrExecutorStateLost, err)
				}
				if approval, ok := captured.(runs.ApprovalPrompt); !ok || approval != *original {
					return nil, fmt.Errorf("%w: approval differs from its captured tool invocation", runs.ErrExecutorStateLost)
				}
			}
			payload, err = wait.AdmitAnswer(payload)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", runs.ErrInvalidInterruptResponse, err)
			}
		}
		plans = append(plans, continuationAnswer{target: answer.WaitID, payload: payload, pending: wait.Valid()})
	}
	return plans, nil
}

// A wait already answered before a crash still needs its receipt checked.
// Keep its ID even when the tree no longer asks the question.
func (cut interactionHandoff) continuationWaits(inspection scoperun.TreeInspection, retired retiredSubtrees) (map[scoperun.WaitID]scoperun.Wait, error) {
	waits := make(map[scoperun.WaitID]scoperun.Wait, len(cut.inputs))
	for _, id := range cut.inputs {
		if !retired.contains(id.Process) {
			waits[id] = scoperun.Wait{}
		}
	}
	held := treeHeld(inspection)
	for _, process := range inspection.Processes {
		if retired.contains(process.ID) {
			continue
		}
		for _, wait := range process.Waits {
			id := wait.Key.ID(process.ID)
			if _, found := waits[id]; !found {
				return nil, fmt.Errorf("%w: current input differs from its accepted target", runs.ErrExecutorStateLost)
			}
			if !held {
				return nil, fmt.Errorf("%w: release started with unanswered inputs", runs.ErrExecutorStateLost)
			}
			waits[id] = wait
		}
	}
	return waits, nil
}

func (i *interactionSession) deliverContinuationAnswers(
	ctx context.Context,
	answers []continuationAnswer,
) error {
	root := i.state.processHandle()
	if root == nil {
		return runs.ErrExecutorNotLive
	}
	deliveryContext := runExecutionContext(ctx, i.start)
	slices.SortFunc(answers, func(a, b continuationAnswer) int {
		return compareWaits(a.target, b.target)
	})
	for _, answer := range answers {
		// Scope retains the Wait's answer receipt across writer recovery and log compaction.
		if err := root.Answer(deliveryContext, answer.target, answer.payload); err != nil {
			return fmt.Errorf("execution: answer interaction wait %s: %w", answer.target, err)
		}
	}
	return nil
}

func (i *InteractionExecutor) SubmitSteer(
	ctx context.Context,
	ref runs.ExecutorRef,
	prepared runs.PreparedSteer,
) (identity.ItemID, error) {
	session, err := i.session(ref)
	if err != nil {
		return identity.ItemID{}, err
	}
	return session.submitSteer(ctx, prepared)
}
