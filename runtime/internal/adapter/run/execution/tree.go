package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

const interactionBarrierPauseReason = "runtime human-input tree barrier"

func (i *InteractionExecutor) CancelRunningSubtree(
	ctx context.Context,
	ref runs.ExecutorRef,
	memberID string,
	cancellation runs.CancellationID,
) error {
	if cancellation.IsZero() {
		return errors.New("execution: child cancellation identity is required")
	}
	session, err := i.session(ref)
	if err != nil {
		return err
	}
	processID, err := scoperun.ParseProcessID(memberID)
	if err != nil {
		return fmt.Errorf("execution: parse running Interaction member: %w", err)
	}
	root, err := session.claimSubtreeCancellation(ctx, processID)
	if err != nil {
		return err
	}
	defer session.releaseSubtreeCancellation()
	if err := root.Cancel(runExecutionContext(ctx, session.scope, session.start), scoperun.Cancellation{
		Target: processID, Reason: runCancellationStopReason, CorrelationID: cancellation.String(),
	}); err != nil {
		return fmt.Errorf("execution: cancel running Interaction member %s: %w", processID, err)
	}
	return nil
}

// A capture in progress decides first: once it publishes the barrier, the
// cancellation belongs to the waiting tree instead.
func (i *interactionSession) claimSubtreeCancellation(ctx context.Context, processID scoperun.ProcessID) (*scoperun.Handle[scoperun.Payload], error) {
	i.state.mu.Lock()
	for i.state.barrierCapture != nil {
		captured := i.state.barrierCapture
		i.state.mu.Unlock()
		select {
		case <-captured:
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
		i.state.mu.Lock()
	}
	defer i.state.mu.Unlock()
	root := i.state.process
	switch {
	case i.state.phase == interactionFinished || root == nil:
		return nil, runs.ErrExecutorNotLive
	case processID == root.ID() || !root.ID().Contains(processID):
		return nil, errors.New("execution: running subtree target must be a descendant of the executor root")
	case i.state.boundary == interactionBoundaryWaiting:
		return nil, runs.ErrExecutorParking
	case i.state.boundary != interactionBoundaryInactive:
		return nil, runs.ErrExecutorNotLive
	}
	i.state.cancellationsInFlight++
	return root, nil
}

func (i *interactionSession) releaseSubtreeCancellation() {
	i.state.mu.Lock()
	i.state.cancellationsInFlight--
	i.state.mu.Unlock()
	i.lifetime.wakeState()
}

func (i *interactionSession) captureHumanInputBarrier(
	ctx context.Context,
) (scoperun.TreeInspection, []runs.MemberInterruption, bool, error) {
	root := i.state.processHandle()
	if root == nil {
		return scoperun.TreeInspection{}, nil, false, runs.ErrExecutorNotLive
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return scoperun.TreeInspection{}, nil, false, err
	}
	if !hasWaitingBarrier(inspection, root.ID()) {
		return scoperun.TreeInspection{}, nil, false, nil
	}
	interruptions, err := i.memberInterruptions(inspection)
	if err != nil || len(interruptions) == 0 {
		return scoperun.TreeInspection{}, nil, false, err
	}
	held, err := root.TryQuiesce(ctx, inspection, interactionBarrierPauseReason)
	if errors.Is(err, scoperun.ErrProcessFinished) {
		return scoperun.TreeInspection{}, nil, false, nil
	}
	if err != nil || !held {
		return scoperun.TreeInspection{}, nil, false, err
	}
	// Quiescence commits the pause after the observed waiting state.
	paused, err := i.inspectCommittedTree(ctx)
	return paused, interruptions, err == nil, err
}

func hasWaitingBarrier(inspection scoperun.TreeInspection, root scoperun.ProcessID) bool {
	member, found := inspection.Process(root)
	return found && member.Status == scoperun.StatusWaiting && externallyAddressedWait(inspection)
}

func externallyAddressedWait(inspection scoperun.TreeInspection) bool {
	for _, member := range inspection.Processes {
		if member.Status == scoperun.StatusWaiting && len(member.Waits) > 0 {
			return true
		}
	}
	return false
}

func (i *interactionSession) pendingInputs(inspection scoperun.TreeInspection) []interaction.PendingToolInput {
	var inputs []interaction.PendingToolInput
	for _, program := range i.state.deployments.interactions {
		inputs = append(inputs, interaction.PendingToolInputs(program, inspection)...)
	}
	return inputs
}

func inputRequestID(wait scoperun.WaitID) string {
	return "input:" + scoperun.ComputeDigest([]byte(wait.String())).String()
}

func (i *interactionSession) memberInterruptions(inspection scoperun.TreeInspection) ([]runs.MemberInterruption, error) {
	pendingInputs := i.pendingInputs(inspection)
	interruptions := make([]runs.MemberInterruption, 0, len(pendingInputs))
	for _, pending := range pendingInputs {
		wait := pending.WaitID()
		member, bound := i.toolCallMember(wait.Process)
		if !bound {
			continue
		}
		prompt, err := runinput.DecodePrompt(pending.Prompt().JSON())
		if err != nil {
			return nil, fmt.Errorf("decode Interaction member %s prompt: %w", member.MemberID, err)
		}
		interruptions = append(interruptions, runs.MemberInterruption{
			MemberID: member.MemberID, RequestID: inputRequestID(wait), Interrupt: prompt,
		})
	}
	slices.SortFunc(interruptions, func(left, right runs.MemberInterruption) int {
		if order := strings.Compare(left.MemberID, right.MemberID); order != 0 {
			return order
		}
		return strings.Compare(left.RequestID, right.RequestID)
	})
	return interruptions, nil
}

// unknownEffectIDs finds the Effects the tree cannot continue without. A process
// that has ended waits for no model reply.
func (i *interactionSession) unknownEffectIDs(ctx context.Context) ([]scoperun.EffectID, error) {
	if i.state.processHandle() == nil {
		return nil, runs.ErrExecutorNotLive
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]scoperun.EffectID, 0)
	for _, member := range inspection.Processes {
		if member.Status.Terminal() {
			continue
		}
		for _, pending := range member.PendingEffects {
			if pending.Outcome.Status() != scoperun.SettlementStatusUnknown {
				continue
			}
			effect, err := i.observeUnresolvedEffect(pending)
			if err != nil {
				return nil, err
			}
			if member.Status != scoperun.StatusDraining || effect.modelCallID == "" {
				ids = append(ids, effect.id)
			}
		}
	}
	slices.SortFunc(ids, scoperun.EffectID.Compare)
	ids = slices.Compact(ids)
	return ids, nil
}

// resumeTree ends the pause that holds the tree, which one at the root does for
// every member. A release cut short by a crash may already have ended it.
func (i *interactionSession) resumeTree(ctx context.Context) error {
	root := i.state.processHandle()
	if root == nil {
		return runs.ErrExecutorNotLive
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return err
	}
	if !treeHeld(inspection) {
		return nil
	}
	if err := root.Resume(ctx); err != nil {
		return fmt.Errorf("execution: resume Interaction tree: %w", err)
	}
	return nil
}

func treeHeld(inspection scoperun.TreeInspection) bool {
	root, _ := inspection.Process(inspection.Root)
	return root.Paused
}
