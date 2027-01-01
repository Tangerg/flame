package dispatch

import (
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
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
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SessionKey](), Constraints: resourceIDs("sessionId", "historyId")})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.Session](),
		Constraints: append(resourceIDs("id", "historyId", "projectId", "workspaceId"), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty}),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SettledRoot](), Constraints: append(resourceIDs("id"), wideField("ordinal"))})
	filters := append(resourceIDs("projectId", "workspaceId"), boundedIdentity("idPrefix", identity.MaximumResourceCharacters)...)
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.ListSessionsRequest](),
		Constraints: append(filters, FieldConstraint{Field: "search", Kind: ConstraintMaxLength, Limit: session.MaximumCatalogSearchCharacters}),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SessionDestination](), Constraints: resourceIDs("projectId", "workspaceId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetSessionRequest](), Constraints: resourceIDs("sessionId")})
	nonEmpty[protocol.ContextPart](s, "tokens")
	nonEmpty[protocol.SessionContext](s, "window", "compactsAt")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SetFavoriteRequest](), Constraints: resourceIDs("sessionId")})
	nonEmpty[protocol.HistoryProposal](s, "sourceVersion")
	nonEmpty[protocol.HistoryOperationRequest](s, "sessionId", "operationId")
	nonEmpty[protocol.DeleteSessionRequest](s, "version")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.AcknowledgeEffectsRequest](), Constraints: []FieldConstraint{
		{Field: "effectIds", Kind: ConstraintNonEmptyItems}, {Field: "effectIds", Kind: ConstraintUniqueItems},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SessionModel](), Constraints: append([]FieldConstraint{
		{Field: "provider", Kind: ConstraintNonEmpty}, {Field: "model", Kind: ConstraintNonEmpty},
	}, modelSelectionIdentities()...)})
	nonEmpty[protocol.Preferences](s, "version")
	version := FieldConstraint{Field: "version", Kind: ConstraintNonEmpty}
	limit := FieldConstraint{Field: "maxModelCalls", Kind: ConstraintPositive}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SessionDefaults](), Constraints: []FieldConstraint{version, limit}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SetSessionDefaultsRequest](), Constraints: append(resourceIDs("sessionId"), version, limit)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateSessionRequest](), Constraints: append(resourceIDs("sessionId"), version)})
}

func registerPlanValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Plan](), Constraints: resourceIDs("sessionId")})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PlanStep](),
		Constraints: []FieldConstraint{
			{Field: "id", Kind: ConstraintNonEmpty},
			{Field: "description", Kind: ConstraintPattern, Value: `\S`},
		},
	})
}
