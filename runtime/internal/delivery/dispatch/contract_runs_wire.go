package dispatch

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func registerRunUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.StartTarget](), Variants: []VariantSpec{
		{Tag: string(protocol.StartExisting), Required: []string{"sessionId", "historyId", "condition"}},
		{Tag: string(protocol.StartNew), Required: []string{"opening"}},
	}})

	s.union(UnionSpec{Discriminator: "state",
		GoType: typeOf[protocol.Cancellation](),
		Variants: []VariantSpec{
			{Tag: string(protocol.CancellationRequested), Required: []string{"runId"}},
			{Tag: string(protocol.CancellationAlreadyStopping), Required: []string{"runId"}},
			{Tag: string(protocol.CancellationAlreadyEnded), Required: []string{"runId", "outcome"}},
		},
	})

	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Outcome](), Variants: []VariantSpec{
		{Tag: string(runoutcome.Completed), Required: []string{"unresolved"}},
		{Tag: string(runoutcome.TimedOut), Required: []string{"unresolved", "problem"}},
		{Tag: string(runoutcome.Failed), Required: []string{"unresolved", "problem"}},
		{Tag: string(runoutcome.Canceled), Required: []string{"unresolved"}, Optional: []string{"detail"}},
		{Tag: string(runoutcome.Lost), Required: []string{"unresolved", "lossReason"}, Optional: []string{"detail"}},
	}})
}

func registerRunValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartTarget](), Constraints: slices.Concat(
		requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId"), []FieldConstraint{{Field: "condition", Kind: ConstraintNonEmpty}},
	)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Started](), Constraints: slices.Concat(
		requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId"), requiredResourceIdentity("runId"), requiredResourceIdentity("userItemId"),
	)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartRunRequest](), Constraints: []FieldConstraint{{Field: "input", Kind: ConstraintNonEmptyItems}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Restrictions](), Constraints: []FieldConstraint{{Field: "maxModelCalls", Kind: ConstraintPositive}}})

	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.GenerationParams](),
		Constraints: []FieldConstraint{
			{Field: "temperature", Kind: ConstraintNonNegative},
			{Field: "temperature", Kind: ConstraintMaximum, Limit: 2},
			{Field: "maxOutputTokens", Kind: ConstraintPositive},
			{Field: "topP", Kind: ConstraintNonNegative},
			{Field: "topP", Kind: ConstraintMaximum, Limit: 1},
			{Field: "stop", Kind: ConstraintNonEmptyItems},
			{Field: "stop", Kind: ConstraintUniqueItems},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.QuestionField](),
		Constraints: []FieldConstraint{
			{Field: "prompt", Kind: ConstraintPattern, Value: `\S`},
			{Field: "header", Kind: ConstraintMaxLength, Limit: transcript.MaximumQuestionHeaderCharacters},
			{Field: "options", Kind: ConstraintMinItems, Limit: questioncontract.MinimumOptions},
			{Field: "options", Kind: ConstraintMaxItems, Limit: questioncontract.MaximumOptions},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.QuestionOption](),
		Constraints: []FieldConstraint{
			{Field: "label", Kind: ConstraintPattern, Value: `\S`},
		},
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetRunRequest](), Constraints: append(append(requiredResourceIdentity("runId"), requiredResourceIdentity("sessionId")...), requiredResourceIdentity("historyId")...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RunSettings](), Constraints: []FieldConstraint{{Field: "maxModelCalls", Kind: ConstraintPositive}}})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.CancelRunRequest](),
		Constraints: append(append(append(requiredResourceIdentity("runId"), requiredResourceIdentity("sessionId")...), requiredResourceIdentity("historyId")...), []FieldConstraint{
			{Field: "condition", Kind: ConstraintNonEmpty},
			{Field: "reason", Kind: ConstraintMaxLength, Limit: runs.MaxCancellationReasonCharacters},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SteerRunRequest](),
		Constraints: append(requiredResourceIdentity("rootRunId"), []FieldConstraint{
			{Field: "condition", Kind: ConstraintNonEmpty},
			{Field: "input", Kind: ConstraintNonEmptyItems},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Delivery](), Constraints: append(requiredResourceIdentity("userItemId"), requiredResourceIdentity("rootRunId")...)})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ListRunsRequest](),
		Constraints: append(append(append(append(resourceIdentity("sessionId"), resourceIdentity("historyId")...), resourceIdentity("rootRunId")...), resourceIdentity("parentRunId")...), []FieldConstraint{
			{Field: "status", Kind: ConstraintNonEmptyItems},
			{Field: "status", Kind: ConstraintUniqueItems},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.ListRequestsRequest](),
		Constraints: append(resourceIdentity("sessionId"), resourceIdentity("rootRunId")...),
	})
}
