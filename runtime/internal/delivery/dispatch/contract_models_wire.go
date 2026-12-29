package dispatch

import (
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerProviderUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "op",
		GoType: typeOf[protocol.SecretEdit](),
		Variants: []VariantSpec{
			{Tag: string(protocol.SecretSet), Required: []string{"value"}},
			{Tag: string(protocol.SecretReference), Required: []string{"secretId"}},
			{Tag: string(protocol.SecretClear)},
		},
	})
}

func modelSelectionIdentities() []FieldConstraint {
	constraints := boundedIdentity("provider", flamemodel.MaximumProviderIdentityCharacters)
	constraints = append(constraints, boundedIdentity("model", flamemodel.MaximumModelIdentityCharacters)...)
	constraints = append(constraints,
		boundedIdentity("reasoningEffort", flamemodel.MaximumReasoningEffortCharacters)...)
	return constraints
}

func registerUsageConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.UsageSummary](), Rules: []ConditionalRule{
		{When: whenPresent("cost"), Required: []string{"tokens"}},
	}})
}

func registerUsageValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UsageReportRequest](), Constraints: resourceIDs("sessionId", "projectId", "runId")})
	nonNegative[protocol.UsageReport](s, "sessions", "runs")
	nonNegative[protocol.UsageSummary](s, "calls", "completed", "failed", "unknown", "reported", "priced")
	nonEmpty[protocol.TokenUsage](s, "input", "output")
}

func registerProviderValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SecretEdit](), Constraints: resourceIDs("secretId")})
	nonEmpty[protocol.Provider](s, "id", "version", "name")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListProvidersRequest](), Constraints: boundedIdentity("provider", flamemodel.MaximumProviderIdentityCharacters)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateProviderRequest](), Constraints: append([]FieldConstraint{{Field: "version", Kind: ConstraintNonEmpty}, {Field: "provider", Kind: ConstraintNonEmpty}}, boundedIdentity("provider", flamemodel.MaximumProviderIdentityCharacters)...)})
	test := append([]FieldConstraint{{Field: "version", Kind: ConstraintNonEmpty}, {Field: "provider", Kind: ConstraintNonEmpty}}, boundedIdentity("provider", flamemodel.MaximumProviderIdentityCharacters)...)
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.TestProviderRequest](), Constraints: append(test, boundedIdentity("model", flamemodel.MaximumModelIdentityCharacters)...)})
}

func registerModelValues(s *Shapes) {
	nonEmpty[protocol.RoleModel](s, "version")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListModelsRequest](), Constraints: append([]FieldConstraint{{Field: "provider", Kind: ConstraintNonEmpty}}, boundedIdentity("provider", flamemodel.MaximumProviderIdentityCharacters)...)})
	nonEmpty[protocol.PriceBand](s, "currency", "aboveInput", "input", "output", "cacheRead", "cacheWrite")
	nonEmpty[protocol.TokenLimits](s, "context", "maxInput", "maxOutput")
	nonEmpty[protocol.ModelInfo](s, "provider", "model", "name")
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ModelCapabilities](),
		Constraints: append([]FieldConstraint{
			{Field: "efforts", Kind: ConstraintIdentityItems},
			{Field: "efforts", Kind: ConstraintMaxItemLength, Limit: flamemodel.MaximumReasoningEffortCharacters},
		}, boundedIdentity("defaultEffort", flamemodel.MaximumReasoningEffortCharacters)...),
	})
}
