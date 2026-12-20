package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	approvalGetMode        Name = "policy.get"
	approvalGetSessionMode Name = "policy.effective"
	approvalSetMode        Name = "policy.setMode"
	approvalSetPlanMode    Name = "policy.setPlanMode"
	ApprovalListRules      Name = "rules.list"
	approvalSetRule        Name = "rules.put"
	approvalForgetRule     Name = "rules.remove"
)

func registerApproval(registry *Registry) {
	ruleErrors := []string{protocol.ErrSessionNotFound.Error(), protocol.ErrRevisionConflict.Error(), protocol.ErrRuleConflict.Error(), protocol.ErrRuleInvalid.Error(), protocol.ErrSourceChanged.Error(), protocol.ErrWorkspaceUnavailable.Error()}
	registry.command(MethodMeta{Name: approvalSetRule, GoName: "PutRule", Errors: ruleErrors}, (*Handler).PutRule).withOwnedReplay(atomicReplay((*Handler).commitRule))

	registry.query(MethodMeta{Name: approvalGetMode, GoName: "GetApprovalMode"},
		func(service interface {
			GetApprovalMode(context.Context) (*protocol.Policy, error)
		}, ctx context.Context, _ struct{}) (*protocol.Policy, error) {
			return service.GetApprovalMode(ctx)
		})

	registry.query(MethodMeta{Name: approvalGetSessionMode, GoName: "GetSessionApprovalMode", Errors: []string{protocol.ErrSessionNotFound.Error()}},
		func(service interface {
			GetSessionApprovalMode(context.Context, protocol.GetSessionRequest) (*protocol.EffectiveMode, error)
		}, ctx context.Context, request protocol.GetSessionRequest) (*protocol.EffectiveMode, error) {
			return service.GetSessionApprovalMode(ctx, request)
		})

	registry.command(MethodMeta{
		Name: approvalSetPlanMode, GoName: "SetPlanMode",
		Errors:          []string{protocol.ErrSessionNotFound.Error(), protocol.ErrSessionBusy.Error(), protocol.ErrRevisionConflict.Error(), protocol.ErrModeForbidden.Error()},
		CapabilityRules: requires(protocol.FeaturePlan),
	}, func(service interface {
		SetPlanMode(context.Context, protocol.SetPlanModeRequest) (*protocol.EffectiveMode, error)
	}, ctx context.Context, request protocol.SetPlanModeRequest) (*protocol.EffectiveMode, error) {
		return service.SetPlanMode(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitPlanMode(context.Context, protocol.SetPlanModeRequest, atomicOutcome) error
	}).commitPlanMode))

	registry.command(MethodMeta{Name: approvalSetMode, GoName: "SetApprovalMode", Errors: []string{protocol.ErrRevisionConflict.Error(), protocol.ErrModeForbidden.Error()}},
		func(service interface {
			SetApprovalMode(context.Context, protocol.SetApprovalModeRequest) (*protocol.Policy, error)
		}, ctx context.Context, request protocol.SetApprovalModeRequest) (*protocol.Policy, error) {
			return service.SetApprovalMode(ctx, request)
		}).withOwnedReplay(atomicReplay((interface {
		commitApprovalMode(context.Context, protocol.SetApprovalModeRequest, atomicOutcome) error
	}).commitApprovalMode))

	registry.query(MethodMeta{Name: ApprovalListRules, GoName: "ListRules", Errors: []string{protocol.ErrSessionNotFound.Error(), protocol.ErrRuleInvalid.Error(), protocol.ErrWorkspaceUnavailable.Error()}}, (*Handler).ListRules)
	registry.command(MethodMeta{Name: approvalForgetRule, GoName: "RemoveRule", Errors: []string{protocol.ErrRevisionConflict.Error(), protocol.ErrRuleInvalid.Error()}}, (*Handler).RemoveRule).withOwnedReplay(atomicReplay((*Handler).commitRemoveRule))
}
