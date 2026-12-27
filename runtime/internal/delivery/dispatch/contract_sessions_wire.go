package dispatch

import (
	"reflect"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerSessionConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Action](), Rules: []ConditionalRule{
		{RequiredAny: []string{"condition", "reason"}},
		{When: whenPresent("condition"), Forbidden: []string{"reason"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.HistoryProposal](), Rules: []ConditionalRule{
		{When: whenEquals("kind", string(protocol.HistoryFork)), Required: []string{"destination"}, Forbidden: []string{"scope"}},
		{When: whenEquals("kind", string(protocol.HistoryRollback)), Required: []string{"scope"}, Forbidden: []string{"sourceVersion", "destination", "newTask"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Boundary](), Rules: []ConditionalRule{
		{When: whenEquals("position", string(protocol.BoundaryBefore)), Required: []string{"runId"}},
		{When: whenEquals("position", string(protocol.BoundaryThrough)), Required: []string{"runId"}},
		{When: whenEquals("position", string(protocol.BoundaryBeginning)), Forbidden: []string{"runId"}},
		{When: whenEquals("position", string(protocol.BoundaryLatest)), Forbidden: []string{"runId"}},
	}})
}

func registerSessionValues(s *Shapes) {
	nonEmpty[protocol.Action](s, "condition", "reason")
	nonEmpty[protocol.PreviewEnd](s, "previewId", "itemId")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.PreviewDelta](), Constraints: []FieldConstraint{
		{Field: "previewId", Kind: ConstraintNonEmpty}, {Field: "runId", Kind: ConstraintNonEmpty}, {Field: "itemId", Kind: ConstraintNonEmpty},
		wideField("offset"), {Field: "text", Kind: ConstraintNonEmpty},
	}})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.Session](),
		Constraints: append(append(append(requiredResourceIdentity("id"), resourceIdentity("projectId")...), resourceIdentity("workspaceId")...), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty}, FieldConstraint{Field: "historyId", Kind: ConstraintNonEmpty}),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ListSessionsRequest](),
		Constraints: append([]FieldConstraint{{
			Field: "search", Kind: ConstraintMaxLength, Limit: session.MaximumCatalogSearchCharacters,
		}}, append(resourceIdentity("projectId"), resourceIdentity("idPrefix")...)...),
	})
	for _, request := range []reflect.Type{typeOf[protocol.SessionDestination](), typeOf[protocol.CreateSessionRequest]()} {
		s.valueConstraint(FieldConstraintSpec{
			GoType: request, Constraints: append(resourceIdentity("projectId"), resourceIdentity("workspaceId")...),
		})
	}
	for _, request := range []reflect.Type{
		typeOf[protocol.GetSessionRequest](),
		typeOf[protocol.ListTrajectoryRequest](),
	} {
		s.valueConstraint(FieldConstraintSpec{GoType: request, Constraints: requiredResourceIdentity("sessionId")})
	}
	nonEmpty[protocol.HistoryProposal](s, "sessionId", "historyId", "sourceVersion")
	nonEmpty[protocol.HistoryOperationRequest](s, "sessionId", "operationId")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.DeleteSessionRequest](), Constraints: append(append(requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId")...), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.AcknowledgeEffectsRequest](), Constraints: slices.Concat(
		requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId"),
		[]FieldConstraint{{Field: "effectIds", Kind: ConstraintNonEmptyItems}, {Field: "effectIds", Kind: ConstraintUniqueItems}},
	)})
	constraints := append(requiredResourceIdentity("sessionId"), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SessionModel](), Constraints: append([]FieldConstraint{
		{Field: "provider", Kind: ConstraintNonEmpty}, {Field: "model", Kind: ConstraintNonEmpty},
	}, modelSelectionIdentities()...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SetSessionDefaultsRequest](), Constraints: append(requiredResourceIdentity("sessionId"), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateSessionRequest](), Constraints: constraints})
}

func registerPlanValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Plan](), Constraints: requiredResourceIdentity("sessionId")})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PlanStep](),
		Constraints: []FieldConstraint{
			{Field: "id", Kind: ConstraintNonEmpty},
			{Field: "description", Kind: ConstraintPattern, Value: `\S`},
		},
	})
}
