package terminal

import (
	"cmp"
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type goalScreens struct {
	screenHost
	service Goals
	options *authoring.RunOptions
	header  *sessionHeader
}

func (g *goalScreens) ShowGoal() {
	g.reader.show(g.goalReaderQuery())
}

func (g *goalScreens) goalReaderQuery() *readerQuery {
	key := g.session.current.Key()
	return &readerQuery{
		status:  "loading session goal",
		follows: func(event protocol.CatalogEvent) bool { return goalInvalidationAffectsSession(event, key.SessionID) },
		read: func(ctx context.Context) (readerDocument, error) {
			slot, err := g.service.GetGoal(ctx, key)
			if err != nil {
				return readerDocument{}, err
			}
			return goalDocument(slot), nil
		},
	}
}

func goalDocument(slot protocol.GoalSlot) readerDocument {
	current := slot.Current
	if current == nil {
		if last := slot.Last; last != nil {
			return paragraphDocument("Session goal", noneLabel, []string{"Last goal · " + string(last.Cause), goalUsageLabel(last.Used, format.Amount)})
		}
		return paragraphDocument("Session goal", noneLabel, []string{"No autonomous goal is active or paused for this session."})
	}
	lines := []string{
		"objective  " + current.Objective,
		"status     " + string(current.Status),
		"used       " + cmp.Or(goalUsageLabel(current.Used, format.Amount), "no cost yet"),
	}
	model := "runtime default"
	if selection := current.Model; selection != nil {
		model = selection.Provider + "/" + selection.Model
		if selection.ReasoningEffort != "" {
			model += " · reasoning " + selection.ReasoningEffort
		}
	}
	lines = append(lines, "model      "+model)
	if current.Reason != nil {
		reason := string(current.Reason.Code)
		if current.Reason.RunOutcome != "" {
			reason += " · run " + string(current.Reason.RunOutcome)
		}
		if current.Reason.Explanation != "" {
			reason += format.Separator + current.Reason.Explanation
		}
		lines = append(lines, "reason     "+reason)
	}
	return paragraphDocument("Session goal", string(current.Status), lines)
}

func (g *goalScreens) StartGoal(objective string) error {
	start := protocol.StartGoalRequest{SessionKey: g.session.current.Key(), Objective: objective}
	if g.options.Model != "" {
		start.Model = &protocol.SessionModel{Provider: g.options.Provider, Model: g.options.Model, ReasoningEffort: g.options.ReasoningEffort}
	}
	if g.options.MaxModelCalls > 0 {
		start.MaxModelCalls = new(g.options.MaxModelCalls)
	}
	if selected, ok := g.selectedGoal(); ok {
		start.Replace = &selected
	}
	return g.changeGoal("starting session goal", "goal · start accepted", func(ctx context.Context) error {
		slot, err := g.service.GetGoal(ctx, start.SessionKey)
		if err != nil {
			return err
		}
		start.SlotVersion = slot.Version
		return g.service.StartGoal(ctx, start)
	})
}

func (g *goalScreens) UpdateGoal(objective string) error {
	target, ok := g.selectedGoal()
	if !ok {
		return errNoDisplayedGoal
	}
	update := protocol.ReviseGoalRequest{GoalTarget: target, Objective: objective}
	return g.changeGoal("updating session goal", "goal · update accepted", func(ctx context.Context) error {
		return g.service.ReviseGoal(ctx, update)
	})
}

func (g *goalScreens) ClearGoal() error {
	return g.acknowledgeGoalChange("clearing session goal", "goal · cleared", g.service.ClearGoal)
}

func (g *goalScreens) StopGoal() error {
	return g.acknowledgeGoalChange("stopping session goal", "goal · stop accepted", g.service.StopGoal)
}

var errNoDisplayedGoal = errors.New("no Goal is displayed for the current session")

func (g *goalScreens) selectedGoal() (protocol.GoalTarget, bool) {
	current := g.header.goal
	if current == nil || current.SessionKey != g.session.current.Key() {
		return protocol.GoalTarget{}, false
	}
	return current.GoalTarget, true
}

func (g *goalScreens) acknowledgeGoalChange(label, accepted string, change func(context.Context, protocol.GoalTarget) error) error {
	target, ok := g.selectedGoal()
	if !ok {
		return errNoDisplayedGoal
	}
	return g.changeGoal(label, accepted, func(ctx context.Context) error { return change(ctx, target) })
}

func (g *goalScreens) ResumeGoal() error {
	return g.acknowledgeGoalChange("resuming session goal", "goal · resume accepted", g.service.ResumeGoal)
}

func (g *goalScreens) changeGoal(label, accepted string, change func(context.Context) error) error {
	presentation := g.session.context
	g.status.notify(label)
	started := g.tasks.admissionMutation(goalOperation, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, change(ctx)
	}, func(_ struct{}, err error) {
		if err != nil {
			g.message(label + " failed: " + err.Error())
			return
		}
		if g.session.context.current(presentation) {
			g.ShowGoal()
		}
		g.status.notify(accepted)
	})
	if !started {
		return goalOperation.busy()
	}
	return nil
}
