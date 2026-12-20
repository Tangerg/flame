package dispatch

import (
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerSessionConditions(s *Shapes) {
	s.constraint(ObjectConstraintSpec{
		GoType: typeOf[protocol.RollbackSessionRequest](),
		Rules: []ConditionalRule{{
			When:     whenEquals("restoreType", string(protocol.RestoreFiles)),
			Required: []string{"toRunId"},
		}, {
			When:     whenEquals("restoreType", string(protocol.RestoreBoth)),
			Required: []string{"toRunId"},
		}},
	})
}

func registerSessionValues(s *Shapes) {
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
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.CreateSessionRequest](), Constraints: append(resourceIdentity("projectId"), resourceIdentity("workspaceId")...),
	})
	for _, request := range []reflect.Type{
		typeOf[protocol.GetSessionRequest](),
		typeOf[protocol.ListSessionTrajectoryRequest](),
		typeOf[protocol.ExportTrajectoryRequest](),
		typeOf[protocol.ExportSessionRequest](),
	} {
		s.valueConstraint(FieldConstraintSpec{GoType: request, Constraints: requiredResourceIdentity("sessionId")})
	}
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.PreviewSessionForkRequest](),
		Constraints: append(requiredResourceIdentity("sessionId"), resourceIdentity("fromRunId")...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ForkWorktreeConfirmation](),
		Constraints: []FieldConstraint{
			{Field: "id", Kind: ConstraintPattern, Value: `^[0-9a-f]{32}$`},
			{Field: "digest", Kind: ConstraintPattern, Value: `^[0-9a-f]{64}$`},
		},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.ForkSessionRequest](),
		Constraints: append(requiredResourceIdentity("sessionId"), resourceIdentity("fromRunId")...),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.RollbackSessionRequest](),
		Constraints: append(append(append(requiredResourceIdentity("sessionId"),
			resourceIdentity("toRunId")...), resourceIdentity("expectedLastRootRunId")...),
			FieldConstraint{Field: "expectedWorkspacePath", Kind: ConstraintNonEmpty}),
	})

	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.DeleteSessionRequest](), Constraints: append(append(requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId")...), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})})
	constraints := append(requiredResourceIdentity("sessionId"), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SessionModel](), Constraints: append([]FieldConstraint{
		{Field: "provider", Kind: ConstraintNonEmpty}, {Field: "model", Kind: ConstraintNonEmpty},
	}, modelSelectionIdentities()...)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SetSessionDefaultsRequest](), Constraints: append(requiredResourceIdentity("sessionId"), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.UpdateSessionRequest](), Constraints: constraints})
}

func registerPlanValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetPlanRequest](), Constraints: append(append(requiredResourceIdentity("sessionId"), requiredResourceIdentity("historyId")...), FieldConstraint{Field: "version", Kind: ConstraintNonEmpty})})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Plan](), Constraints: requiredResourceIdentity("sessionId")})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.PlanStep](),
		Constraints: []FieldConstraint{
			{Field: "id", Kind: ConstraintNonEmpty},
			{Field: "description", Kind: ConstraintPattern, Value: `\S`},
		},
	})
}
