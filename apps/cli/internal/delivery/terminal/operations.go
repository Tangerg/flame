package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/core/program"
)

// Superseding a slot keeps its key. An operation can also exclude concurrent
// submissions only for a particular target within the current session.
type operationSlot struct {
	key            operationKey
	replaceRunning bool
}

type operationKey struct {
	*operationKind
	target string
}

type operationKind struct {
	subject  string
	pluginID string
}

func exclusiveSlot(subject string) operationSlot {
	return operationSlot{key: operationKey{operationKind: &operationKind{subject: subject}}}
}

func pluginCommandSlot(pluginID string) operationSlot {
	return operationSlot{key: operationKey{operationKind: &operationKind{pluginID: pluginID}}}
}

func (s operationSlot) forTarget(target string) operationSlot {
	s.key.target = target
	return s
}

func (s operationSlot) busy() error {
	return fmt.Errorf("wait for the current %s to finish", s.key.subject)
}

func latestSlot() operationSlot { return exclusiveSlot("").superseding() }

func (s operationSlot) superseding() operationSlot {
	s.replaceRunning = true
	return s
}

var (
	sessionWatchOperation         = latestSlot()
	startRunOperation             = exclusiveSlot("start command")
	answerRunOperation            = exclusiveSlot("answer command")
	earlierMessagesOperation      = exclusiveSlot("earlier messages")
	inputPreparationOperation     = exclusiveSlot("input preparation")
	pendingRunRecoveryOperation   = exclusiveSlot("")
	pendingRunSettlementOperation = exclusiveSlot("")
	resumeSettlementOperation     = exclusiveSlot("")
	stopSettlementOperation       = exclusiveSlot("")
	searchOperation               = latestSlot()
	shellCatalogOperation         = latestSlot()
	modelCatalogOperation         = latestSlot()
	shellStopOperation            = exclusiveSlot("shell stop")
	shellReleaseOperation         = exclusiveSlot("shell release")
	runtimeStatusOperation        = latestSlot()
	sessionCatalogOperation       = exclusiveSlot("session list")
	sessionPreviewOperation       = latestSlot()
	awaySessionOperation          = latestSlot()
	voiceOperation                = exclusiveSlot("voice input")
	approvalModeReadOperation     = latestSlot()
	approvalModeOperation         = exclusiveSlot("approval mode change")
	sessionTitleOperation         = exclusiveSlot("title change")
	sessionFavoriteOperation      = exclusiveSlot("favorite change")
	sessionDeletionOperation      = exclusiveSlot("session deletion")
	agentStopOperation            = exclusiveSlot("stop")
	agentReviewOperation          = exclusiveSlot("decision")
	worktreeCatalogOperation      = latestSlot()
	worktreeCreationOperation     = exclusiveSlot("worktree creation")
	sessionChangeOperation        = exclusiveSlot("session change")
	sessionOutputOperation        = exclusiveSlot("session read")
	approvalRuleOperation         = exclusiveSlot("approval rule request")
	cancelRunOperation            = latestSlot()
	steerRunOperation             = exclusiveSlot("")
	steerReadOperation            = latestSlot()
	workspaceQueryOperation       = latestSlot()
	fileNamesOperation            = latestSlot()
	runtimeChangesOperation       = latestSlot()
	gitReadOperation              = latestSlot()
	modelConfigOperation          = exclusiveSlot("model configuration request")
	providerTestOperation         = latestSlot()
	goalOperation                 = exclusiveSlot("goal change")
	compactionOperation           = exclusiveSlot("compaction request")
	skillOperation                = exclusiveSlot("skill request")
	offeredSkillsOperation        = latestSlot()
	mcpOperation                  = exclusiveSlot("MCP request")
	mcpAuthorizationOperation     = exclusiveSlot("sign-in")
	pluginViewsOperation          = latestSlot()
	pluginViewOperation           = exclusiveSlot("plugin action")
	pluginRestartOperation        = exclusiveSlot("plugin restart")
	toolSwitchOperation           = exclusiveSlot("tool change")
	diagnosticToolOperation       = exclusiveSlot("diagnostic tool")
	hookOperation                 = exclusiveSlot("hook request")
	feedbackOperation             = exclusiveSlot("feedback")
)

type operationScope uint8

const (
	applicationOperationScope operationScope = iota
	sessionOperationScope
)

type runAdmissionPolicy uint8

const (
	runAdmissionUnrestricted runAdmissionPolicy = iota
	runAdmissionFence
	runAdmissionAfterSettlement
)

type operationPolicy struct {
	scope        operationScope
	runAdmission runAdmissionPolicy
}

type operationLease struct {
	done   <-chan struct{}
	key    operationKey
	policy operationPolicy
	cancel context.CancelFunc
}

type operationOwner struct {
	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	active    map[operationKey]*operationLease
	closed    bool
	failure   error
	onFailure func()
	wg        sync.WaitGroup
}

func post(ctx context.Context, dispatcher program.Dispatcher, fn func()) error {
	return dispatcher.Invoke(ctx, func() error {
		fn()
		return nil
	})
}

func newOperationOwner(parent context.Context) *operationOwner {
	ctx, cancel := context.WithCancel(parent)
	return &operationOwner{ctx: ctx, cancel: cancel, active: make(map[operationKey]*operationLease)}
}

func (o *operationOwner) Go(slot operationSlot, work func(context.Context, *operationLease)) bool {
	return o.goWithPolicy(operationPolicy{scope: applicationOperationScope}, slot, work)
}

// A projection replacement cancels all work in this scope before the new session
// becomes visible, so a late result cannot bleed into it.
func (o *operationOwner) GoSession(slot operationSlot, work func(context.Context, *operationLease)) bool {
	return o.goWithPolicy(operationPolicy{scope: sessionOperationScope}, slot, work)
}

func (o *operationOwner) GoSessionSettlement(
	slot operationSlot,
	work func(context.Context, *operationLease),
) bool {
	return o.goWithPolicy(operationPolicy{
		scope: sessionOperationScope, runAdmission: runAdmissionAfterSettlement,
	}, slot, work)
}

func (o *operationOwner) goWithPolicy(
	policy operationPolicy,
	slot operationSlot,
	work func(context.Context, *operationLease),
) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	ctx, cancel := context.WithCancel(o.ctx)
	lease := o.admitLocked(policy, slot, ctx.Done(), cancel)
	if lease == nil {
		cancel()
		return false
	}
	o.wg.Go(func() {
		defer o.Release(lease)
		work(ctx, lease)
	})
	return true
}

// A stream must join the wait group in the same critical section as
// admission, before Close can start waiting for the workers.
func (o *operationOwner) admitLocked(policy operationPolicy, slot operationSlot, done <-chan struct{}, cancel context.CancelFunc) *operationLease {
	if o.closed || o.ctx.Err() != nil {
		return nil
	}
	if previous := o.active[slot.key]; previous != nil {
		if !slot.replaceRunning {
			return nil
		}
		previous.cancel()
	}
	lease := &operationLease{key: slot.key, policy: policy, done: done, cancel: cancel}
	o.active[slot.key] = lease
	return lease
}

func (o *operationOwner) Current(lease *operationLease) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.active[lease.key] == lease
}

func (o *operationOwner) Active(slot operationSlot) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.active[slot.key] != nil
}

func (o *operationOwner) pending(slot operationSlot) <-chan struct{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	if lease := o.active[slot.key]; lease != nil {
		return lease.done
	}
	return nil
}

func (o *operationOwner) BlocksRunAdmission() bool {
	return o.BlocksRunAdmissionExcept(operationSlot{})
}

func (o *operationOwner) BlocksRunAdmissionExcept(released operationSlot) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for key, operation := range o.active {
		if key != released.key && operation.policy.runAdmission != runAdmissionUnrestricted {
			return true
		}
	}
	return false
}

func (o *operationOwner) Cancel(slot operationSlot) bool {
	o.mu.Lock()
	active := o.active[slot.key]
	delete(o.active, slot.key)
	o.mu.Unlock()
	if active == nil {
		return false
	}
	active.cancel()
	return true
}

func (o *operationOwner) CancelSession() {
	o.cancelMatching(func(lease *operationLease) bool { return lease.policy.scope == sessionOperationScope })
}

func (o *operationOwner) CancelPluginCommands(pluginIDs []string) {
	o.cancelMatching(func(lease *operationLease) bool {
		return lease.key.pluginID != "" && slices.Contains(pluginIDs, lease.key.pluginID)
	})
}

// Revoke all matching leases before their workers can publish another result.
func (o *operationOwner) cancelMatching(matches func(*operationLease) bool) {
	o.mu.Lock()
	var revoked []*operationLease
	for key, lease := range o.active {
		if matches(lease) {
			delete(o.active, key)
			revoked = append(revoked, lease)
		}
	}
	o.mu.Unlock()
	for _, lease := range revoked {
		lease.cancel()
	}
}

func (o *operationOwner) Release(lease *operationLease) bool {
	o.mu.Lock()
	if o.active[lease.key] != lease {
		o.mu.Unlock()
		return false
	}
	delete(o.active, lease.key)
	o.mu.Unlock()
	lease.cancel()
	return true
}

func (o *operationOwner) Close() {
	o.mu.Lock()
	o.closed = true
	clear(o.active)
	o.mu.Unlock()
	o.cancel()
	o.wg.Wait()
}

func deliveryStopped(err error) bool {
	return errors.Is(err, program.ErrStopped) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func (o *operationOwner) failDelivery(err error) {
	if err == nil || deliveryStopped(err) {
		return
	}
	o.mu.Lock()
	if o.failure == nil {
		o.failure = fmt.Errorf("terminal result delivery: %w", err)
	}
	notify := o.onFailure
	o.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func (o *operationOwner) Failure() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.failure
}

type taskRunner struct {
	loop       *program.Runtime
	scene      program.Scene
	operations *operationOwner
	dispatch   program.Dispatcher
	settled    func()
	// announce runs once the work takes longer than momentary.
	announce func()
}

// momentary is a wait so short that a notice of it would only flash.
const momentary = 200 * time.Millisecond

// announcing takes the last notice away. The work of the runner it returns gets
// one of its own when it lasts.
func (r taskRunner) announcing(to control.Notices, doing string) taskRunner {
	to.Tell("")
	r.announce = func() { to.Tell(doing) }
	return r
}

func (r taskRunner) deliver(ctx context.Context, apply func()) error {
	err := post(ctx, r.dispatch, apply)
	r.operations.failDelivery(err)
	return err
}

// A local retry can hold the queue past the last watch update, just
// like an in-flight command. Only its current lease can let work resume.
func (r taskRunner) complete(lease *operationLease, apply func()) bool {
	if !r.operations.Release(lease) {
		return false
	}
	apply()
	if lease.policy.runAdmission == runAdmissionAfterSettlement {
		r.settled()
	}
	return true
}

// A delivery can outlive a visit to its Session. Keep the same slot
// through a failed write so another visit cannot repeat the command or lookup.
func (r taskRunner) commitDelivery(slot operationSlot, write func() error, finish func()) error {
	if err := write(); err != nil {
		r.operations.Go(slot, r.retryCommit(write, finish))
		return err
	}
	finish()
	return nil
}

// The lease keeps a failed local write in the scope of its owner. The
// session or application may release it while the workbench recovers.
func (r taskRunner) retryCommit(commit func() error, finish func()) func(context.Context, *operationLease) {
	return func(ctx context.Context, lease *operationLease) {
		for failures := 1; ; failures++ {
			if err := runtimeRecoveryBackoff.Wait(ctx, failures); err != nil {
				return
			}
			completed := false
			if err := r.deliver(ctx, func() {
				if r.operations.Current(lease) && commit() == nil {
					completed = r.complete(lease, finish)
				}
			}); err != nil || completed {
				return
			}
		}
	}
}

func (r taskRunner) session[T any](slot operationSlot, work func(context.Context) (T, error), apply func(T, error)) bool {
	return runTask(r, operationPolicy{scope: sessionOperationScope}, slot, work, apply)
}

func (r taskRunner) sessionSettlement[T any](slot operationSlot, work func(context.Context) (T, error), apply func(T, error)) bool {
	return runTask(r, operationPolicy{scope: sessionOperationScope, runAdmission: runAdmissionAfterSettlement}, slot, work, apply)
}

func (r taskRunner) sessionFence[T any](slot operationSlot, work func(context.Context) (T, error), apply func(T, error)) bool {
	return runTask(r, operationPolicy{scope: sessionOperationScope, runAdmission: runAdmissionFence}, slot, work, apply)
}

func (r taskRunner) application[T any](slot operationSlot, work func(context.Context) (T, error), apply func(T, error)) bool {
	return runTask(r, operationPolicy{scope: applicationOperationScope}, slot, work, apply)
}

func (r taskRunner) admissionMutation[T any](slot operationSlot, work func(context.Context) (T, error), apply func(T, error)) bool {
	return runTask(r, operationPolicy{scope: applicationOperationScope, runAdmission: runAdmissionAfterSettlement}, slot, work, apply)
}

func runTask[T any](r taskRunner, policy operationPolicy, slot operationSlot, work func(context.Context) (T, error), apply func(T, error)) bool {
	scope, err := r.loop.NewScope(program.ScopeConfig{Context: r.operations.ctx})
	if err != nil {
		r.operations.failDelivery(err)
		return false
	}
	r.operations.mu.Lock()
	lease := r.operations.admitLocked(policy, slot, scope.Context().Done(), scope.Close)
	r.operations.mu.Unlock()
	if lease == nil {
		scope.Close()
		return false
	}
	_, err = scope.Start(program.Work[T]{
		Run: work,
		Apply: func(result T, err error) {
			r.complete(lease, func() { apply(result, err) })
		},
		Discard: func(value T, err error) error {
			r.operations.Release(lease)
			return discardTaskResult(value, err)
		},
	})
	if err == nil && r.announce != nil {
		_, err = scope.After(momentary, r.announce)
	}
	if err != nil {
		if r.operations.Release(lease) || !errors.Is(err, program.ErrScopeClosed) {
			r.operations.failDelivery(err)
		}
		return false
	}
	return true
}

// lookup answers the control that owns ctx. Ending ctx must revoke delivery
// even after the worker has returned.
func (r taskRunner) lookup[T any](ctx context.Context, read func(context.Context) (T, error), apply func(T, error)) {
	scope, err := r.loop.NewScope(program.ScopeConfig{Context: ctx})
	if err == nil {
		_, err = scope.Start(program.Work[T]{
			Run: read,
			Apply: func(value T, err error) {
				defer scope.Close()
				apply(value, err)
			},
			Discard: discardTaskResult[T],
		})
		if err == nil {
			return
		}
		scope.Close()
	}
	var zero T
	apply(zero, err)
}

// Register disposal so the program joins cancelled work on shutdown. A
// revoked result is irrelevant to the control, but a worker panic is not.
func discardTaskResult[T any](_ T, err error) error {
	if errors.Is(err, program.ErrTaskAborted) {
		return err
	}
	return nil
}
