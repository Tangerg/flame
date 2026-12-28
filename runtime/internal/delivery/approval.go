package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	approvalGetMode        Name = "policy.get"
	approvalGetSessionMode Name = "policy.effective"
	approvalSetMode        Name = "policy.setMode"
	approvalSetPlanMode    Name = "policy.setPlanMode"
	ApprovalListRules      Name = "rules.list"
	approvalPutRule        Name = "rules.put"
	approvalRemoveRule     Name = "rules.remove"
)

func registerApproval(registry *Registry) {
	ruleErrors := []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrVersionConflict, protocol.ErrRuleConflict, protocol.ErrRuleInvalid, protocol.ErrSourceChanged}
	registry.command[*protocol.Rule](MethodMeta{Name: approvalPutRule, GoName: "PutRule", Errors: ruleErrors}, atomicReplay((*handler).commitRule))

	registry.query(MethodMeta{Name: approvalGetMode, GoName: "GetApprovalMode"},
		(*handler).GetApprovalMode)

	registry.query(MethodMeta{Name: approvalGetSessionMode, GoName: "GetSessionApprovalMode", Errors: []protocol.ProblemKind{protocol.ErrNotFound}},
		(*handler).GetSessionApprovalMode)

	registry.command[*protocol.EffectiveMode](MethodMeta{
		Name: approvalSetPlanMode, GoName: "SetPlanMode",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrSessionBusy, protocol.ErrModeForbidden},
		CapabilityRules: requires(protocol.FeaturePlan),
	}, atomicReplay((*handler).commitPlanMode))

	registry.command[*protocol.Policy](MethodMeta{Name: approvalSetMode, GoName: "SetApprovalMode", Errors: []protocol.ProblemKind{protocol.ErrModeForbidden}}, atomicReplay((*handler).commitApprovalMode))

	registry.query(MethodMeta{Name: ApprovalListRules, GoName: "ListRules", Errors: []protocol.ProblemKind{protocol.ErrNotFound}}, (*handler).ListRules)
	registry.command[*protocol.Removed](MethodMeta{Name: approvalRemoveRule, GoName: "RemoveRule"}, atomicReplay((*handler).commitRemoveRule))
}
