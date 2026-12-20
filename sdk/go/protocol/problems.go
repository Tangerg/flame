package protocol

import (
	"errors"
	"fmt"
	"slices"
)

const (
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
	RPCInternalError  = -32603
	rpcAccess         = -32001
	rpcConnection     = -32002
	rpcCommand        = -32003
	rpcCondition      = -32004
	rpcCursor         = -32005
	rpcLimit          = -32006
	rpcUnavailable    = -32007
	rpcDomain         = -32010
)

type problemSpec struct {
	rpcCode           int
	sentinel          error
	retryAfterSeconds int
	methodDeclarable  bool
	recovery          RecoveryAction
}

var problemSpecs = mustProblemSpecs([]problemSpec{
	frameworkProblem(ErrInvalidRequest, rpcInvalidRequest, RecoveryStop),
	frameworkProblem(ErrInternalError, RPCInternalError, RecoveryStop),
	frameworkProblem(ErrMethodNotFound, rpcMethodNotFound, RecoveryStop),
	frameworkProblem(ErrInvalidParams, rpcInvalidParams, RecoveryStop),
	declaredProblem(ErrSessionNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrShellNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrProjectNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrRunNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrItemNotCommitted, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrResultUnavailable, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrItemNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrRangeInvalid, rpcDomain, RecoveryStop),
	declaredProblem(ErrInputUnavailable, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrHistoryChanged, rpcCursor, RecoveryRefetch),
	declaredProblem(ErrPlanUnavailable, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrPluginUnavailable, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrPluginNotFound, rpcAccess, RecoveryPromptUser),
	declaredProblem(ErrPluginInUse, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrPluginDisabled, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrSourceChanged, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrAudienceForbidden, rpcAccess, RecoveryStop),
	declaredProblem(ErrReleaseUnavailable, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrContractInvalid, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrPluginCommandRetired, rpcCommand, RecoveryStop),
	declaredProblem(ErrPluginChanged, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrMCPOwnedByInstallation, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrMCPServerNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrSkillNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrSkillUnavailable, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrMCPServerAlreadyExists, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrMCPServerDisabled, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrMCPAuthorizationAttemptNotFound, rpcAccess, RecoveryStop),
	declaredProblem(ErrRunNotRoot, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrSessionBusy, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrMaintenancePending, rpcDomain, RecoveryColdRecover),
	declaredProblem(ErrRunStopping, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrRunNotCancellable, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrNotResumable, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrPreviewExpired, rpcCondition, RecoveryRefetch),
	declaredProblem(ErrPreviewChanged, rpcCondition, RecoveryRefetch),
	declaredProblem(ErrTriggerBlocked, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrBudgetExceeded, rpcLimit, RecoveryPromptUser),
	declaredProblem(ErrInputInvalid, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrEditForbidden, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrRememberForbidden, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrProposalChanged, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrAnswersIncomplete, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrAnswerInvalid, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrRequestClosed, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrConditionStale, rpcCondition, RecoveryRefetch),
	declaredProblem(ErrModeForbidden, rpcDomain, RecoveryReauthenticate),
	declaredProblem(ErrRevisionConflict, rpcCondition, RecoveryRefetch),
	declaredProblem(ErrInterruptNotOpen, rpcDomain, RecoveryColdRecover),
	declaredProblem(ErrReplayUnavailable, rpcCursor, RecoveryColdRecover),
	declaredProblem(ErrRunWaiting, rpcDomain, RecoveryColdRecover),
	declaredProblem(ErrRunFinished, rpcDomain, RecoveryColdRecover),
	declaredProblem(ErrStaleSegment, rpcCondition, RecoveryRefetch),
	declaredProblem(ErrReplayCursorInvalid, rpcCursor, RecoveryResubscribe),
	declaredProblem(ErrCapabilityNotNeg, rpcConnection, RecoveryPromptUser),
	declaredProblem(ErrBindingInvalid, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrBindingLocked, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrIsolationUnavailable, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrWorkspaceUnavailable, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrWorkspaceFileNotFound, rpcAccess, RecoveryRefetch),
	declaredProblem(ErrCheckpointUnavailable, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrCheckpointConflict, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrPromptSourceTooLarge, rpcLimit, RecoveryPromptUser),
	declaredProblem(ErrPromptRejected, rpcDomain, RecoveryStop),
	declaredProblem(ErrExportTooLarge, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrUnsupportedMime, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrRuleInvalid, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrRuleConflict, rpcDomain, RecoveryRefetch),
	declaredProblem(ErrDiagnosticForbidden, rpcAccess, RecoveryStop),
	declaredProblem(ErrPathForbidden, rpcAccess, RecoveryPromptUser),
	declaredProblem(ErrVcsUnavailable, rpcDomain, RecoveryPromptUser),
	frameworkProblem(ErrRevisionMismatch, rpcConnection, RecoveryPromptUser),
	declaredProblem(ErrDispatchUnconfirmed, rpcCommand, RecoveryStop),
	frameworkProblem(ErrIdempotencyConflict, rpcCommand, RecoveryPromptUser),
	frameworkProblem(ErrIdempotencyStoreMismatch, rpcConnection, RecoveryColdRecover),
	declaredProblem(ErrProviderError, rpcDomain, RecoveryPromptUser),
	declaredProblem(ErrModelUnavailable, rpcDomain, RecoveryPromptUser),
	retryingProblem(ErrIdempotencyInProgress, rpcCommand, 1),
})

func frameworkProblem(sentinel error, code int, recovery RecoveryAction) problemSpec {
	return problemSpec{rpcCode: code, sentinel: sentinel, recovery: recovery}
}

func declaredProblem(sentinel error, code int, recovery RecoveryAction) problemSpec {
	return problemSpec{rpcCode: code, sentinel: sentinel, methodDeclarable: true, recovery: recovery}
}

func retryingProblem(sentinel error, code int, retryAfterSeconds int) problemSpec {
	return problemSpec{
		rpcCode:           code,
		sentinel:          sentinel,
		retryAfterSeconds: retryAfterSeconds,
		recovery:          RecoveryWaitRetryAfter,
	}
}

// Failure carries a validated public problem and its local cause. Success is a nil interface.
type Failure interface {
	error
	Problem() ProblemData
	RPCData() RPCFailureData
	withCause(error) Failure
}

type operationFailure struct {
	cause           error
	data            ProblemData
	recordedOutcome bool
}

type problemDetailed interface {
	error
	Enrich(*ProblemData)
}

func (f *operationFailure) Error() string {
	if f.data.Detail != "" {
		return f.data.Detail
	}
	return f.data.Type
}

func (f *operationFailure) Unwrap() error { return f.cause }

func (f *operationFailure) Problem() ProblemData {
	return cloneProblemData(f.data)
}

func (f *operationFailure) RPCData() RPCFailureData {
	return RPCFailureData{Problem: f.Problem(), RecordedOutcome: f.recordedOutcome}
}

func (f *operationFailure) withCause(err error) Failure {
	if err == f {
		return f
	}
	wrapped := *f
	wrapped.cause = err
	return &wrapped
}

func NewFailure(kind error, detail string, causes ...error) Failure {
	cause := errors.Join(append([]error{kind}, causes...)...)
	spec, ok := problemSpecForError(kind)
	if !ok {
		return internalFailure(cause)
	}
	return spec.failure(detail, cause)
}

func ProjectError(err error) Failure {
	if err == nil {
		return nil
	}
	if failure, ok := errors.AsType[Failure](err); ok {
		return failure.withCause(err)
	}
	spec, ok := problemSpecForError(err)
	if !ok {
		return internalFailure(err)
	}
	detail := err.Error()
	if detail == spec.sentinel.Error() {
		detail = ""
	}
	return spec.failure(detail, err)
}

func InvalidParameters(err error) Failure {
	return NewFailure(ErrInvalidParams, err.Error(), err)
}

func (s problemSpec) failure(detail string, cause error) Failure {
	data := s.problem(detail)
	if detailed, ok := errors.AsType[problemDetailed](cause); ok && s.sentinel != ErrInternalError && errors.Is(detailed, s.sentinel) {
		detailed.Enrich(&data)
	}
	if s.sentinel == ErrInvalidParams {
		if constraint, ok := errors.AsType[*ConstraintError](cause); ok {
			data.Errors = constraint.Fields
		}
	}
	data = cloneProblemData(data)
	if ValidateWireTree(data) != nil {
		return internalFailure(cause)
	}
	return &operationFailure{cause: cause, data: data}
}

func (s problemSpec) problem(detail string) ProblemData {
	return ProblemData{
		Type:              s.sentinel.Error(),
		Detail:            detail,
		RetryAfterSeconds: s.retryAfterSeconds,
	}
}

func internalFailure(cause error) Failure {
	spec, _ := problemSpecForType(ProblemInternalError)
	return &operationFailure{
		cause: errors.Join(ErrInternalError, cause),
		data:  spec.problem("the runtime could not complete the request"),
	}
}

// DecodeRecordedFailure restores the outcome from a matched durable receipt.
func DecodeRecordedFailure(data ProblemData) (Failure, error) {
	if err := ValidateWireTree(data); err != nil {
		return nil, err
	}
	return decodedFailure(data, true)
}

func DecodeRPCFailure(encoded []byte) (Failure, error) {
	var data RPCFailureData
	if err := DecodeResponse(encoded, &data); err != nil {
		return nil, err
	}
	return decodedFailure(data.Problem, data.RecordedOutcome)
}

func decodedFailure(data ProblemData, recorded bool) (Failure, error) {
	spec, ok := problemSpecForType(data.Type)
	if !ok {
		return nil, errors.New("unknown operation problem type")
	}
	return &operationFailure{
		cause:           spec.sentinel,
		data:            cloneProblemData(data),
		recordedOutcome: recorded,
	}, nil
}

func cloneProblemData(data ProblemData) ProblemData {
	data.RequiredCapabilities = slices.Clone(data.RequiredCapabilities)
	data.Errors = slices.Clone(data.Errors)
	return data
}

func RecoveryFor(problemType string) (RecoveryAction, bool) {
	spec, ok := problemSpecForType(problemType)
	return spec.recovery, ok
}

func IsMethodProblemType(problemType string) bool {
	spec, ok := problemSpecForType(problemType)
	return ok && spec.methodDeclarable
}

func ProblemCode(problemType string) (int, bool) {
	spec, ok := problemSpecForType(problemType)
	return spec.rpcCode, ok
}

func ProblemCodes() map[string]int {
	codes := make(map[string]int, len(problemSpecs))
	for _, spec := range problemSpecs {
		codes[spec.sentinel.Error()] = spec.rpcCode
	}
	return codes
}

func ProblemTypes() []string {
	out := make([]string, 0, len(problemSpecs))
	for _, spec := range problemSpecs {
		out = append(out, spec.sentinel.Error())
	}
	return out
}

func RetryAfterFor(problemType string) int {
	spec, _ := problemSpecForType(problemType)
	return spec.retryAfterSeconds
}

func problemSpecForError(err error) (problemSpec, bool) {
	for _, spec := range problemSpecs {
		if errors.Is(err, spec.sentinel) {
			return spec, true
		}
	}
	return problemSpec{}, false
}

func problemSpecForType(problemType string) (problemSpec, bool) {
	for _, spec := range problemSpecs {
		if spec.sentinel.Error() == problemType {
			return spec, true
		}
	}
	return problemSpec{}, false
}

func mustProblemSpecs(specs []problemSpec) []problemSpec {
	seen := make(map[string]bool, len(specs))
	for index, spec := range specs {
		switch {
		case spec.rpcCode == 0:
			panic(fmt.Sprintf("operation: problem spec %d has no RPC category", index))
		case spec.sentinel == nil:
			panic(fmt.Sprintf("operation: problem spec %d has no sentinel", index))
		case seen[spec.sentinel.Error()]:
			panic(fmt.Sprintf("operation: problem type %q is registered twice", spec.sentinel))
		case !spec.recovery.Valid():
			panic(fmt.Sprintf("operation: problem type %q has invalid recovery %q", spec.sentinel, spec.recovery))
		case spec.recovery == RecoveryWaitRetryAfter && spec.retryAfterSeconds <= 0:
			panic(fmt.Sprintf("operation: problem type %q waits without retryAfterSeconds", spec.sentinel))
		case spec.recovery != RecoveryWaitRetryAfter && spec.retryAfterSeconds != 0:
			panic(fmt.Sprintf("operation: problem type %q publishes retryAfterSeconds for recovery %q", spec.sentinel, spec.recovery))
		}
		seen[spec.sentinel.Error()] = true
	}
	return specs
}

// DecodeProblem restores a failure a transport carried as its problem type and detail.
func DecodeProblem(problemType, detail string) (Failure, error) {
	return decodedFailure(ProblemData{Type: problemType, Detail: detail}, false)
}
