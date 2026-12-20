package delivery

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	RunsStart                 Name = "runs.start"
	RunsRespond               Name = "runs.respond"
	RunsCancel                Name = "runs.cancel"
	RunsSteer                 Name = "runs.steer"
	RunsGet                   Name = "runs.get"
	RunsList                  Name = "runs.list"
	modelInvocationsList      Name = "invocations.list"
	modelInvocationsEndpoints Name = "invocations.attempts"
)

func registerRuns(registry *Registry) {
	registry.query(MethodMeta{Name: modelInvocationsEndpoints, GoName: "ListModelEndpoints", Errors: []string{protocol.ErrCapabilityNotNeg.Error()}}, func(service interface {
		ListModelEndpoints(context.Context, protocol.ListModelEndpointsRequest) (*protocol.Page[protocol.ModelEndpointInvocation], error)
	}, ctx context.Context, request protocol.ListModelEndpointsRequest) (*protocol.Page[protocol.ModelEndpointInvocation], error) {
		return service.ListModelEndpoints(ctx, request)
	})
	registry.query(MethodMeta{Name: modelInvocationsList, GoName: "ListModelInvocations", Errors: []string{protocol.ErrRunNotFound.Error(), protocol.ErrCapabilityNotNeg.Error()}}, func(service interface {
		ListModelInvocations(context.Context, protocol.ListModelInvocationsRequest) (*protocol.Page[protocol.ModelInvocation], error)
	}, ctx context.Context, request protocol.ListModelInvocationsRequest) (*protocol.Page[protocol.ModelInvocation], error) {
		return service.ListModelInvocations(ctx, request)
	})

	registry.command(MethodMeta{
		Name: RunsStart, GoName: "StartRun", Idempotency: IdempotencyOwnerRun,
		Errors: pluginProviderErrors(protocol.ErrModelUnavailable.Error(), protocol.ErrSessionNotFound.Error(), protocol.ErrProjectNotFound.Error(),
			protocol.ErrSessionBusy.Error(), protocol.ErrBindingInvalid.Error(), protocol.ErrIsolationUnavailable.Error(), protocol.ErrWorkspaceUnavailable.Error(),
			protocol.ErrPromptSourceTooLarge.Error(), protocol.ErrPromptRejected.Error(), protocol.ErrUnsupportedMime.Error(), protocol.ErrCapabilityNotNeg.Error(),
			protocol.ErrPluginChanged.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrConditionStale.Error(), protocol.ErrMaintenancePending.Error(),
			protocol.ErrInputInvalid.Error(), protocol.ErrInputUnavailable.Error(), protocol.ErrBudgetExceeded.Error(), protocol.ErrTriggerBlocked.Error()),
	}, func(service interface {
		StartRun(context.Context, protocol.StartRunRequest) (*protocol.Started, error)
	}, ctx context.Context, request protocol.StartRunRequest) (*protocol.Started, error) {
		return service.StartRun(ctx, request)
	})

	registry.command(MethodMeta{
		Name: RunsRespond, GoName: "RespondRun", Idempotency: IdempotencyOwnerRun,
		Acknowledgement: []AcknowledgementMatch{{Request: "rootRunId", Result: "rootRunId", Compare: AcknowledgementEcho}, {Request: "input", Result: "delivery", Compare: AcknowledgementPresence}},
		Errors: []string{
			protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrRunNotFound.Error(), protocol.ErrRunNotRoot.Error(),
			protocol.ErrRunFinished.Error(), protocol.ErrRunStopping.Error(), protocol.ErrSessionBusy.Error(), protocol.ErrCapabilityNotNeg.Error(),
			protocol.ErrPluginChanged.Error(), protocol.ErrPluginUnavailable.Error(), protocol.ErrConditionStale.Error(), protocol.ErrRequestClosed.Error(),
			protocol.ErrAnswersIncomplete.Error(), protocol.ErrAnswerInvalid.Error(), protocol.ErrProposalChanged.Error(), protocol.ErrRuleConflict.Error(),
			protocol.ErrInputInvalid.Error(), protocol.ErrPreviewChanged.Error(), protocol.ErrPreviewExpired.Error(), protocol.ErrEditForbidden.Error(),
		},
	}, func(service interface {
		RespondRun(context.Context, protocol.RespondRunRequest) (*protocol.Responded, error)
	}, ctx context.Context, in protocol.RespondRunRequest) (*protocol.Responded, error) {
		return service.RespondRun(ctx, in)
	})

	registry.command(MethodMeta{
		Name: RunsCancel, GoName: "CancelRun",
		Acknowledgement: []AcknowledgementMatch{{Request: "runId", Result: "runId", Compare: AcknowledgementEcho}},
		Errors:          []string{protocol.ErrConditionStale.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrRunNotCancellable.Error(), protocol.ErrRunNotFound.Error(), protocol.ErrRunFinished.Error(), protocol.ErrSessionBusy.Error(), protocol.ErrCapabilityNotNeg.Error(), protocol.ErrPluginUnavailable.Error()},
	}, func(service interface {
		CancelRun(context.Context, protocol.CancelRunRequest) (*protocol.Cancellation, error)
	}, ctx context.Context, request protocol.CancelRunRequest,
	) (*protocol.Cancellation, error) {
		return service.CancelRun(ctx, request)
	}).withOwnedReplay((interface {
		replayCancellation(context.Context, protocol.CancelRunRequest, keyedCall) protocol.OperationResult
	}).replayCancellation)

	registry.command(MethodMeta{
		Name: RunsSteer, GoName: "SteerRun", Idempotency: IdempotencyOwnerRun,
		Acknowledgement: []AcknowledgementMatch{{Request: "rootRunId", Result: "rootRunId", Compare: AcknowledgementEcho}},
		Errors: []string{
			protocol.ErrRunNotFound.Error(), protocol.ErrRunNotRoot.Error(), protocol.ErrRunWaiting.Error(), protocol.ErrRunFinished.Error(),
			protocol.ErrRunStopping.Error(), protocol.ErrSessionBusy.Error(), protocol.ErrConditionStale.Error(), protocol.ErrHistoryChanged.Error(),
			protocol.ErrInputUnavailable.Error(), protocol.ErrCapabilityNotNeg.Error(),
		},
	}, func(service interface {
		SteerRun(context.Context, protocol.SteerRunRequest) (*protocol.Delivery, error)
	}, ctx context.Context, request protocol.SteerRunRequest,
	) (*protocol.Delivery, error) {
		return service.SteerRun(ctx, request)
	})

	registry.query(MethodMeta{
		Name: RunsGet, GoName: "GetRun",
		Errors: []string{protocol.ErrHistoryChanged.Error(), protocol.ErrRunNotFound.Error(), protocol.ErrCapabilityNotNeg.Error()},
	}, func(service interface {
		GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
	}, ctx context.Context, request protocol.GetRunRequest,
	) (*protocol.RunDetail, error) {
		return service.GetRun(ctx, request)
	})

	registry.query(MethodMeta{
		Name: RunsList, GoName: "ListRuns",
		CapabilityRules: append(descendantsRequireChildRuns("includeChildren"), CapabilityRule{When: []FieldCondition{{Field: "parentRunId", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureChildRuns}}),
		Errors:          []string{protocol.ErrHistoryChanged.Error(), protocol.ErrSessionNotFound.Error()},
	}, func(service interface {
		ListRuns(context.Context, protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error)
	}, ctx context.Context, request protocol.ListRunsRequest,
	) (*protocol.Page[protocol.Run], error) {
		return service.ListRuns(ctx, request)
	})
}
