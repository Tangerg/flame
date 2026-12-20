package dispatch

import (
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerRequestUnions(s *Shapes) {
	header := []string{"id", "sessionId", "historyId", "rootRunId", "runId", "itemId", "createdAt", "prompt", "answer", "requiredCount"}
	variant := func(kind protocol.RequestKind, paths ...string) VariantSpec {
		return VariantSpec{Tag: string(kind), Required: append(slices.Clone(header), paths...), Optional: []string{"expiresAt"}}
	}
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Request](), Variants: []VariantSpec{
		variant(protocol.RequestApproval, "options.proposal", "options.editablePaths", "options.allowed", "options.remember"),
		variant(protocol.RequestQuestion, "options.fields", "options.canDecline"),
		variant(protocol.RequestPlanReview, "options.plan", "options.digest", "options.allowed"),
		variant(protocol.RequestUnavailable, "options.reason", "options.canReadDetail"),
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
	nonEmpty[protocol.GetRequestRequest](s, "requestId")
	nonEmpty[protocol.OpenSetRequest](s, "rootRunId")
	nonEmpty[protocol.PreviewRequest](s, "requestId", "condition")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RespondRunRequest](), Constraints: []FieldConstraint{
		{Field: "rootRunId", Kind: ConstraintNonEmpty},
		{Field: "condition", Kind: ConstraintNonEmpty},
		{Field: "answers", Kind: ConstraintNonEmptyItems},
		{Field: "answers", Kind: ConstraintMaxItems, Limit: protocol.MaxAnswerBatch},
		{Field: "input", Kind: ConstraintNonEmptyItems},
	}})
}
