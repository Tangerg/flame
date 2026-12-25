package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	SkillsDiscoveredList Name = "skills.discover"
	SkillsDiscoveredGet  Name = "skills.get"
	SkillsLibraryList    Name = "skills.library"
	SkillsSetState       Name = "skills.setState"
	SkillsProposalsList  Name = "skills.proposals"
	SkillsReview         Name = "skills.review"
)

func registerSkills(registry *Registry) {
	registry.query(MethodMeta{Name: SkillsDiscoveredList, GoName: "ListDiscoveredSkills", Errors: []protocol.ProblemKind{protocol.ErrWorkspaceUnavailable, protocol.ErrSourceChanged, protocol.ErrPluginRefused}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).ListDiscoveredSkills)
	registry.query(MethodMeta{Name: SkillsDiscoveredGet, GoName: "GetDiscoveredSkill", Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrPathForbidden, protocol.ErrPluginRefused}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).GetDiscoveredSkill)
	registry.query(MethodMeta{Name: SkillsLibraryList, GoName: "ListManagedSkills", CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).ListManagedSkills)
	registry.query(MethodMeta{Name: SkillsProposalsList, GoName: "ListSkillProposals", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrSourceChanged, protocol.ErrPluginRefused}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).ListSkillProposals)

	registry.external(MethodMeta{Name: SkillsSetState, GoName: "SetSkillState", Result: reflect.TypeFor[*protocol.ManagedSkill](), Errors: []protocol.ProblemKind{protocol.ErrSourceChanged}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).replaySkillMove)
	registry.external(MethodMeta{Name: SkillsReview, GoName: "ReviewSkill", Result: reflect.TypeFor[*protocol.Publication](), Errors: []protocol.ProblemKind{
		protocol.ErrProposalChanged, protocol.ErrPluginRefused,
		protocol.ErrPathForbidden,
	}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).replaySkillReview)
}
