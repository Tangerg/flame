package dispatch

import (
	"github.com/Tangerg/flame/packages/go-sdk/goalworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
)

func registerGoalConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.StartGoalRequest](), Rules: modelSelectionRules()})

	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.Goal](),
		Rules: []ConditionalRule{{
			Required: []string{"createdAt", "updatedAt"},
		}, {
			When:      whenEquals("status", string(protocol.GoalActive)),
			Forbidden: []string{"reason"},
		}, {
			When:      whenEquals("status", string(protocol.GoalCompleting)),
			Forbidden: []string{"reason"},
		}, {
			When:          whenEquals("status", string(protocol.GoalPaused)),
			Required:      []string{"reason"},
			AllowedValues: []AllowedValueSet{{Field: "reason.code", Values: append(goalworkflow.PauseReasonsWithoutOutcome(), string(goalworkflow.GoalReasonRunNotCompleted))}},
		}, {
			When:          whenEquals("status", string(protocol.GoalBlocked)),
			Required:      []string{"reason"},
			AllowedValues: []AllowedValueSet{{Field: "reason.code", Values: []string{string(goalworkflow.GoalReasonBlockedByModel)}}},
		}},
	})
	goalReasonRules := []ConditionalRule{
		{
			When:          whenEquals("code", string(goalworkflow.GoalReasonRunNotCompleted)),
			Required:      []string{"runOutcome"},
			Forbidden:     []string{"explanation"},
			AllowedValues: []AllowedValueSet{{Field: "runOutcome", Values: runoutcome.UnsuccessfulValues()}},
		}, {
			When:      whenEquals("code", string(goalworkflow.GoalReasonBlockedByModel)),
			Required:  []string{"explanation"},
			Forbidden: []string{"runOutcome"},
		},
	}
	for _, code := range goalworkflow.PauseReasonsWithoutOutcome() {
		goalReasonRules = append(goalReasonRules, ConditionalRule{
			When:      whenEquals("code", code),
			Forbidden: []string{"runOutcome", "explanation"},
		})
	}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.GoalReason](), Rules: goalReasonRules})
}

func registerGoalValues(s *Shapes) {
	const nonBlankObjective = `\S`
	objective := FieldConstraint{Field: "objective", Kind: ConstraintPattern, Value: nonBlankObjective}
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.GoalTarget](),
		Constraints: append(requiredResourceIdentity("sessionId"), goalIncarnationIdentity("incarnationId")...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.Goal](),
		Constraints: append([]FieldConstraint{objective}, modelSelectionIdentities()...),
	})
	nonNegative[protocol.GoalUsage](s, "runs", "costUsd", "steps")
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.StartGoalRequest](),
		Constraints: append(append(append(requiredResourceIdentity("sessionId"), objective),
			goalIncarnationIdentity("replaceIncarnationId")...), modelSelectionIdentities()...),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetGoalRequest](), Constraints: requiredResourceIdentity("sessionId")})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.UpdateGoalRequest](),
		Constraints: []FieldConstraint{objective},
	})
}

func goalIncarnationIdentity(field string) []FieldConstraint {
	return append([]FieldConstraint{{Field: field, Kind: ConstraintNonEmpty}}, boundedIdentity(field, goalref.MaximumIncarnationCharacters)...)
}
