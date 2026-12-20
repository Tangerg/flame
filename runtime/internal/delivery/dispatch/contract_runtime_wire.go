package dispatch

import (
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerRuntimeValues(s *Shapes) {
	nonEmpty[protocol.ClientInfo](s, "name", "version")
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ServerInfo](),
		Constraints: []FieldConstraint{
			{Field: "name", Kind: ConstraintPattern, Value: `\S`},
			{Field: "build", Kind: ConstraintPattern, Value: `\S`},
			{Field: "home", Kind: ConstraintPattern, Value: `\S`},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ServerCapabilities](),
		Constraints: []FieldConstraint{
			{Field: "scope", Kind: ConstraintPattern, Value: operation.ReplayNamespacePattern()},
			{Field: "runtimeTopics", Kind: ConstraintUniqueItems},
			{Field: "streamingMethods", Kind: ConstraintUniqueItems},
			{Field: "streamingMethods", Kind: ConstraintPatternItems, Value: `\S`},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.RuntimeLimits](),
		Constraints: []FieldConstraint{{Field: "receiptMs", Kind: ConstraintPositive}, {Field: "maxConcurrentRuns", Kind: ConstraintPositive}},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ClientCapabilities](),
		Constraints: []FieldConstraint{
			{Field: "interruptTypes", Kind: ConstraintUniqueItems},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.MCPAuthorizationAttemptLimits](),
		Constraints: []FieldConstraint{
			{Field: "retentionSeconds", Kind: ConstraintPositive},
			{Field: "retentionSeconds", Kind: ConstraintMaximum, Limit: duration.MaxSeconds},
		},
	})

	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.RuntimeSubscribeRequest](),
		Constraints: []FieldConstraint{
			{Field: "topics", Kind: ConstraintNonEmptyItems},
			{Field: "topics", Kind: ConstraintUniqueItems},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.WatchSpec](),
		Constraints: []FieldConstraint{
			{Field: "paths", Kind: ConstraintNonEmptyItems},
			{Field: "paths", Kind: ConstraintUniqueItems},
		},
	})

	eventConstraints := []FieldConstraint{
		{Field: "sequence", Kind: ConstraintPositive},
		{Field: "sequence", Kind: ConstraintMaximum, Limit: protocol.MaximumRuntimeEventSequence},
	}
	for _, field := range []string{
		"paths", "names", "servers", "sessionIds", "runIds",
		"topics", "watchIds",
	} {
		eventConstraints = append(eventConstraints,
			FieldConstraint{Field: field, Kind: ConstraintNonEmptyItems},
			FieldConstraint{Field: field, Kind: ConstraintUniqueItems},
		)
	}
	eventConstraints = append(eventConstraints,
		FieldConstraint{Field: "sessionIds", Kind: ConstraintIdentityItems},
		FieldConstraint{Field: "sessionIds", Kind: ConstraintMaxItemLength, Limit: protocol.MaximumResourceIdentityCharacters},
		FieldConstraint{Field: "runIds", Kind: ConstraintIdentityItems},
		FieldConstraint{Field: "runIds", Kind: ConstraintMaxItemLength, Limit: protocol.MaximumResourceIdentityCharacters},
	)
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.RuntimeEvent](),
		Constraints: eventConstraints,
	})

	// Leaf types are validation roots too, so ValidateWireTree applies their
	// constraints when they are nested in ProblemData.
	nonEmpty[protocol.CapabilityRequirement](s, "name")
	nonEmpty[protocol.FieldError](s, "field", "detail")
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ProblemData](),
		Constraints: []FieldConstraint{
			{Field: "retryAfterSeconds", Kind: ConstraintPositive},
			{Field: "retryAfterSeconds", Kind: ConstraintMaximum, Limit: duration.MaxSeconds},
			{Field: "requiredCapabilities", Kind: ConstraintNonEmptyItems},
			{Field: "requiredCapabilities", Kind: ConstraintUniqueItems},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SubscriptionLimits](),
		Constraints: []FieldConstraint{
			{Field: "maxTopics", Kind: ConstraintPositive},
			{Field: "maxWatches", Kind: ConstraintPositive},
			{Field: "maxPaths", Kind: ConstraintPositive},
			{Field: "maxDirectoryEntries", Kind: ConstraintPositive},
			{Field: "maxFileBytes", Kind: ConstraintPositive},
		},
	})
}
