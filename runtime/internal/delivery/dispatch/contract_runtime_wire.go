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

	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.Topic](),
		Constraints: []FieldConstraint{{Field: "paths", Kind: ConstraintNonEmptyItems}, {Field: "paths", Kind: ConstraintUniqueItems}},
	})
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
		{Field: "effects", Kind: ConstraintNonEmptyItems},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.CommandDecision](), Constraints: []FieldConstraint{
		{Field: "retryAfterMs", Kind: ConstraintPositive},
		{Field: "effects", Kind: ConstraintNonEmptyItems},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.CommandLookup](), Constraints: []FieldConstraint{
		{Field: "key", Kind: ConstraintNonEmpty}, {Field: "retryAfterMs", Kind: ConstraintPositive},
	}})
	nonEmpty[protocol.HTTPProblem](s, "requestId", "supportedRevision")
	nonEmpty[protocol.Ref](s, "type", "id")
	nonEmpty[protocol.Receipt](s, "scope", "key", "method", "requestId")
}
