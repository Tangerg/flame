package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	approvalGetMode        Name = "approval.getMode"
	approvalGetSessionMode Name = "approval.getSessionMode"
	approvalSetMode        Name = "approval.setMode"
	approvalSetPlanMode    Name = "approval.setPlanMode"
	ApprovalListRules      Name = "approval.listRules"
	approvalSetRule        Name = "approval.setRule"
	approvalForgetRule     Name = "approval.forgetRule"
)

func registerApproval(registry *Registry) {
	registry.commandAck(MethodMeta{Name: approvalSetRule, GoName: "SetApprovalRule", Errors: []string{protocol.ErrSessionNotFound.Error()}}, func(service interface {
		SetApprovalRule(context.Context, protocol.SetApprovalRuleRequest) error
	}, ctx context.Context, request protocol.SetApprovalRuleRequest) error {
		return service.SetApprovalRule(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitApprovalRule(context.Context, protocol.SetApprovalRuleRequest, atomicOutcome) error
	}).commitApprovalRule))

	registry.query(MethodMeta{Name: approvalGetMode, GoName: "GetApprovalMode"},
		func(service interface {
			GetApprovalMode(context.Context) (*protocol.ApprovalModeResult, error)
		}, ctx context.Context, _ struct{}) (*protocol.ApprovalModeResult, error) {
			return service.GetApprovalMode(ctx)
		})

	registry.query(MethodMeta{Name: approvalGetSessionMode, GoName: "GetSessionApprovalMode", Errors: []string{protocol.ErrSessionNotFound.Error()}},
		func(service interface {
			GetSessionApprovalMode(context.Context, protocol.GetSessionRequest) (*protocol.SessionApprovalModeResult, error)
		}, ctx context.Context, request protocol.GetSessionRequest) (*protocol.SessionApprovalModeResult, error) {
			return service.GetSessionApprovalMode(ctx, request)
		})

	registry.commandAck(MethodMeta{
		Name: approvalSetPlanMode, GoName: "SetPlanMode",
		Errors:          []string{protocol.ErrSessionNotFound.Error(), protocol.ErrSessionBusy.Error()},
		CapabilityRules: requires(protocol.FeaturePlan),
	}, func(service interface {
		SetPlanMode(context.Context, protocol.SetPlanModeRequest) error
	}, ctx context.Context, request protocol.SetPlanModeRequest) error {
		return service.SetPlanMode(ctx, request)
	}).withOwnedReplay(atomicReplay((interface {
		commitPlanMode(context.Context, protocol.SetPlanModeRequest, atomicOutcome) error
	}).commitPlanMode))

	registry.command(MethodMeta{Name: approvalSetMode, GoName: "SetApprovalMode"},
		func(service interface {
			SetApprovalMode(context.Context, protocol.SetApprovalModeRequest) (*protocol.ApprovalModeResult, error)
		}, ctx context.Context, request protocol.SetApprovalModeRequest) (*protocol.ApprovalModeResult, error) {
			return service.SetApprovalMode(ctx, request)
		}).withOwnedReplay(atomicReplay((interface {
		commitApprovalMode(context.Context, protocol.SetApprovalModeRequest, atomicOutcome) error
	}).commitApprovalMode))

	registry.query(MethodMeta{Name: ApprovalListRules, GoName: "ListApprovalRules", Errors: []string{protocol.ErrSessionNotFound.Error()}},
		func(service interface {
			ListApprovalRules(context.Context, protocol.ListApprovalRulesRequest) (*protocol.ListApprovalRulesResult, error)
		}, ctx context.Context, request protocol.ListApprovalRulesRequest) (*protocol.ListApprovalRulesResult, error) {
			return service.ListApprovalRules(ctx, request)
		})

	registry.commandAck(MethodMeta{Name: approvalForgetRule, GoName: "ForgetApprovalRule"},
		func(service interface {
			ForgetApprovalRule(context.Context, protocol.ForgetApprovalRuleRequest) error
		}, ctx context.Context, request protocol.ForgetApprovalRuleRequest) error {
			return service.ForgetApprovalRule(ctx, request)
		}).withOwnedReplay(atomicReplay((interface {
		commitForgetApprovalRule(context.Context, protocol.ForgetApprovalRuleRequest, atomicOutcome) error
	}).commitForgetApprovalRule))
}
