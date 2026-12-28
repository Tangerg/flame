package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	goalsGet    Name = "goals.get"
	goalsStart  Name = "goals.start"
	goalsRevise Name = "goals.revise"
	goalsClear  Name = "goals.clear"
	goalsStop   Name = "goals.stop"
	goalsResume Name = "goals.resume"
)

func registerGoals(registry *Registry) {
	activationErrors := []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrPluginRefused,
		protocol.ErrSessionBusy, protocol.ErrEffectUnresolved, protocol.ErrBindingInvalid,
	}
	registry.query(MethodMeta{Name: goalsGet, GoName: "GetGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged},
		CapabilityRules: requires(protocol.FeatureGoals)}, (*Handler).GetGoal)

	registry.command[*protocol.Goal](MethodMeta{Name: goalsStart, GoName: "StartGoal", Errors: append(activationErrors, protocol.ErrGoalExists, protocol.ErrGoalLocked, protocol.ErrBudgetExceeded, protocol.ErrModelUnavailable),
		CapabilityRules: requires(protocol.FeatureGoals),
	}, atomicReplay((*Handler).commitStartGoal))

	registry.command[*protocol.Goal](MethodMeta{Name: goalsRevise, GoName: "ReviseGoal", Errors: append(activationErrors, protocol.ErrGoalLocked),
		CapabilityRules: requires(protocol.FeatureGoals),
	}, atomicReplay((*Handler).commitReviseGoal))

	registry.command[*protocol.GoalSlot](MethodMeta{Name: goalsClear, GoName: "ClearGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrGoalLocked},
		CapabilityRules: requires(protocol.FeatureGoals),
	}, atomicReplay((*Handler).commitClearGoal))

	registry.command[*protocol.Goal](MethodMeta{Name: goalsStop, GoName: "StopGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrGoalLocked, protocol.ErrPluginRefused},
		CapabilityRules: requires(protocol.FeatureGoals),
	}, atomicReplay((*Handler).commitStopGoal))

	registry.command[*protocol.Goal](MethodMeta{Name: goalsResume, GoName: "ResumeGoal", Errors: append(activationErrors, protocol.ErrNotResumable, protocol.ErrBudgetExceeded),
		CapabilityRules: requires(protocol.FeatureGoals),
	}, atomicReplay((*Handler).commitResumeGoal))

}
