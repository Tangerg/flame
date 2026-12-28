package dispatch

import (
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func registerRuntimeValues(s *Shapes) {
	for _, typ := range []reflect.Type{typeOf[protocol.CommandIn](), typeOf[protocol.GetCommandRequest]()} {
		s.valueConstraint(FieldConstraintSpec{GoType: typ, Constraints: []FieldConstraint{
			{Field: "waitMs", Kind: ConstraintNonNegative},
			{Field: "waitMs", Kind: ConstraintMaximum, Limit: protocol.MaxCommandWaitMs},
		}})
	}
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ServerInfo](),
		Constraints: []FieldConstraint{
			{Field: "build", Kind: ConstraintPattern, Value: `\S`},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ServerCapabilities](),
		Constraints: []FieldConstraint{
			{Field: "scope", Kind: ConstraintPattern, Value: operation.ReplayNamespacePattern()},
			{Field: "methods", Kind: ConstraintUniqueItems},
			{Field: "methods", Kind: ConstraintPatternItems, Value: `\S`},
		},
	})
	nonEmpty[protocol.Store](s, "id", "generation")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Content](), Constraints: []FieldConstraint{
		{Field: "ref", Kind: ConstraintPattern, Value: `^[A-Za-z0-9_-][A-Za-z0-9._-]*$`},
		wideField("bytes"),
		{Field: "sha256", Kind: ConstraintPattern, Value: framevalue.DigestPattern()},
		{Field: "mediaType", Kind: ConstraintNonEmpty},
	}})
	nonEmpty[protocol.Actor](s, "id")
	nonEmpty[protocol.Root](s, "id", "label")
	var limits []FieldConstraint
	for _, field := range []string{"requestBytes", "responseBytes", "frameBytes", "pageSize", "windowBytes", "batchSize", "waitMs", "heartbeatMs", "receiptMs", "draftMs", "stagingMs", "maxStreams"} {
		limits = append(limits, FieldConstraint{Field: field, Kind: ConstraintPositive})
	}
	for _, field := range []string{"waitMs", "heartbeatMs", "receiptMs", "stagingMs", "draftMs"} {
		limits = append(limits, FieldConstraint{Field: field, Kind: ConstraintMaximum, Limit: duration.MaxMilliseconds})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.RuntimeLimits](), Constraints: append(limits, wideField("archiveBytes"))})

	for _, typ := range []reflect.Type{typeOf[protocol.WatchRuntimeRequest](), typeOf[protocol.CatalogStart](), typeOf[protocol.CatalogResync]()} {
		s.valueConstraint(FieldConstraintSpec{GoType: typ, Constraints: []FieldConstraint{
			{Field: "topics", Kind: ConstraintNonEmptyItems},
			{Field: "topics", Kind: ConstraintMaxItems, Limit: protocol.MaxSubscriptionTopics},
			{Field: "topics", Kind: ConstraintUniqueItems},
		}})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Topic](), Constraints: append(
		resourceIDs("sessionId", "projectId", "workspaceId", "watchId"),
		FieldConstraint{Field: "paths", Kind: ConstraintNonEmptyItems},
		FieldConstraint{Field: "paths", Kind: ConstraintUniqueItems},
	)})
	workspace := []AllowedValueSet{{Field: "name", Values: []string{string(protocol.TopicWorkspace)}}}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Topic](), Rules: []ConditionalRule{
		{When: whenEquals("name", string(protocol.TopicWorkspace)), Required: []string{"workspaceId"}},
		{When: whenPresent("watchId"), AllowedValues: workspace},
		{When: whenPresent("paths"), AllowedValues: workspace},
		{When: whenEquals("name", string(protocol.TopicContribution)), Required: []string{"source"}},
		{When: whenPresent("source"), AllowedValues: []AllowedValueSet{{Field: "name", Values: []string{string(protocol.TopicContribution)}}}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Invalidation](), Rules: []ConditionalRule{
		{When: whenPresent("changedPaths"), AllowedValues: []AllowedValueSet{{Field: "topic.name", Values: []string{string(protocol.TopicWorkspace)}}}},
	}})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.Invalidation](),
		Constraints: []FieldConstraint{{Field: "changedPaths", Kind: ConstraintNonEmptyItems}, {Field: "changedPaths", Kind: ConstraintUniqueItems}},
	})

	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.FailureData](), Constraints: []FieldConstraint{
		{Field: "code", Kind: ConstraintNonEmpty},
		{Field: "message", Kind: ConstraintNonEmpty},
		{Field: "retryAfterMs", Kind: ConstraintPositive},
		{Field: "retryAfterMs", Kind: ConstraintMaximum, Limit: duration.MaxMilliseconds},
		{Field: "field", Kind: ConstraintPattern, Value: `^(/([^~/]|~[01])*)+$`},
	}})
	nonEmpty[protocol.CommandLookup](s, "key")
	nonEmpty[protocol.HTTPProblem](s, "requestId", "supportedRevision")
	nonEmpty[protocol.Ref](s, "type", "id")
	nonEmpty[protocol.Receipt](s, "scope", "key", "method", "requestId")
}
