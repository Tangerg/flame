package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) commitReviseGoal(ctx context.Context, in protocol.ReviseGoalRequest, outcome atomicOutcome) error {
	target, parseErr := goalTargetParameter(in.GoalTarget)
	if parseErr != nil {
		return parseErr
	}
	caller := h.runCapabilities()
	return wireGoalError(h.Goals.UpdateObjective(ctx, target, in.Objective, caller, outcome.goal(in.HistoryID)))
}

func (h *handler) commitClearGoal(ctx context.Context, in protocol.GoalTarget, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(result goal.Slot) ([]byte, error) {
		view, err := presentGoalSlot(result)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, view)
	})
	target, err := goalTargetParameter(in)
	if err != nil {
		return err
	}
	return wireGoalError(h.Goals.Clear(ctx, target, reply))
}

func (h *handler) commitStartGoal(ctx context.Context, in protocol.StartGoalRequest, outcome atomicOutcome) error {
	sessionID, parseErr := sessionParameter(in.SessionID)
	if parseErr != nil {
		return parseErr
	}
	command := goals.StartCommand{
		SessionID: sessionID, HistoryID: in.HistoryID, SlotVersion: in.SlotVersion,
		Objective: in.Objective, Capabilities: h.runCapabilities(),
	}
	if in.MaxModelCalls != nil {
		command.MaxModelCalls = *in.MaxModelCalls
	}
	if in.Replace != nil {
		target, err := goalTargetParameter(*in.Replace)
		if err != nil {
			return err
		}
		command.Replace = &target
	}
	if choice := in.Model; choice != nil {
		selection, err := selectionFromWire(*choice)
		if err != nil {
			return err
		}
		command.Selection = selection
	}
	return wireGoalError(h.Goals.Start(ctx, command, outcome.goal(in.HistoryID)))
}

func (h *handler) GetGoal(ctx context.Context, in protocol.SessionKey) (*protocol.GoalSlot, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	slot, err := h.Goals.Slot(ctx, id)
	if err != nil {
		return nil, wireGoalError(err)
	}
	if slot.HistoryID != in.HistoryID {
		return nil, protocol.ErrHistoryChanged
	}
	return presentGoalSlot(slot)
}

func (h *handler) commitStopGoal(ctx context.Context, in protocol.GoalTarget, outcome atomicOutcome) error {
	target, err := goalTargetParameter(in)
	if err != nil {
		return err
	}
	return wireGoalError(h.Goals.Stop(ctx, target, outcome.goal(in.HistoryID)))
}

func (h *handler) commitResumeGoal(ctx context.Context, in protocol.GoalTarget, outcome atomicOutcome) error {
	target, parseErr := goalTargetParameter(in)
	if parseErr != nil {
		return parseErr
	}
	caller := h.runCapabilities()
	return wireGoalError(h.Goals.Resume(ctx, target, caller, outcome.goal(in.HistoryID)))
}

func goalTargetParameter(in protocol.GoalTarget) (goalref.Target, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return goalref.Target{}, err
	}
	incarnation, err := goalref.ParseIncarnation(in.GoalID)
	if err != nil {
		return goalref.Target{}, protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return goalref.Target{SessionID: sessionID, HistoryID: in.HistoryID, IncarnationID: incarnation, Version: in.Version}, nil
}

func (o atomicOutcome) goal(historyID string) operation.Reply[goal.Goal] {
	return atomicReply(o.complete, func(result goal.Goal) ([]byte, error) {
		view, err := presentGoal(result, historyID)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(o.method, view)
	})
}

func wireGoalError(err error) error {
	if err == nil {
		return nil
	}
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return capabilityGap(uncovered.Missing)
	}
	if unavailable, known := modelSelectionFailure(err); known {
		return unavailable
	}
	switch {
	case errors.Is(err, sessions.ErrUnresolvedHistory), errors.Is(err, sessions.ErrMaintenancePending), errors.Is(err, project.ErrArchived):
		return wireRunStartError(err)
	case errors.Is(err, goals.ErrNoSession):
		return protocol.ErrNotFound
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, goals.ErrGoalExists):
		return protocol.ErrGoalExists
	case errors.Is(err, goal.ErrStale):
		return protocol.ErrGoalStale
	case errors.Is(err, goals.ErrGoalLocked), errors.Is(err, goal.ErrNotEditable):
		return protocol.ErrGoalLocked
	case errors.Is(err, goal.ErrNotResumable):
		return protocol.ErrNotResumable
	case errors.Is(err, goal.ErrBudgetExceeded):
		return protocol.ErrBudgetExceeded
	case errors.Is(err, goals.ErrWorkflowRefused), errors.Is(err, goal.ErrInvalid):
		return protocol.ErrPluginRefused
	case errors.Is(err, goal.ErrObjectiveRequired), flamemodel.IsInvalid(err):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	default:
		return wirePluginProviderError(wireModelError(err), protocol.ErrPluginRefused)
	}
}

func presentGoalUsage(used goal.Usage) protocol.GoalUsage {
	return protocol.GoalUsage{Runs: used.Runs, UsageSummary: presentUsage(used.Summary)}
}

func presentGoalSlot(slot goal.Slot) (*protocol.GoalSlot, error) {
	view := &protocol.GoalSlot{Version: slot.Tag()}
	if g, ok := slot.Current.Goal(); ok {
		current, err := presentGoal(g, slot.HistoryID)
		if err != nil {
			return nil, err
		}
		view.Current = current
	}
	if last := slot.Last; last != nil {
		view.Last = &protocol.GoalEnd{GoalID: last.IncarnationID.String(), Author: presentChoice(last.Author), EndedAt: last.EndedAt, Cause: protocol.GoalEndCause(last.Cause), Used: presentGoalUsage(last.Used)}
	}
	return view, nil
}

func presentGoal(g goal.Goal, historyID string) (*protocol.Goal, error) {
	status, ok := presentGoalStatus(g.Status())
	if !ok {
		return nil, fmt.Errorf("delivery: unsupported goal status %q", g.Status())
	}
	snapshot := g.Snapshot()
	result := &protocol.Goal{
		Actions: protocol.GoalActions{
			Stop: g.CanStop(), Resume: g.CheckResume() == nil, Clear: g.CanClear(),
			Revise: g.CanChangeObjective(), Replace: g.CanChangeObjective(),
		},
		GoalTarget: protocol.GoalTarget{SessionKey: protocol.SessionKey{SessionID: g.SessionID().String(), HistoryID: historyID}, GoalID: g.IncarnationID().String(), Version: g.DecisionTag()},
		Author:     presentChoice(snapshot.Author), Objective: g.Objective(), Status: status, Reason: presentGoalReason(g.Reason()), Used: presentGoalUsage(g.Used()),
		MaxModelCalls: snapshot.MaxModelCalls, CurrentRunID: snapshot.CurrentRunID.String(), CreatedAt: g.CreatedAt(), UpdatedAt: g.UpdatedAt(),
	}
	if snapshot.ModelSelection.Configured() {
		result.Model = new(presentSessionModel(snapshot.ModelSelection))
	}
	return result, nil
}

func presentGoalStatus(status goal.Status) (protocol.GoalStatus, bool) {
	switch status {
	case goal.StatusActive:
		return protocol.GoalActive, true
	case goal.StatusPaused:
		return protocol.GoalPaused, true
	case goal.StatusBlocked:
		return protocol.GoalBlocked, true
	case goal.StatusComplete:
		return protocol.GoalCompleting, true
	default:
		return "", false
	}
}

func presentGoalReason(reason goal.Reason) *protocol.GoalReason {
	if reason.IsNone() {
		return nil
	}
	presented := &protocol.GoalReason{Code: reason.Code()}
	if outcome, ok := reason.RunOutcome(); ok {
		presented.RunOutcome = outcome
	}
	if explanation, ok := reason.Explanation(); ok {
		presented.Explanation = explanation
	}
	return presented
}
