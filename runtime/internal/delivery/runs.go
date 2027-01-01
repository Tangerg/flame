package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	RunsStart       Name = "runs.start"
	RunsRespond     Name = "runs.respond"
	RunsCancel      Name = "runs.cancel"
	RunsSteer       Name = "runs.steer"
	RunsGet         Name = "runs.get"
	RunsList        Name = "runs.list"
	SessionsCompact Name = "sessions.compact"
)

func registerRuns(registry *Registry) {
	registry.runCommand(MethodMeta{
		Name: RunsStart, GoName: "StartRun",
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrConditionStale,
			protocol.ErrCapabilityUnavailable, protocol.ErrSessionBusy, protocol.ErrEffectUnresolved,
			protocol.ErrWorkspaceUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrModelUnavailable,
			protocol.ErrInputInvalid, protocol.ErrBindingInvalid, protocol.ErrBudgetExceeded,
			protocol.ErrTriggerBlocked, protocol.ErrIdentityConflict, protocol.ErrHooksInvalid,
			protocol.ErrPluginRefused,
		},
	}, runs.CommandStartOpening, immediate((*handler).admitStart), startAdmission)

	registry.runCommand(MethodMeta{
		Name: SessionsCompact, GoName: "CompactSession",
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrConditionStale,
			protocol.ErrNothingToCompact, protocol.ErrSessionBusy, protocol.ErrEffectUnresolved,
			protocol.ErrWorkspaceUnavailable, protocol.ErrIsolationUnavailable, protocol.ErrModelUnavailable,
			protocol.ErrBindingInvalid, protocol.ErrHooksInvalid,
		},
	}, runs.CommandCompactionOpening, immediate((*handler).admitCompaction), compactionAdmission)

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
	}, runs.CommandResumeOpening, immediate((*handler).admitResponse), responseAdmission)

	registry.runCommand(MethodMeta{
		Name: RunsCancel, GoName: "CancelRun",
		Acknowledgement: []AcknowledgementMatch{{Request: "runId", Result: "runId", Compare: AcknowledgementEcho}},
		Errors:          []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrCapabilityUnavailable},
	}, runs.CommandCancellation, (*handler).acceptCancellation, cancelAdmission)

	registry.runCommand(MethodMeta{
		Name: RunsSteer, GoName: "SteerRun",
		Acknowledgement: []AcknowledgementMatch{{Request: "rootRunId", Result: "rootRunId", Compare: AcknowledgementEcho}},
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrHistoryChanged,
			protocol.ErrCapabilityUnavailable, protocol.ErrRunWaiting, protocol.ErrRunFinished,
			protocol.ErrRunStopping, protocol.ErrSessionBusy, protocol.ErrInputInvalid,
		},
	}, runs.CommandSteerInput, immediate((*handler).admitSteer), inputAdmission)

	registry.query(MethodMeta{
		Name: RunsGet, GoName: "GetRun",
		Errors: []protocol.ProblemKind{protocol.ErrHistoryChanged, protocol.ErrNotFound, protocol.ErrCapabilityUnavailable},
	}, (*handler).GetRun)

	registry.query(MethodMeta{
		Name: RunsList, GoName: "ListRuns",
		CapabilityRules: append(descendantsRequireChildRuns("includeChildren"), CapabilityRule{When: []FieldCondition{{Field: "parentRunId", Operator: OperatorPresent}}, Requires: []string{protocol.FeatureChildRuns}}),
		Errors:          []protocol.ProblemKind{protocol.ErrHistoryChanged, protocol.ErrNotFound},
	}, (*handler).ListRuns)
}
