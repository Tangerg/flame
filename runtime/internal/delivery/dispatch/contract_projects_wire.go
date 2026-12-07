package dispatch

import (
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func registerProjectUnions(s *Shapes) {
	s.union(UnionSpec{
		GoType: typeOf[protocol.SessionProjectChange](),
		Variants: []VariantSpec{
			{Tag: string(protocol.SessionProjectSet), Required: []string{"projectId"}},
			{Tag: string(protocol.SessionProjectClear)},
		},
	})
}

func registerProjectValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.Project](),
		Constraints: append(append(requiredResourceIdentity("id"),
			FieldConstraint{Field: "name", Kind: ConstraintPattern, Value: `\S`}), exactRevision()...),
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
			FieldConstraint{Field: "expectedRevision", Kind: ConstraintPositive},
			FieldConstraint{Field: "expectedRevision", Kind: ConstraintMaximum, Limit: protocol.MaximumExactJSONInteger},
			FieldConstraint{Field: "name", Kind: ConstraintNonEmpty},
		),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SessionProjectChange](), Constraints: resourceIdentity("projectId"),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.SetProjectBackgroundPolicyRequest](), Constraints: requiredResourceIdentity("projectId"),
	})
	s.valueConstraint(FieldConstraintSpec{
		GoType: typeOf[protocol.ProjectBackgroundPolicy](),
		Constraints: []FieldConstraint{
			{Field: "revision", Kind: ConstraintNonNegative},
			{Field: "revision", Kind: ConstraintMaximum, Limit: protocol.MaximumExactJSONInteger},
			{Field: "maxActive", Kind: ConstraintMinimum, Limit: project.MinBackgroundRuns},
			{Field: "maxActive", Kind: ConstraintMaximum, Limit: project.MaxActiveBackgroundRuns},
			{Field: "maxDailyRuns", Kind: ConstraintMinimum, Limit: project.MinBackgroundRuns},
			{Field: "maxDailyRuns", Kind: ConstraintMaximum, Limit: project.MaxDailyBackgroundRuns},
		},
	})
}
