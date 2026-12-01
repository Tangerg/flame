package execution

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	scoperun "github.com/Tangerg/scope/agent/run"
)

// Called only after the fresh Segment opening commits, so accepting the Signal
// cannot start work ahead of the durable lifecycle boundary.
func (i *InteractionExecutor) BeginContinuation(
	ctx context.Context,
	ref runs.ExecutorRef,
	answers []runs.InterruptAnswer,
	input *runs.CommittedUserInput,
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
	committedInput, err := captureCommittedResumeInput(input)
	if err != nil {
		return err
	}
	session.segmentClock.start()
	if restore {
		if err := session.recoverInputHandoff(ctx); err != nil {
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
	session.releaseContinuation(committedInput)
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
	head, err := i.committedTree(ctx, checkpointState.handoff.rootID)
	if err != nil {
		return continuationRelease{}, err
	}
	inspection, err := i.logCache.inspect(head)
	if err != nil {
		return continuationRelease{}, err
	}
	retired := i.acceptedRetiredProcesses(checkpointState.handoff, head)
	return planContinuationRelease(checkpointState.handoff, inspection, retired, answers)
}

type continuationAnswer struct {
	processID scoperun.ProcessID
	waitKey   scoperun.WaitKey
	payload   scoperun.Payload
}

func planContinuationRelease(cut interactionHandoff, inspection scoperun.TreeInspection, retired map[scoperun.ProcessID]bool, answers []runs.InterruptAnswer) (continuationRelease, error) {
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

func continuationAnswers(cut interactionHandoff, inspection scoperun.TreeInspection, retired map[scoperun.ProcessID]bool, answers []runs.InterruptAnswer, releaseStarted bool) ([]continuationAnswer, error) {
	targets := make(map[string]interactionInputTarget)
	for request, target := range cut.inputs {
		if !retired[target.processID] {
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
	ordered := slices.Clone(answers)
	slices.SortFunc(ordered, func(a, b runs.InterruptAnswer) int {
		if order := strings.Compare(a.MemberID, b.MemberID); order != 0 {
			return order
		}
		return strings.Compare(a.RequestID, b.RequestID)
	})
	plans := make([]continuationAnswer, 0, len(ordered))
	for _, answer := range ordered {
		target, found := targets[answer.RequestID]
		if !found || target.memberID.String() != answer.MemberID {
			return nil, fmt.Errorf("%w: answer does not address one accepted input", runs.ErrExecutorStateLost)
		}
		delete(targets, answer.RequestID)
		payload, err := runinput.EncodeResolution(answer.Resolution)
		if err != nil {
			return nil, err
		}
		if wait, pending := waits[answer.RequestID]; pending {
			if err := wait.Admits(payload); err != nil {
				return nil, fmt.Errorf("%w: %w", runs.ErrInvalidInterruptResponse, err)
			}
		}
		plans = append(plans, continuationAnswer{processID: target.processID, waitKey: target.waitKey, payload: payload})
	}
	return plans, nil
}

func continuationWaits(inspection scoperun.TreeInspection, retired map[scoperun.ProcessID]bool, targets map[string]interactionInputTarget) (map[string]scoperun.Wait, error) {
	waits := make(map[string]scoperun.Wait)
	for _, process := range inspection.Processes {
		if retired[process.ID] {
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
	for _, answer := range answers {
		process, found := i.engine.Process(answer.processID)
		if !found {
			return fmt.Errorf("%w: answered Interaction input is unavailable", runs.ErrExecutorStateLost)
		}
		// Scope retains the Wait's answer receipt across writer recovery and log compaction.
		if err := process.Answer(deliveryContext, answer.waitKey, answer.payload); err != nil {
			return fmt.Errorf("execution: answer Interaction wait %s on %s: %w", answer.waitKey, answer.processID, err)
		}
	}
	return nil
}

func captureCommittedResumeInput(input *runs.CommittedUserInput) (*runs.CommittedUserInput, error) {
	if input == nil {
		return nil, nil
	}
	if err := input.ItemID.Validate(); err != nil {
		return nil, fmt.Errorf("execution: committed continuation input: %w", err)
	}
	if _, err := runs.MaterializeUserMessage(input.Content); err != nil {
		return nil, fmt.Errorf("execution: materialize committed continuation input: %w", err)
	}
	return &runs.CommittedUserInput{
		ItemID: input.ItemID, Content: transcript.CloneContent(input.Content),
	}, nil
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
