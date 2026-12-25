package terminal

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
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
		subject: "the goal",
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
	const title = "Session goal"
	current := slot.Current
	if current == nil {
		if last := slot.Last; last != nil {
			return paragraphDocument(title, "", []string{"This session has no goal now.", "The last one was " + string(last.Cause) + " after " + cmp.Or(goalUsageLabel(last.Used, format.Amount), "no runs") + "."})
		}
		return paragraphDocument(title, "", []string{"This session has no goal. Start one with /goal-start <objective>."})
	}
	facts := []string{string(current.Status)}
	if used := goalUsageLabel(current.Used, format.Amount); used != "" {
		facts = append(facts, used)
	}
	if selection := current.Model; selection != nil {
		facts = append(facts, selection.Provider+"/"+selection.Model)
		if selection.ReasoningEffort != "" {
			facts = append(facts, selection.ReasoningEffort+" reasoning")
		}
	}
	document := paragraphDocument(title, strings.Join(facts, format.Separator), []string{current.Objective})
	var stopped []string
	if current.Reason != nil {
		stopped = append(stopped, goalReason(*current.Reason))
	}
	if current.Actions.Resume {
		stopped = append(stopped, "/goal-resume to continue")
	}
	if len(stopped) > 0 {
		document.Sections = append(document.Sections, toolSection{Title: "Why it stopped", Style: toolSectionParagraph, Text: strings.Join(stopped, "\n")})
	}
	return document
}

func goalReason(reason protocol.GoalReason) string {
	if explanation := strings.TrimSpace(reason.Explanation); explanation != "" {
		return explanation
	}
	switch reason.Code {
	case goalworkflow.GoalReasonStoppedByUser:
		return "Stopped at your request"
	case goalworkflow.GoalReasonPursuitInterrupted:
		return "Flame was interrupted while working on it"
	case goalworkflow.GoalReasonRunStartFailed:
		return "A new run could not start"
	case goalworkflow.GoalReasonAwaitingInput:
		// The Goal stays paused after the answer, until the user resumes it.
		return "It needed your answer or approval"
	case goalworkflow.GoalReasonTerminalOutcomeMissing:
		return "The last run has no recorded outcome"
	case goalworkflow.GoalReasonBlockedByModel:
		return "The agent reported that it can't continue"
	case goalworkflow.GoalReasonRunNotCompleted:
		switch reason.RunOutcome {
		case runoutcome.Canceled:
			return "The last run was stopped"
		case runoutcome.TimedOut:
			return "The last run ran out of time"
		case runoutcome.Lost:
			return "The last run was interrupted and could not continue"
		}
		return "The last run failed"
	}
	return string(reason.Code)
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
	return g.changeGoal(wording{doing: "starting the goal", done: "started the goal", do: "start the goal"}, func(ctx context.Context) error {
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
	return g.changeGoal(wording{doing: "changing the goal", done: "changed the goal", do: "change the goal"}, func(ctx context.Context) error {
		return g.service.ReviseGoal(ctx, update)
	})
}

func (g *goalScreens) ClearGoal() error {
	return g.changeShownGoal(wording{doing: "clearing the goal", done: "cleared the goal", do: "clear the goal"}, g.service.ClearGoal)
}

func (g *goalScreens) StopGoal() error {
	return g.changeShownGoal(wording{doing: "stopping the goal", done: "stopped the goal", do: "stop the goal"}, g.service.StopGoal)
}

var errNoDisplayedGoal = errors.New("no Goal is displayed for the current session")

func (g *goalScreens) selectedGoal() (protocol.GoalTarget, bool) {
	current := g.header.goal
	if current == nil || current.SessionKey != g.session.current.Key() {
		return protocol.GoalTarget{}, false
	}
	return current.GoalTarget, true
}

func (g *goalScreens) changeShownGoal(text wording, change func(context.Context, protocol.GoalTarget) error) error {
	target, ok := g.selectedGoal()
	if !ok {
		return errNoDisplayedGoal
	}
	return g.changeGoal(text, func(ctx context.Context) error { return change(ctx, target) })
}

func (g *goalScreens) ResumeGoal() error {
	return g.changeShownGoal(wording{doing: "resuming the goal", done: "resumed the goal", do: "resume the goal"}, g.service.ResumeGoal)
}

func (g *goalScreens) changeGoal(text wording, change func(context.Context) error) error {
	started := g.tasks.announcing(g, text.doing).admissionMutation(goalOperation, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, change(ctx)
	}, func(_ struct{}, err error) {
		if err != nil {
			warnFailed(g, text.do, err)
			return
		}
		g.tell(text.done)
	})
	if !started {
		return goalOperation.busy()
	}
	return nil
}
