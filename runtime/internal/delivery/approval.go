package delivery

import (
	"reflect"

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
	registry.command(MethodMeta{Name: approvalPutRule, GoName: "PutRule", Errors: ruleErrors, Result: reflect.TypeFor[*protocol.Rule]()}, atomicReplay((*Handler).commitRule))

	registry.query(MethodMeta{Name: approvalGetMode, GoName: "GetApprovalMode"},
		(*Handler).GetApprovalMode)

	registry.query(MethodMeta{Name: approvalGetSessionMode, GoName: "GetSessionApprovalMode", Errors: []protocol.ProblemKind{protocol.ErrNotFound}},
		(*Handler).GetSessionApprovalMode)

	registry.command(MethodMeta{
		Name: approvalSetPlanMode, GoName: "SetPlanMode",
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrSessionBusy, protocol.ErrModeForbidden},
		CapabilityRules: requires(protocol.FeaturePlan), Result: reflect.TypeFor[*protocol.EffectiveMode](),
	}, atomicReplay((*Handler).commitPlanMode))

	registry.command(MethodMeta{Name: approvalSetMode, GoName: "SetApprovalMode", Errors: []protocol.ProblemKind{protocol.ErrModeForbidden}, Result: reflect.TypeFor[*protocol.Policy]()}, atomicReplay((*Handler).commitApprovalMode))

	registry.query(MethodMeta{Name: ApprovalListRules, GoName: "ListRules", Errors: []protocol.ProblemKind{protocol.ErrNotFound}}, (*Handler).ListRules)
	registry.command(MethodMeta{Name: approvalRemoveRule, GoName: "RemoveRule", Result: reflect.TypeFor[*protocol.Removed]()}, atomicReplay((*Handler).commitRemoveRule))
}
