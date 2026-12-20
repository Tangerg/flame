package execution

import (
	"context"
	"fmt"
	"slices"
	"strings"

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
	release, err := session.prepareContinuationRelease(ctx, answers)
	if err != nil {
		return err
	}
	session.segmentClock.start()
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
	if err := session.deliverContinuationAnswers(ctx, release.answers); err != nil {
		return err
	}
	if len(release.paused) > 0 {
		if err := session.resumePausedProcesses(ctx, release.paused); err != nil {
			return err
		}
	}
	session.releaseContinuation()
	if restore {
		session.startWorkers()
	}
	return nil
}

type continuationRelease struct {
	paused  []scoperun.ProcessID
	answers []continuationAnswer
}

func (i *interactionSession) prepareContinuationRelease(
	ctx context.Context,
	answers []runs.InterruptAnswer,
) (continuationRelease, error) {
	i.state.mu.Lock()
	checkpoint := i.state.waitingCheckpoint.Clone()
	i.state.mu.Unlock()
	checkpointState, err := decodeExecutorCheckpoint(checkpoint)
	if err != nil {
		return continuationRelease{}, fmt.Errorf("%w: decode staged Interaction checkpoint: %w", runs.ErrExecutorStateLost, err)
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return continuationRelease{}, err
	}
	return planContinuationRelease(checkpointState.handoff, inspection, i.retiredSubtrees(), answers)
}

type continuationAnswer struct {
	answer  runs.InterruptAnswer
	target  interactionInputTarget
	wait    scoperun.Wait
	payload scoperun.Payload
}

func planContinuationRelease(cut interactionHandoff, inspection scoperun.TreeInspection, retired retiredSubtrees, answers []runs.InterruptAnswer) (continuationRelease, error) {
	paused, started, err := acceptedReleaseBoundary(cut, inspection, retired)
	if err != nil {
		return continuationRelease{}, err
	}
	planned, err := continuationAnswers(cut, inspection, retired, answers, started)
	if err != nil {
		return continuationRelease{}, err
	}
	return continuationRelease{paused: paused, answers: planned}, nil
}

func continuationAnswers(cut interactionHandoff, inspection scoperun.TreeInspection, retired retiredSubtrees, answers []runs.InterruptAnswer, releaseStarted bool) ([]continuationAnswer, error) {
	targets := make(map[string]interactionInputTarget)
	for request, target := range cut.inputs {
		if !retired.contains(target.processID) {
			targets[request] = target
		}
	}
	if len(answers) != len(targets) {
		return nil, fmt.Errorf("%w: answer set does not cover the accepted inputs", runs.ErrExecutorStateLost)
	}
	waits, err := continuationWaits(inspection, retired, targets)
	if err != nil {
		return nil, err
	}
	if releaseStarted && len(waits) != 0 {
		return nil, fmt.Errorf("%w: release started with unanswered inputs", runs.ErrExecutorStateLost)
	}
	plans := make([]continuationAnswer, 0, len(answers))
	for _, answer := range answers {
		target, found := targets[answer.RequestID]
		if !found || target.memberID.String() != answer.MemberID {
			return nil, fmt.Errorf("%w: answer does not address one accepted input", runs.ErrExecutorStateLost)
		}
		delete(targets, answer.RequestID)
		payload, err := runinput.EncodeResolution(answer.Resolution)
		if err != nil {
			return nil, err
		}
		wait, pending := waits[answer.RequestID]
		if pending {
			if original := answer.Approval; original != nil {
				captured, err := runinput.DecodePrompt(wait.Question.JSON())
				if err != nil {
					return nil, fmt.Errorf("%w: approval prompt: %w", runs.ErrExecutorStateLost, err)
				}
				if approval, ok := captured.(runs.ApprovalPrompt); !ok || approval != *original {
					return nil, fmt.Errorf("%w: approval differs from its captured Tool invocation", runs.ErrExecutorStateLost)
				}
			}
			payload, err = wait.AdmitAnswer(payload)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", runs.ErrInvalidInterruptResponse, err)
			}
		}
		plans = append(plans, continuationAnswer{answer: answer, target: target, wait: wait, payload: payload})
	}
	return plans, nil
}

func continuationWaits(inspection scoperun.TreeInspection, retired retiredSubtrees, targets map[string]interactionInputTarget) (map[string]scoperun.Wait, error) {
	waits := make(map[string]scoperun.Wait)
	for _, process := range inspection.Processes {
		if retired.contains(process.ID) {
			continue
		}
		for _, wait := range process.Waits {
			requestID := inputRequestID(process.ID, wait.Key)
			target, found := targets[requestID]
			if !found || target.processID != process.ID || target.waitKey != wait.Key {
				return nil, fmt.Errorf("%w: current input differs from its accepted target", runs.ErrExecutorStateLost)
			}
			waits[requestID] = wait
		}
	}
	return waits, nil
}

func (i *interactionSession) deliverContinuationAnswers(
	ctx context.Context,
	answers []continuationAnswer,
) error {
	deliveryContext := runExecutionContext(ctx, i.scope, i.start)
	slices.SortFunc(answers, func(a, b continuationAnswer) int {
		if order := strings.Compare(a.answer.MemberID, b.answer.MemberID); order != 0 {
			return order
		}
		return strings.Compare(a.answer.RequestID, b.answer.RequestID)
	})
	for _, answer := range answers {
		process, found := i.engine.Process(answer.target.processID)
		if !found {
			return fmt.Errorf("%w: answered Interaction input is unavailable", runs.ErrExecutorStateLost)
		}
		// Scope retains the Wait's answer receipt across writer recovery and log compaction.
		if err := process.Answer(deliveryContext, answer.target.waitKey, answer.payload); err != nil {
			return fmt.Errorf("execution: answer Interaction wait %s on %s: %w", answer.target.waitKey, answer.target.processID, err)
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
