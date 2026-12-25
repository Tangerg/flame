package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	RunsStart           Name = "runs.start"
	RunsRespond         Name = "runs.respond"
	RunsCancel          Name = "runs.cancel"
	RunsSteer           Name = "runs.steer"
	RunsGet             Name = "runs.get"
	RunsList            Name = "runs.list"
	InvocationsList     Name = "invocations.list"
	InvocationsAttempts Name = "invocations.attempts"
)

func registerRuns(registry *Registry) {
	registry.query(MethodMeta{Name: InvocationsAttempts, GoName: "ListAttempts", Errors: []protocol.ProblemKind{protocol.ErrCapabilityUnavailable}}, (*Handler).ListAttempts)
	registry.query(MethodMeta{Name: InvocationsList, GoName: "ListInvocations", Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrCapabilityUnavailable}}, (*Handler).ListInvocations)

	registry.runCommand(MethodMeta{
		Name: RunsStart, GoName: "StartRun",
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrConditionStale,
			protocol.ErrCapabilityUnavailable, protocol.ErrSessionBusy, protocol.ErrEffectUnresolved,
			protocol.ErrWorkspaceUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrModelUnavailable,
			protocol.ErrInputInvalid, protocol.ErrBindingInvalid, protocol.ErrBudgetExceeded,
			protocol.ErrTriggerBlocked, protocol.ErrPromptSourceTooLarge, protocol.ErrHooksInvalid,
		},
	}, (*Handler).StartRun)

	registry.runCommand(MethodMeta{
		Name: RunsRespond, GoName: "RespondRun",
		Acknowledgement: []AcknowledgementMatch{{Request: "rootRunId", Result: "rootRunId", Compare: AcknowledgementEcho}, {Request: "input", Result: "delivery", Compare: AcknowledgementPresence}},
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged,
			protocol.ErrCapabilityUnavailable, protocol.ErrPreviewChanged, protocol.ErrPreviewExpired,
			protocol.ErrRunFinished, protocol.ErrRunStopping, protocol.ErrAnswersIncomplete,
			protocol.ErrAnswerInvalid, protocol.ErrRequestClosed, protocol.ErrProposalChanged,
			protocol.ErrRuleConflict, protocol.ErrInputInvalid,
		},
	}, (*Handler).RespondRun)

	registry.command(MethodMeta{
		Name: RunsCancel, GoName: "CancelRun",
		Acknowledgement: []AcknowledgementMatch{{Request: "runId", Result: "runId", Compare: AcknowledgementEcho}},
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged,
			protocol.ErrCapabilityUnavailable, protocol.ErrRunNotCancellable,
		}, Result: reflect.TypeFor[*protocol.Cancellation](),
	}, (*Handler).replayCancellation)

	registry.runCommand(MethodMeta{
		Name: RunsSteer, GoName: "SteerRun",
		Acknowledgement: []AcknowledgementMatch{{Request: "rootRunId", Result: "rootRunId", Compare: AcknowledgementEcho}},
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged,
			protocol.ErrCapabilityUnavailable, protocol.ErrRunWaiting, protocol.ErrRunFinished,
			protocol.ErrRunStopping, protocol.ErrInputInvalid,
		},
	}, (*Handler).SteerRun)

	registry.query(MethodMeta{
		Name: RunsGet, GoName: "GetRun",
		Errors: []protocol.ProblemKind{protocol.ErrHistoryChanged, protocol.ErrNotFound, protocol.ErrCapabilityUnavailable},
	}, (*Handler).GetRun)

	registry.query(MethodMeta{
		Name: RunsList, GoName: "ListRuns",
		CapabilityRules: append(descendantsRequireChildRuns("includeChildren"), CapabilityRule{When: []FieldCondition{{Field: "parentRunId", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureChildRuns}}),
		Errors:          []protocol.ProblemKind{protocol.ErrHistoryChanged, protocol.ErrNotFound},
	}, (*Handler).ListRuns)
}
