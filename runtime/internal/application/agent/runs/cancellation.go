package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrCancellationTargetChanged = errors.New("runs: cancellation history changed")

// errRunMoved reports a Run that left the state its cancellation found it in.
var errRunMoved = errors.New("runs: run moved on")

type CancellationTarget struct {
	HistoryID string
	Run       run.Run
	Root      run.Run
	MemberID  string
}

type cancellationProjection interface {
	CancellationTarget(context.Context, identity.RunID) (CancellationTarget, bool, error)
	Run(context.Context, identity.RunID) (run.Run, bool, error)
	Tree(context.Context, identity.RunID) ([]run.Run, error)
}

type cancellationAcceptanceStore interface {
	Save(context.Context, CommandAcceptance) error
	// PendingCancellations lists the accepted cancellations whose Run is still open.
	PendingCancellations(context.Context) ([]CommandAcceptance, error)
}

type Cancellations struct {
	rootCancellation                   RunningRootCancellationRequester
	runningSubtreeCanceler             RunningSubtreeCanceler
	waitingSubtreeCancellationPreparer WaitingSubtreeCancellationPreparer
	waitingSubtreeCancellations        WaitingSubtreeCancellationCommitter
	acceptedSubtreeCancellations       acceptedSubtreeCancellationStore
	subtreeCancellationRestorer        AcceptedSubtreeCancellationRestorer
	terminations                       terminationCommitter
	acceptances                        cancellationAcceptanceStore
	sessionReader                      sessionReader
	interrupts                         pendingReader
	checkpoints                        WaitingCheckpointReader
	releases                           ExecutionReleaser
	segments                           *Segments
	runs                               cancellationProjection
	items                              ItemProjection
	admission                          *ownership.Gate
}

type CancellationDependencies struct {
	RootCancellation                   RunningRootCancellationRequester
	RunningSubtreeCanceler             RunningSubtreeCanceler
	WaitingSubtreeCancellationPreparer WaitingSubtreeCancellationPreparer
	WaitingSubtreeCancellations        WaitingSubtreeCancellationCommitter
	AcceptedSubtreeCancellations       acceptedSubtreeCancellationStore
	SubtreeCancellationRestorer        AcceptedSubtreeCancellationRestorer
	Terminations                       terminationCommitter
	Acceptances                        cancellationAcceptanceStore
	Sessions                           sessionReader
	Interrupts                         pendingReader
	Checkpoints                        WaitingCheckpointReader
	Releases                           ExecutionReleaser
	Segments                           *Segments
	Runs                               cancellationProjection
	Items                              ItemProjection
	Admissions                         *ownership.Gate
}

func NewCancellations(deps CancellationDependencies) (*Cancellations, error) {
	if err := dependency.Require("runs", dependency.Set{
		"root cancellation requester":            deps.RootCancellation,
		"running subtree canceler":               deps.RunningSubtreeCanceler,
		"waiting subtree cancellation preparer":  deps.WaitingSubtreeCancellationPreparer,
		"waiting subtree cancellation committer": deps.WaitingSubtreeCancellations,
		"accepted subtree cancellation store":    deps.AcceptedSubtreeCancellations,
		"accepted subtree cancellation restorer": deps.SubtreeCancellationRestorer,
		"run termination committer":              deps.Terminations,
		"cancellation acceptance store":          deps.Acceptances,
		"session reader":                         deps.Sessions,
		"pending interrupt reader":               deps.Interrupts,
		"waiting checkpoint reader":              deps.Checkpoints,
		"execution releaser":                     deps.Releases,
		"segment supervisor":                     deps.Segments,
		"run projection":                         deps.Runs,
		"item projection":                        deps.Items,
		"admission gate":                         deps.Admissions,
	}); err != nil {
		return nil, err
	}
	return &Cancellations{
		rootCancellation:                   deps.RootCancellation,
		runningSubtreeCanceler:             deps.RunningSubtreeCanceler,
		waitingSubtreeCancellationPreparer: deps.WaitingSubtreeCancellationPreparer,
		waitingSubtreeCancellations:        deps.WaitingSubtreeCancellations,
		acceptedSubtreeCancellations:       deps.AcceptedSubtreeCancellations,
		subtreeCancellationRestorer:        deps.SubtreeCancellationRestorer,
		terminations:                       deps.Terminations,
		acceptances:                        deps.Acceptances,
		sessionReader:                      deps.Sessions,
		interrupts:                         deps.Interrupts,
		checkpoints:                        deps.Checkpoints,
		releases:                           deps.Releases,
		segments:                           deps.Segments,
		runs:                               deps.Runs,
		items:                              deps.Items,
		admission:                          deps.Admissions,
	}, nil
}

// Accept records a caller's cancellation before it is carried out, so that a
// restart carries it on.
func (c *Cancellations) Accept(ctx context.Context, cmd CancelCommand) (*Cancellation, error) {
	reason, err := normalizeCancellationReason(cmd.Reason)
	if err != nil {
		return nil, err
	}
	target, err := c.target(ctx, cmd.RunID)
	if err != nil {
		return nil, err
	}
	if err := cmd.Address.check(target); err != nil {
		return nil, err
	}
	if err := c.acceptances.Save(ctx, CommandAcceptance{
		Key: cmd.Identity.Key, Fingerprint: cmd.Identity.Fingerprint, RequestID: cmd.Identity.RequestID,
		Operation: CommandCancellation, SessionID: target.Run.SessionID(), RunID: cmd.RunID, CancelReason: reason,
	}); err != nil {
		return nil, err
	}
	return c.Follow(ctx, target.Run, reason), nil
}

// Follow joins an accepted stop, including one whose last attempt failed.
// A terminal Run needs no further work.
func (c *Cancellations) Follow(ctx context.Context, target run.Run, reason string) *Cancellation {
	if target.State().IsTerminal() {
		return nil
	}
	return c.begin(ctx, target.SessionID(), target.ID(), reason, c.admission.ReportUnsettled)
}

// Cancel stops autonomous work owned by a Goal. The Goal controls how long
// it can wait and does not need a user command receipt.
func (c *Cancellations) Cancel(ctx context.Context, runID identity.RunID) error {
	target, err := c.target(ctx, runID)
	if err != nil {
		return err
	}
	if stop := c.Follow(ctx, target.Run, ""); stop != nil {
		return stop.Wait(ctx)
	}
	return nil
}

// ResumeAccepted carries on the accepted cancellations that a restart or a
// failure interrupted.
func (c *Cancellations) ResumeAccepted(ctx context.Context) error {
	pending, err := c.acceptances.PendingCancellations(ctx)
	if err != nil {
		return fmt.Errorf("runs: list pending cancellations: %w", err)
	}
	for _, accepted := range pending {
		// What fails here waits for the next recovery instead of asking for it.
		c.begin(ctx, accepted.SessionID, accepted.RunID, accepted.CancelReason, func() {})
	}
	return nil
}

func (c *Cancellations) begin(
	ctx context.Context, sessionID identity.SessionID, runID identity.RunID, reason string, failed func(),
) *Cancellation {
	cancellation, first := c.segments.registry.beginCancellation(runID, reason)
	if !first {
		return cancellation
	}
	c.segments.publications.publishRunMoved(sessionID, runID)
	started := c.segments.tasks.Start(ctx, func(ctx context.Context) {
		defer close(cancellation.settled)
		err := c.cancel(ctx, runID, reason)
		if ctx.Err() != nil {
			// The Run ends with this shutdown or the next Runtime carries on.
			return
		}
		c.segments.registry.endCancellation(runID)
		if err != nil {
			slog.ErrorContext(ctx, "runs: cancellation failed", telemetry.RunID(runID), telemetry.Error(err))
			cancellation.err = err
			c.segments.publications.publishRunMoved(sessionID, runID)
			failed()
		}
	})
	if !started {
		close(cancellation.settled)
	}
	return cancellation
}

// cancel follows the Run, whoever executes it meanwhile, until it has ended.
func (c *Cancellations) cancel(ctx context.Context, runID identity.RunID, reason string) error {
	for {
		changed := c.admission.Changes()
		target, err := c.target(ctx, runID)
		if err != nil || target.Run.State().IsTerminal() {
			return err
		}
		if target.Root.State() == run.Waiting {
			err = c.cancelWaiting(ctx, target, reason)
			if errors.Is(err, errRunMoved) {
				err = completion.Wait(ctx, changed)
			}
		} else if owner := c.segments.registry.owner(target.Root.ID()); owner != nil && owner.segmentID == target.Root.ActiveSegmentID() {
			err = c.cancelLive(ctx, target, reason, owner)
		} else {
			err = completion.Wait(ctx, changed)
		}
		if err != nil {
			return err
		}
	}
}

func (c *Cancellations) target(ctx context.Context, runID identity.RunID) (CancellationTarget, error) {
	target, found, err := c.runs.CancellationTarget(ctx, runID)
	if err != nil {
		return CancellationTarget{}, err
	}
	if !found {
		return CancellationTarget{}, fmt.Errorf("%w: %q", ErrRunNotFound, runID)
	}
	if !target.Run.State().IsTerminal() && target.Run.State() != target.Root.State() {
		return CancellationTarget{}, fmt.Errorf(
			"runs: run %q is %s while root run %q is %s",
			runID, target.Run.State(), target.Root.ID(), target.Root.State(),
		)
	}
	return target, nil
}

func (c *Cancellations) cancelWaiting(ctx context.Context, target CancellationTarget, reason string) error {
	if target.Run.Lineage().IsRoot() {
		return c.cancelParkedRoot(ctx, target.Root, reason)
	}
	return c.cancelWaitingChild(ctx, target, reason)
}

// cancelLive returns once the Run has ended or its tree has lost this owner.
func (c *Cancellations) cancelLive(ctx context.Context, target CancellationTarget, reason string, owner *runTreeOwner) error {
	executor, err := owner.cancellationTarget(ctx)
	if err != nil {
		return err
	}
	if executor != nil {
		c.requestCancellation(ctx, *executor, target, reason)
	}
	ended := owner.ended(target.Run.ID())
	if target.Run.Lineage().IsRoot() {
		// The Session is free for its next Run only after the tree's cleanup.
		ended = owner.done
	}
	select {
	case <-ended:
	case <-owner.done:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	return nil
}

// A tree that takes no cancellation is about to end or to wait for input, and
// its owner reports either.
func (c *Cancellations) requestCancellation(ctx context.Context, ref ExecutorRef, target CancellationTarget, reason string) {
	var err error
	if target.Run.Lineage().IsRoot() {
		err = c.rootCancellation.RequestRootCancellation(ctx, ref, reason)
	} else {
		err = c.runningSubtreeCanceler.CancelRunningSubtree(ctx, ref, target.MemberID, reason)
	}
	if err != nil && !errors.Is(err, ErrExecutorNotLive) && !errors.Is(err, ErrExecutorParking) {
		slog.WarnContext(ctx, "runs: executor refused a cancellation", telemetry.RunID(target.Run.ID()), telemetry.Error(err))
	}
}
