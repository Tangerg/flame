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
	registry.query(MethodMeta{Name: SkillsDiscoveredList, GoName: "ListDiscoveredSkills", Errors: []error{protocol.ErrWorkspaceUnavailable, protocol.ErrWorkflowUnavailable}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).ListDiscoveredSkills)
	registry.query(MethodMeta{Name: SkillsDiscoveredGet, GoName: "GetDiscoveredSkill", Errors: []error{protocol.ErrSourceChanged, protocol.ErrPathForbidden}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).GetDiscoveredSkill)
	registry.query(MethodMeta{Name: SkillsLibraryList, GoName: "ListManagedSkills", Errors: []error{protocol.ErrWorkflowUnavailable}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).ListManagedSkills)
	registry.query(MethodMeta{Name: SkillsProposalsList, GoName: "ListSkillProposals", Errors: []error{protocol.ErrNotFound, protocol.ErrWorkflowUnavailable}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).ListSkillProposals)

	registry.command(MethodMeta{Name: SkillsSetState, GoName: "SetSkillState", Result: reflect.TypeFor[*protocol.ManagedSkill](), Errors: []error{protocol.ErrSourceChanged, protocol.ErrWorkflowRefused, protocol.ErrEffectUnresolved}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).replaySkillMove)
	registry.command(MethodMeta{Name: SkillsReview, GoName: "ReviewSkill", Result: reflect.TypeFor[*protocol.Publication](), Errors: []error{
		protocol.ErrProposalChanged, protocol.ErrWorkflowRefused,
		protocol.ErrPathForbidden, protocol.ErrEffectUnresolved,
	}, CapabilityRules: requires(protocol.FeatureSkills)}, (*Handler).replaySkillReview)
}
