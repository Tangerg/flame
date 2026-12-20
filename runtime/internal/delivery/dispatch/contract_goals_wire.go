package dispatch

import (
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func registerGoalConditions(s *Shapes) {

	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.Goal](),
		Rules: []ConditionalRule{{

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
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GoalTarget](), Constraints: append(goalIncarnationIdentity("goalId"), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})})
	limit := FieldConstraint{Field: "maxModelCalls", Kind: ConstraintPositive}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Goal](), Constraints: []FieldConstraint{objective, limit}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GoalUsage](), Constraints: []FieldConstraint{wideField("runs"), wideField("calls")}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GoalEnd](), Constraints: goalIncarnationIdentity("goalId")})
	nonEmpty[protocol.GoalSlot](s, "version")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartGoalRequest](), Constraints: []FieldConstraint{objective, limit, {Field: "maxModelCalls", Kind: ConstraintMaximum, Limit: protocol.MaximumExactJSONInteger}, {Field: "slotVersion", Kind: ConstraintNonEmpty}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ReviseGoalRequest](), Constraints: []FieldConstraint{objective}})
}

func goalIncarnationIdentity(field string) []FieldConstraint {
	return append([]FieldConstraint{{Field: field, Kind: ConstraintNonEmpty}}, boundedIdentity(field, goalref.MaximumIncarnationCharacters)...)
}
