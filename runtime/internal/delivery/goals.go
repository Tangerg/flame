package delivery

import (
	"reflect"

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
	registry.query(MethodMeta{Name: goalsGet, GoName: "GetGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged},
		CapabilityRules: requires(protocol.FeatureGoals)}, (*Handler).GetGoal)

	registry.command(MethodMeta{Name: goalsStart, GoName: "StartGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalExists, protocol.ErrGoalStale, protocol.ErrGoalLocked, protocol.ErrWorkflowUnavailable, protocol.ErrWorkflowRefused, protocol.ErrBudgetExceeded, protocol.ErrSessionBusy},
		CapabilityRules: requires(protocol.FeatureGoals), Result: reflect.TypeFor[*protocol.Goal](),
	}, atomicReplay((*Handler).commitStartGoal))

	registry.command(MethodMeta{Name: goalsRevise, GoName: "ReviseGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrGoalLocked, protocol.ErrWorkflowUnavailable, protocol.ErrWorkflowRefused},
		CapabilityRules: requires(protocol.FeatureGoals), Result: reflect.TypeFor[*protocol.Goal](),
	}, atomicReplay((*Handler).commitReviseGoal))

	registry.command(MethodMeta{Name: goalsClear, GoName: "ClearGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrGoalLocked},
		CapabilityRules: requires(protocol.FeatureGoals), Result: reflect.TypeFor[*protocol.GoalSlot](),
	}, atomicReplay((*Handler).commitClearGoal))

	registry.command(MethodMeta{Name: goalsStop, GoName: "StopGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrGoalLocked, protocol.ErrWorkflowUnavailable, protocol.ErrWorkflowRefused},
		CapabilityRules: requires(protocol.FeatureGoals), Result: reflect.TypeFor[*protocol.Goal](),
	}, atomicReplay((*Handler).commitStopGoal))

	registry.command(MethodMeta{Name: goalsResume, GoName: "ResumeGoal", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrGoalStale, protocol.ErrNotResumable, protocol.ErrWorkflowUnavailable, protocol.ErrWorkflowRefused, protocol.ErrBudgetExceeded},
		CapabilityRules: requires(protocol.FeatureGoals), Result: reflect.TypeFor[*protocol.Goal](),
	}, atomicReplay((*Handler).commitResumeGoal))

}
