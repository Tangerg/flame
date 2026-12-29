package execution

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	scoperun "github.com/Tangerg/scope/agent/run"
	otelagent "github.com/Tangerg/scope/otel/agent"
)

type interactionSession struct {
	executionTrees runs.ExecutionTreeStore
	toolResults    originalToolResults
	ref            runs.ExecutorRef
	rootID         scoperun.ProcessID
	deployment     scoperun.Program[scoperun.Payload, scoperun.Payload]
	input          scoperun.Payload
	engine         *scoperun.Runtime
	deltas         chan scoperun.Delta
	deltaFlush     chan chan struct{}
	latestChange   atomic.Pointer[treeChange]

	lifetime           interactionLifetime
	state              interactionState
	steerAdmissions    *keylock.Set
	delegateSettlement sync.Mutex
	buildID            runs.BuildID
	start              runs.RootExecutionStart
	modelFailures      interactionModelFailures
	composition        interactionComposition
	chatResolver       InteractionChatResolver
	callComposition    interactionCallComposition
	segmentClock       interactionSegmentClock
	telemetry          *otelagent.Observer
	observations       *taskgroup.Group
}

func (i *interactionSession) resolveChat(ctx context.Context) (modeladapter.Chat, error) {
	return i.chatResolver.ResolveChat(ctx, flamemodel.Interaction, i.start.ModelSelection)
}

// mu guards every field. The process and the deployments are set once, before the
// workers start, so code that runs later may read those two without it.
type interactionState struct {
	mu             sync.Mutex
	restoreHead    runs.ExecutionTreeHead
	toolMetadata   map[string]toolCallMetadata
	pendingInputs  map[scoperun.SignalID]runs.AppliedUserInput
	process        *scoperun.Handle[scoperun.Payload]
	observer       context.Context
	phase          interactionPhase
	workersStarted bool
	boundary       interactionBoundary
	// The two gates are released on different goroutines, so one cannot stand in for
	// the other.
	boundaryGate      chan struct{}
	investigationGate chan struct{}
	waitingCheckpoint runs.ExecutorCheckpoint
	// A barrier capture and a running-subtree cancellation submission must not
	// overlap: a cut taken around a submitted cancellation would publish a member
	// as waiting after its cancellation already committed.
	barrierCapture        chan struct{}
	cancellationsInFlight int
	subtree               *subtreeClaim
	deployments           *interactionDeploymentSet
	delegateCalls         map[delegateCallIdentity]*managedDelegateCall
	delegateChildren      map[scoperun.ProcessID]*managedDelegateCall
}

var errDeploymentsUnbound = errors.New("execution: interaction deployments are unavailable")

func (i *interactionState) boundDeployments() (*interactionDeploymentSet, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.deployments == nil {
		return nil, errDeploymentsUnbound
	}
	return i.deployments, nil
}

type interactionPhase uint8

const (
	interactionPending interactionPhase = iota
	interactionBegun
	interactionFinished
)

type interactionBoundary uint8

const (
	interactionBoundaryInactive interactionBoundary = iota
	interactionBoundaryRecovery
	interactionBoundaryWaiting
	interactionBoundaryAccepted
	interactionBoundarySubtreePreparing
	interactionBoundarySubtreePrepared
	interactionBoundarySubtreeApplying
)

func (i *InteractionExecutor) newSession(
	ref runs.ExecutorRef,
	start runs.RootExecutionStart,
	observer *otelagent.Observer,
) *interactionSession {
	config := i.config
	return &interactionSession{
		telemetry:       observer,
		observations:    &i.observations,
		deltaFlush:      make(chan chan struct{}),
		steerAdmissions: keylock.NewSet(),
		executionTrees:  config.ExecutionTrees,
		toolResults:     config.OriginalToolResults,
		ref:             ref, lifetime: newInteractionLifetime(i.lifetime),
		rootID: interactionStartID(start.SessionID, start.RunID).Root(),
		state: interactionState{
			pendingInputs:    make(map[scoperun.SignalID]runs.AppliedUserInput),
			delegateCalls:    make(map[delegateCallIdentity]*managedDelegateCall),
			delegateChildren: make(map[scoperun.ProcessID]*managedDelegateCall),
		},
		modelFailures:   newInteractionModelFailures(),
		chatResolver:    config.ChatResolver,
		callComposition: config.CallComposition,
		buildID:         i.buildID, start: start,
	}
}

func interactionSegmentDuration(
	processStartedAt time.Time,
	segmentStartedAt time.Time,
	finishedAt time.Time,
) time.Duration {
	startedAt := processStartedAt
	if segmentStartedAt.After(startedAt) {
		startedAt = segmentStartedAt
	}
	return max(finishedAt.Sub(startedAt), 0)
}

func (i *interactionState) attachObserver(ctx context.Context) (func(), bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.observer != nil || i.phase == interactionFinished {
		return nil, false
	}
	if i.phase == interactionBegun && i.boundary != interactionBoundaryAccepted &&
		i.boundary != interactionBoundarySubtreePrepared {
		return nil, false
	}
	observer, cancel := context.WithCancel(ctx)
	i.observer = observer
	return func() {
		cancel()
		i.mu.Lock()
		defer i.mu.Unlock()
		if i.observer == observer {
			i.observer = nil
		}
	}, true
}

func (i *interactionState) observerAttached() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.observer != nil
}

func (i *interactionState) observationContext() context.Context {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.observer
}

func (i *interactionState) begin(boundary interactionBoundary) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.phase != interactionPending {
		return errors.New("execution: interaction execution was already begun")
	}
	if i.boundary != boundary || i.observer == nil {
		return errors.New("execution: interaction must be staged for this boundary and observed before begin")
	}
	i.phase = interactionBegun
	return nil
}

func (i *interactionState) setProcess(process *scoperun.Handle[scoperun.Payload]) {
	i.mu.Lock()
	i.process = process
	i.mu.Unlock()
}

func (i *interactionState) processHandle() *scoperun.Handle[scoperun.Payload] {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.process
}

func (i *interactionSession) startWorkers() {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	select {
	case <-i.lifetime.releasing.Done():
		return
	default:
	}
	i.state.workersStarted = true
	i.lifetime.start(i.awaitGuarded, i.reconcileUnknownEffectsGuarded, i.reconcileExecutionStateGuarded, i.consumeDeltas)
	i.observations.Start(i.lifetime.execution, i.consumeTelemetry)
}

// Only the awaiting worker may finish the session: a reconciler that tried would
// join itself.
func (i *interactionSession) awaitGuarded() {
	defer i.finishOnExecutionDefect()
	i.await()
}

func (i *interactionSession) finishOnExecutionDefect() {
	if i.recordExecutionDefect(recover()) {
		i.finish()
	}
}

func (i *interactionSession) reportExecutionDefect() {
	i.recordExecutionDefect(recover())
}

func (i *interactionSession) recordExecutionDefect(recovered any) bool {
	if recovered == nil {
		return false
	}
	slog.ErrorContext(i.lifetime.execution, "execution: projection panicked",
		telemetry.SessionID(i.start.SessionID), telemetry.Panic(recovered))
	i.publishProjectionFailure(fmt.Errorf("execution: projection panicked: %v", recovered))
	return true
}

func (i *interactionSession) finish() {
	i.lifetime.finishOnce.Do(func() {
		i.state.mu.Lock()
		i.state.phase = interactionFinished
		i.state.mu.Unlock()
		i.lifetime.stopExecution()
		close(i.lifetime.done)
		i.stopReconciliation()
		i.lifetime.closePublication()
	})
}

func (i *interactionSession) commitFact(ctx context.Context, member runs.ExecutorMember, fact runs.ExecutionFact) error {
	_, err := i.publishFact(ctx, member, fact)
	return err
}

func (i *interactionSession) publishFact(
	ctx context.Context,
	member runs.ExecutorMember,
	fact runs.ExecutionFact,
) (runs.CallAdmission, error) {
	owner := i.lifetime.execution
	switch fact.(type) {
	case runs.ModelCallCompleted, runs.ModelCallFailed, runs.ToolResultCommitted, runs.ExecutionTreeSettled,
		runs.SegmentEnded:
		owner = i.lifetime.releasing
	}
	if err := ctx.Err(); err != nil {
		return runs.CallAdmission{}, err
	}
	if err := owner.Err(); err != nil {
		return runs.CallAdmission{}, err
	}
	observer := i.state.observationContext()
	if observer == nil {
		return runs.CallAdmission{}, errInteractionReleased
	}
	bound, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(owner, cancel)
	stopObservation := context.AfterFunc(observer, cancel)
	defer func() {
		stop()
		stopObservation()
		cancel()
	}()
	if observer.Err() != nil {
		cancel()
	}
	event, receipt, err := runs.NewExecutionFactEvent(member, fact)
	if err != nil {
		return runs.CallAdmission{}, err
	}
	if err := i.lifetime.sendAuthoritative(bound, event); err != nil {
		return runs.CallAdmission{}, err
	}
	// After handoff the observer owns the write. A stop can cancel the
	// caller while it still needs the receipt to settle a committed start.
	return receipt.Await(observer)
}

func (i *interactionSession) await() {
	joinCtx, cancelJoin := i.lifetime.publicationContext(i.lifetime.execution)
	defer cancelJoin()
	result, err := i.awaitExit(joinCtx, i.state.process)
	i.stopReconciliation()
	if err == nil {
		i.modelFailures.forget(result.ProcessID())
	} else {
		i.publishProjectionFailure(err)
	}
	i.finish()
}

func (i *interactionSession) reportProjectionFailure(err error) {
	if !releasedDuringProjection(err) {
		i.publishProjectionFailure(err)
	}
}

func (i *interactionSession) publishProjectionFailure(cause error) {
	if writerFailed(cause) {
		err := i.publishRuntimeFailure(cause)
		if err == nil {
			return
		}
		cause = errors.Join(cause, err)
	}
	failure := run.Failure{
		Kind:   run.FailureInternal,
		Detail: run.Diagnostic(cause),
	}
	if failure.Detail == "" {
		failure.Detail = "executor result could not be projected"
	}
	i.lifetime.send(runs.ExecutorEvent{
		Member:  runs.ExecutorMember{MemberID: i.rootID.String()},
		Payload: runs.NewSegmentEnded(run.Failed{Failure: failure}, 0),
	})
}

func (i *interactionSession) release(ctx context.Context) error {
	i.lifetime.beginRelease()
	i.state.mu.Lock()
	claim := i.state.subtree
	workersStarted := i.state.workersStarted
	i.state.mu.Unlock()
	if claim != nil {
		if err := completion.Wait(ctx, claim.done); err != nil {
			return fmt.Errorf("wait for the subtree cancellation decision: %w", err)
		}
	}
	if i.engine != nil {
		if err := i.engine.Close(ctx); err != nil {
			return fmt.Errorf("close interaction runtime: %w", err)
		}
	}
	if workersStarted {
		select {
		case <-i.lifetime.done:
			i.lifetime.workers.Wait()
		case <-ctx.Done():
			return ctx.Err()
		}
	} else {
		i.finish()
	}
	i.state.mu.Lock()
	deployments := i.state.deployments
	i.state.mu.Unlock()
	return deployments.close()
}
