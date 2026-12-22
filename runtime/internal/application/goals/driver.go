// Goal driving lives outside the run pump: the pump holds the session's admission
// slot across teardown, so re-entering the coordinator from inside it would
// deadlock.
package goals

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/google/uuid"
	"github.com/samber/lo"
)

var (
	ErrGoalExists      = errors.New("goals: the session already has a goal")
	ErrGoalLocked      = errors.New("goals: this goal is still settling")
	ErrBudgetExceeded  = errors.New("goals: model call limit reached")
	ErrWorkflowRefused = errors.New("goals: workflow refused the change")
	ErrNoSession       = errors.New("goals: session does not exist")
	ErrClosed          = errors.New("goals: driver closed")
)

type AutonomousRuns interface {
	WaitSessionStartable(ctx context.Context, sessionID identity.SessionID) error
	AdmitSelection(ctx context.Context, selection flamemodel.Selection) error
	Start(ctx context.Context, cmd runs.StartCommand) (runs.StartResult, error)
}

type RunCancellations interface {
	Cancel(ctx context.Context, cmd runs.CancelCommand) (runs.CancelResult, error)
}

type SessionAccess interface {
	CheckExecution(context.Context, identity.SessionID) error
	Exists(ctx context.Context, sessionID identity.SessionID) (bool, error)
}

type Driver struct {
	workflow       Workflow
	settle         func(context.Context, identity.SessionID) error
	goals          Store
	runs           AutonomousRuns
	cancellations  RunCancellations
	sessions       SessionAccess
	invalidations  invalidation.Publish
	tasks          *taskgroup.Group
	now            func() time.Time
	newIncarnation func() (goalref.IncarnationID, error)
	unsettled      chan struct{}

	mutations *SessionMutations
}

func NewDriver(
	store Store,
	autonomousRuns AutonomousRuns,
	cancellations RunCancellations,
	sessions SessionAccess,
	mutations *SessionMutations,
	invalidations invalidation.Publish,
	workflow Workflow, settle func(context.Context, identity.SessionID) error,
) (*Driver, error) {
	if lo.IsNil(workflow) || settle == nil {
		return nil, errors.New("goals: workflow and receipt settlement are required")
	}
	if lo.IsNil(store) {
		return nil, errors.New("goals: store is required")
	}
	if lo.IsNil(autonomousRuns) {
		return nil, errors.New("goals: autonomous runs are required")
	}
	if lo.IsNil(cancellations) {
		return nil, errors.New("goals: run cancellations are required")
	}
	if lo.IsNil(sessions) {
		return nil, errors.New("goals: session policy reader is required")
	}
	if mutations == nil {
		return nil, errors.New("goals: shared session mutations are required")
	}
	if invalidations == nil {
		return nil, errors.New("goals: invalidations are required")
	}
	return &Driver{workflow: workflow, settle: settle,
		goals:          store,
		runs:           autonomousRuns,
		cancellations:  cancellations,
		sessions:       sessions,
		invalidations:  invalidations,
		tasks:          &taskgroup.Group{},
		now:            time.Now,
		newIncarnation: func() (goalref.IncarnationID, error) { return goalref.ParseIncarnation(uuid.NewString()) },
		unsettled:      make(chan struct{}, 1),
		mutations:      mutations,
	}, nil
}

// Unsettled is signaled when a drive fails and leaves its Goal for Reconcile.
func (d *Driver) Unsettled() <-chan struct{} { return d.unsettled }

type StartCommand struct {
	SessionID     identity.SessionID
	HistoryID     string
	SlotVersion   string
	Replace       *goalref.Target
	MaxModelCalls int64
	Objective     string
	Selection     flamemodel.Selection
	Capabilities  run.Capabilities
}

func (d *Driver) Start(ctx context.Context, command StartCommand, complete operation.Reply[goal.Goal]) error {
	sessionID := command.SessionID
	release, err := d.admitCommand(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	slot, err := d.Slot(ctx, sessionID)
	if err != nil {
		return err
	}
	if slot.HistoryID != command.HistoryID {
		return sessions.ErrHistoryChanged
	}
	existing, present := slot.Current.Goal()
	if present && command.Replace == nil {
		return ErrGoalExists
	}
	if slot.Tag() != command.SlotVersion {
		return goal.ErrStale
	}
	if replacement := command.Replace; replacement != nil {
		if !present || !matchesTarget(existing, slot.HistoryID, *replacement) {
			return goal.ErrStale
		}
		if existing.Status() == goal.StatusComplete {
			return ErrGoalLocked
		}
	}
	if command.Selection.Configured() {
		if err := d.runs.AdmitSelection(ctx, command.Selection); err != nil {
			return err
		}
	}
	g, err := d.beginGoal(ctx, command)
	if err != nil {
		return err
	}
	return d.replaceAndDrive(ctx, slot.Current.Version(), g, complete)
}

func (d *Driver) beginGoal(ctx context.Context, command StartCommand) (goal.Goal, error) {
	now := d.now()
	state := goal.Snapshot{SessionID: command.SessionID, ModelSelection: command.Selection, Capabilities: command.Capabilities.Normalized(), CreatedAt: now, MaxModelCalls: command.MaxModelCalls}
	incarnation, err := d.newIncarnation()
	if err != nil {
		return goal.Goal{}, err
	}
	g, changed, err := decideGoal(ctx, d.workflow, state, goalworkflow.Request{Signal: goalworkflow.Start, Objective: command.Objective}, incarnation, now)
	if err == nil && !changed {
		return goal.Goal{}, ErrWorkflowRefused
	}
	return g, err
}

func (d *Driver) Resume(ctx context.Context, target goalref.Target, caller run.Capabilities, complete operation.Reply[goal.Goal]) error {
	sessionID := target.SessionID
	release, err := d.admitCommand(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	g, err := d.loadTarget(ctx, target)
	if err != nil {
		return err
	}
	if missing := g.Capabilities().MissingFrom(caller); !missing.IsEmpty() {
		return fmt.Errorf("goals: session %q: %w", sessionID, &run.InsufficientCapabilitiesError{Missing: missing})
	}
	if g.Status() != goal.StatusPaused && g.Status() != goal.StatusBlocked {
		return goal.ErrNotResumable
	}
	if remaining, limited := g.RemainingCalls(); limited && remaining == 0 {
		return ErrBudgetExceeded
	}
	replacement, err := transition(ctx, d.workflow, g, goalworkflow.Request{Signal: goalworkflow.Resume}, g.IncarnationID(), d.now())
	if err != nil {
		return err
	}
	return d.replaceAndDrive(ctx, g.Version(), replacement, complete)
}

func (d *Driver) Stop(ctx context.Context, target goalref.Target, complete operation.Reply[goal.Goal]) error {
	sessionID := target.SessionID
	release, err := d.admitCommand(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	current, err := d.loadTarget(ctx, target)
	if err != nil {
		return err
	}
	if current.Status() == goal.StatusComplete {
		return ErrGoalLocked
	}
	if current.Status() != goal.StatusActive {
		return complete(ctx, func(tx context.Context) (goal.Goal, error) { return d.loadTarget(tx, target) })
	}
	paused, err := transition(ctx, d.workflow, current, goalworkflow.Request{Signal: goalworkflow.Stop}, current.IncarnationID(), d.now())
	if err != nil {
		return err
	}
	if paused.Status() != goal.StatusPaused {
		return ErrWorkflowRefused
	}
	if err := d.commitReplacement(ctx, current.Version(), paused, complete); err != nil {
		return err
	}
	settlement, cancel := context.WithTimeout(context.WithoutCancel(ctx), goalRunCleanupTimeout)
	defer cancel()
	d.retireDrive(settlement, sessionID)
	return nil
}

// A fresh incarnation so work admitted for the previous objective cannot decide or
// charge the replacement.
func (d *Driver) UpdateObjective(
	ctx context.Context,
	target goalref.Target, objective string,
	caller run.Capabilities,
	complete operation.Reply[goal.Goal],
) error {
	sessionID := target.SessionID
	release, err := d.admitCommand(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	current, err := d.loadTarget(ctx, target)
	if err != nil {
		return err
	}
	if current.Status() == goal.StatusComplete {
		return goal.ErrNotEditable
	}
	if current.Status() == goal.StatusActive {
		if missing := current.Capabilities().MissingFrom(caller); !missing.IsEmpty() {
			return fmt.Errorf("goals: session %q: %w", sessionID, &run.InsufficientCapabilitiesError{Missing: missing})
		}
	}
	incarnation, err := d.newIncarnation()
	if err != nil {
		return err
	}
	replacement, err := transition(ctx, d.workflow, current, goalworkflow.Request{Signal: goalworkflow.Revise, Objective: objective}, incarnation, d.now())
	if err != nil {
		return err
	}
	return d.replaceAndDrive(ctx, current.Version(), replacement, complete)
}

func (d *Driver) replaceAndDrive(ctx context.Context, expected goal.Version, replacement goal.Goal, complete operation.Reply[goal.Goal]) error {
	if err := d.commitReplacement(ctx, expected, replacement, complete); err != nil {
		return err
	}
	sessionID := replacement.SessionID()
	if replacement.Status() == goal.StatusActive {
		d.launchLocked(ctx, sessionID, replacement.IncarnationID())
	} else {
		d.retireDrive(ctx, sessionID)
	}
	return nil
}

func (d *Driver) commitReplacement(ctx context.Context, expected goal.Version, replacement goal.Goal, complete operation.Reply[goal.Goal]) error {
	change, err := goal.NewReplacement(expected, replacement)
	if err != nil {
		return err
	}
	if err := complete(ctx, func(tx context.Context) (goal.Goal, error) {
		if replacement.Status() == goal.StatusActive {
			if err := d.sessions.CheckExecution(tx, replacement.SessionID()); err != nil {
				return goal.Goal{}, err
			}
		}
		if err := d.saveReplacement(tx, change); err != nil {
			return goal.Goal{}, err
		}
		committed, ok, err := loadGoal(tx, d.goals, replacement.SessionID())
		if err != nil {
			return goal.Goal{}, err
		}
		if !ok || committed.Version() != replacement.Version() {
			return goal.Goal{}, goal.ErrStale
		}
		return committed, nil
	}); err != nil {
		return err
	}
	d.publishChange(replacement.SessionID())
	return nil
}

func (d *Driver) saveReplacement(ctx context.Context, change goal.Replacement) error {
	applied, err := d.goals.Save(ctx, change)
	if err != nil {
		return err
	}
	if !applied {
		return goal.ErrStale
	}
	return nil
}

func (d *Driver) Clear(ctx context.Context, target goalref.Target, complete operation.Reply[goal.Slot]) error {
	release, err := d.admitCommand(ctx, target.SessionID)
	if err != nil {
		return err
	}
	defer release()
	if err := complete(ctx, func(tx context.Context) (goal.Slot, error) {
		current, err := d.loadTarget(tx, target)
		if err != nil {
			return goal.Slot{}, err
		}
		if (current.Status() != goal.StatusPaused && current.Status() != goal.StatusBlocked) || !current.Snapshot().CurrentRunID.IsZero() {
			return goal.Slot{}, ErrGoalLocked
		}
		applied, err := d.goals.ClearIf(tx, target.SessionID, current.Version(), goal.Cleared, d.now())
		if err != nil {
			return goal.Slot{}, err
		}
		if !applied {
			return goal.Slot{}, goal.ErrStale
		}
		return d.Slot(tx, target.SessionID)
	}); err != nil {
		return err
	}
	d.publishChange(target.SessionID)
	d.retireDrive(ctx, target.SessionID)
	return nil
}

func matchesTarget(current goal.Goal, historyID string, target goalref.Target) bool {
	return current.SessionID() == target.SessionID && historyID == target.HistoryID && current.IncarnationID() == target.IncarnationID && current.DecisionTag() == target.Version
}

func (d *Driver) loadTarget(ctx context.Context, target goalref.Target) (goal.Goal, error) {
	slot, err := d.Slot(ctx, target.SessionID)
	if err != nil {
		return goal.Goal{}, err
	}
	if slot.HistoryID != target.HistoryID {
		return goal.Goal{}, sessions.ErrHistoryChanged
	}
	current, present := slot.Current.Goal()
	if !present || !matchesTarget(current, slot.HistoryID, target) {
		return goal.Goal{}, goal.ErrStale
	}
	return current, nil
}

func (d *Driver) Slot(ctx context.Context, sessionID identity.SessionID) (goal.Slot, error) {
	slot, err := d.goals.Slot(ctx, sessionID)
	if errors.Is(err, session.ErrNotFound) {
		return goal.Slot{}, ErrNoSession
	}
	return slot, err
}

func (d *Driver) publishChange(sessionID identity.SessionID) {
	d.invalidations.Notify(invalidation.InSession(invalidation.Goals, sessionID))
}

func (d *Driver) admitCommand(ctx context.Context, sessionID identity.SessionID) (func(), error) {
	release, err := d.mutations.acquire(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if d.tasks.Closed() {
		release()
		return nil, ErrClosed
	}
	return release, nil
}

func (d *Driver) Reconcile(ctx context.Context) error {
	all, err := d.goals.List(ctx)
	if err != nil {
		return err
	}
	for _, g := range all {
		if err := d.reconcileGoal(ctx, g); err != nil {
			return err
		}
	}
	return nil
}

func (d *Driver) reconcileGoal(ctx context.Context, g goal.Goal) error {
	release, err := d.mutations.acquireSessions(ctx, g.SessionID())
	if err != nil {
		return err
	}
	defer release()
	if drive := d.mutations.activeDrive(g.SessionID()); drive != nil && !drive.completed() {
		return nil
	}
	if err := d.settle(ctx, g.SessionID()); err != nil {
		if errors.Is(err, plugin.ErrUnavailable) {
			return nil
		}
		return err
	}
	fresh, found, err := loadGoal(ctx, d.goals, g.SessionID())
	if err != nil || !found {
		return err
	}
	g = fresh
	exists, err := d.sessions.Exists(ctx, g.SessionID())
	if err != nil {
		return err
	}
	var applied bool
	switch {
	case !exists || g.Status() == goal.StatusComplete:
		applied, err = d.goals.ClearIf(ctx, g.SessionID(), g.Version(), goal.Fulfilled, d.now())
		if err == nil && applied {
			d.publishChange(g.SessionID())
		}
	case g.Status() == goal.StatusActive:
		applied, err = d.pauseInterrupted(ctx, g)
	default:
		return nil
	}
	if err != nil || applied {
		return err
	}
	return goal.ErrStale
}

func (d *Driver) pauseInterrupted(ctx context.Context, g goal.Goal) (bool, error) {
	replacement, err := transition(ctx, d.workflow, g, goalworkflow.Request{Signal: goalworkflow.Pause, Reason: goalworkflow.GoalReasonPursuitInterrupted}, g.IncarnationID(), d.now())
	if errors.Is(err, plugin.ErrUnavailable) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	change, err := goal.NewReplacement(g.Version(), replacement)
	if err != nil {
		return false, err
	}
	applied, err := d.goals.Save(ctx, change)
	if err == nil && applied {
		d.publishChange(g.SessionID())
	}
	return applied, err
}

func (d *Driver) BeginShutdown() {
	release := d.mutations.acquireAll()
	defer release()
	d.tasks.Cancel()
}

func (d *Driver) AwaitShutdown(ctx context.Context) error {
	return d.tasks.Wait(ctx)
}
