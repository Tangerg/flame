package dispatch

import (
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerRequestUnions(s *Shapes) {
	header := []string{"id", "sessionId", "historyId", "rootRunId", "runId", "itemId", "createdAt", "answer", "requiredCount"}
	variant := func(kind protocol.RequestKind, paths ...string) VariantSpec {
		return VariantSpec{Tag: string(kind), Required: append(slices.Clone(header), paths...)}
	}
	question := variant(protocol.RequestQuestion, "options.fields")
	question.Optional = []string{"options.asker"}
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Request](), Variants: []VariantSpec{
		variant(protocol.RequestApproval, "options.proposal", "options.editableFields", "options.remember"),
		question,
		variant(protocol.RequestPlanReview, "options.plan"),
		variant(protocol.RequestUnavailable),
	}})
	s.union(UnionSpec{Discriminator: "decision", GoType: typeOf[protocol.Answer](), Variants: []VariantSpec{
		{Tag: string(protocol.DecisionAllow), Required: []string{"requestId"}, Optional: []string{"preview"}},
		{Tag: string(protocol.DecisionDeny), Required: []string{"requestId"}, Optional: []string{"preview", "reason"}},
		{Tag: string(protocol.DecisionAnswer), Required: []string{"requestId", "values"}},
		{Tag: string(protocol.DecisionDecline), Required: []string{"requestId"}},
		{Tag: string(protocol.DecisionApprovePlan), Required: []string{"requestId"}},
		{Tag: string(protocol.DecisionRequestChanges), Required: []string{"requestId", "reason"}},
		{Tag: string(protocol.DecisionRejectPlan), Required: []string{"requestId"}, Optional: []string{"reason"}},
	}})
	resolved := []ConditionalRule{{When: whenEquals("resolvedBy", string(protocol.ResolvedByOwner)), Required: []string{"decision"}}}
	for _, by := range []protocol.ResolvedBy{protocol.ResolvedByTimeout, protocol.ResolvedByCancel, protocol.ResolvedBySuperseded} {
		resolved = append(resolved, ConditionalRule{When: whenEquals("resolvedBy", string(by)), Forbidden: []string{"decision", "values", "reason"}})
	}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Resolution](), Rules: resolved})
	nonEmpty[protocol.GetRequestRequest](s, "requestId")
	nonEmpty[protocol.PreviewRequest](s, "requestId", "condition")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RespondRunRequest](), Constraints: []FieldConstraint{
		{Field: "rootRunId", Kind: ConstraintNonEmpty},
		{Field: "condition", Kind: ConstraintNonEmpty},
		{Field: "answers", Kind: ConstraintNonEmptyItems},
		{Field: "answers", Kind: ConstraintMaxItems, Limit: protocol.MaxAnswerBatch},
		{Field: "input", Kind: ConstraintNonEmptyItems},
	}})
}
