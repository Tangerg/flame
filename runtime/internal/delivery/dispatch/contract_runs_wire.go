package dispatch

import (
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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
			{Tag: string(protocol.CancellationAlreadyEnded), Required: []string{"runId", "outcome"}},
		},
	})

	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Outcome](), Variants: []VariantSpec{
		{Tag: string(runoutcome.Completed)},
		{Tag: string(runoutcome.TimedOut)},
		{Tag: string(runoutcome.Failed), Required: []string{"problem"}},
		{Tag: string(runoutcome.Canceled), Optional: []string{"detail"}},
		{Tag: string(runoutcome.Lost), Required: []string{"lossReason"}, Optional: []string{"detail"}},
	}})
}

func registerRunValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Run](), Constraints: []FieldConstraint{
		wideField("ordinal"),
		{Field: "openingKeyDigest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartTarget](), Constraints: append(resourceIDs("sessionId", "historyId"), FieldConstraint{Field: "condition", Kind: ConstraintNonEmpty})})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Started](), Constraints: resourceIDs("runId", "userItemId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.StartRunRequest](), Constraints: []FieldConstraint{{Field: "input", Kind: ConstraintNonEmptyItems}}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.CompactSessionRequest](), Constraints: []FieldConstraint{
		{Field: "condition", Kind: ConstraintNonEmpty},
		{Field: "direction", Kind: ConstraintMaxLength, Limit: run.MaxCompactionDirectionCharacters},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.CompactionStarted](), Constraints: resourceIDs("runId")})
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
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetRunRequest](), Constraints: resourceIDs("runId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RunSettings](), Constraints: []FieldConstraint{{Field: "maxModelCalls", Kind: ConstraintPositive}}})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.CancelRunRequest](),
		Constraints: append(resourceIDs("runId"), []FieldConstraint{
			{Field: "condition", Kind: ConstraintNonEmpty},
			{Field: "reason", Kind: ConstraintMaxLength, Limit: runs.MaxCancellationReasonCharacters},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SteerRunRequest](),
		Constraints: append(resourceIDs("rootRunId"), []FieldConstraint{
			{Field: "condition", Kind: ConstraintNonEmpty},
			{Field: "input", Kind: ConstraintNonEmptyItems},
		}...),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Delivery](), Constraints: resourceIDs("userItemId", "rootRunId")})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ListRunsRequest](),
		Constraints: append(resourceIDs("sessionId", "historyId", "rootRunId", "parentRunId"),
			FieldConstraint{Field: "status", Kind: ConstraintNonEmptyItems},
			FieldConstraint{Field: "status", Kind: ConstraintUniqueItems},
		),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListRequestsRequest](), Constraints: resourceIDs("sessionId", "historyId", "rootRunId")})
	for _, typ := range []reflect.Type{typeOf[protocol.ListRunsRequest](), typeOf[protocol.ListRequestsRequest]()} {
		s.constraint(ObjectConstraintSpec{GoType: typ, Rules: []ConditionalRule{
			{When: whenPresent("historyId"), Required: []string{"sessionId"}},
		}})
	}
}
