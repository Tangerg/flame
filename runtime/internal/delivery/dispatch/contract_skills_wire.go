package dispatch

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func registerSkillValues(s *Shapes) {
	nonEmpty[protocol.DiscoverSkillsRequest](s, "workspaceId")
	nonEmpty[protocol.SkillDetailRequest](s, "workspaceId", "skillId", "version")
	nonEmpty[protocol.ManagedSkill](s, "id", "rootId", "name", "version")
	nonEmpty[protocol.SetSkillStateRequest](s, "skillId", "version")
	nonEmpty[protocol.SkillIssue](s, "name", "detail")
	nonEmpty[protocol.ListSkillProposalsRequest](s, "workspaceId")
	nonEmpty[protocol.Publication](s, "proposalId", "version")
	digest := FieldConstraint{Field: "digest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}
	required := func(fields ...string) []FieldConstraint {
		result := make([]FieldConstraint, len(fields))
		for i, field := range fields {
			result[i] = FieldConstraint{Field: field, Kind: ConstraintNonEmpty}
		}
		return result
	}
	for _, v := range []ObjectConstraintSpec{
		{GoType: typeOf[protocol.Skill]()}, {GoType: typeOf[protocol.SkillDetail]()},
	} {
		v.Rules = []ConditionalRule{
			{When: whenEquals("scope", string(protocol.SkillScopeInstallation)), Required: []string{"release"}, Forbidden: []string{"rootId"}},
			{When: whenEquals("scope", string(protocol.SkillScopeUser)), Required: []string{"rootId"}, Forbidden: []string{"release"}},
			{When: whenEquals("scope", string(protocol.SkillScopeRepository)), Required: []string{"rootId"}, Forbidden: []string{"release"}},
		}
		s.constraint(v)
		fields := required("id", "name", "version")
		if v.GoType == typeOf[protocol.SkillDetail]() {
			fields = append(fields, digest, FieldConstraint{Field: "path", Kind: ConstraintNonEmpty})
		}
		s.valueConstraint(FieldConstraintSpec{GoType: v.GoType, Constraints: fields})
	}
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.SkillProposal](), Constraints: append(required("id", "version", "name", "workspaceId", "instructions", "description"), digest)})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ReviewSkillRequest](), Constraints: append(required("proposalId", "workspaceId", "version"), digest)})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.Publication](), Rules: []ConditionalRule{
		{When: whenEquals("decision", string(protocol.PublicationRejected)), AllowedValues: []AllowedValueSet{{Field: "state", Values: []string{string(protocol.PublicationNotRequired)}}}, Forbidden: []string{"skill", "problem"}},
		{When: whenEquals("decision", string(protocol.PublicationApproved)), AllowedValues: []AllowedValueSet{{Field: "state", Values: []string{string(protocol.PublicationPrepared), string(protocol.PublicationPublished), string(protocol.PublicationFailed), string(protocol.PublicationUnknown)}}}},
		{When: whenEquals("state", string(protocol.PublicationFailed)), Required: []string{"problem"}, Forbidden: []string{"skill"}},
	}})
}
