package dispatch

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerProjectValues(s *Shapes) {
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.UpdateProjectRequest](), Rules: []ConditionalRule{
		{RequiredAny: []string{"name", "instructions", "archived"}},
	}})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.Project](),
		Constraints: append(requiredResourceIdentity("id"),
			FieldConstraint{Field: "name", Kind: ConstraintPattern, Value: `\S`}, FieldConstraint{Field: "version", Kind: ConstraintNonEmpty}),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.GetProjectRequest](), Constraints: requiredResourceIdentity("projectId"),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType:      typeOf[protocol.CreateProjectRequest](),
		Constraints: []FieldConstraint{{Field: "name", Kind: ConstraintPattern, Value: `\S`}},
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.UpdateProjectRequest](),
		Constraints: append(requiredResourceIdentity("projectId"),
			FieldConstraint{Field: "version", Kind: ConstraintNonEmpty},
			FieldConstraint{Field: "name", Kind: ConstraintNonEmpty},
		),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SetBackgroundPolicyRequest](), Constraints: requiredResourceIdentity("projectId"),
	})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.GetBackgroundRequest](), Constraints: requiredResourceIdentity("projectId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.BackgroundPolicy](), Constraints: []FieldConstraint{{Field: "version", Kind: ConstraintNonEmpty}}})
}
