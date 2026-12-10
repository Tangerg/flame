package protocol

import (
	"errors"
	"fmt"
	"slices"
)

type problemSpec struct {
	sentinel          error
	retryAfterSeconds int
	methodDeclarable  bool
	recovery          RecoveryAction
}

var problemSpecs = mustProblemSpecs([]problemSpec{
	frameworkProblem(ErrInvalidRequest, RecoveryStop),
	frameworkProblem(ErrInternalError, RecoveryStop),
	frameworkProblem(ErrMethodNotFound, RecoveryStop),
	frameworkProblem(ErrInvalidParams, RecoveryStop),
	declaredProblem(ErrSessionNotFound, RecoveryRefetch),
	declaredProblem(ErrShellNotFound, RecoveryRefetch),
	declaredProblem(ErrProjectNotFound, RecoveryRefetch),
	declaredProblem(ErrRunNotFound, RecoveryRefetch),
	declaredProblem(ErrItemNotFound, RecoveryRefetch),
	declaredProblem(ErrPluginUnavailable, RecoveryPromptUser),
	declaredProblem(ErrPluginNotFound, RecoveryPromptUser),
	declaredProblem(ErrPluginInUse, RecoveryPromptUser),
	declaredProblem(ErrPluginDisabled, RecoveryPromptUser),
	declaredProblem(ErrPluginStale, RecoveryPromptUser),
	declaredProblem(ErrPluginCommandRetired, RecoveryStop),
	declaredProblem(ErrPluginChanged, RecoveryPromptUser),
	declaredProblem(ErrMCPOwnedByInstallation, RecoveryPromptUser),
	declaredProblem(ErrMCPServerNotFound, RecoveryRefetch),
	declaredProblem(ErrSkillNotFound, RecoveryRefetch),
	declaredProblem(ErrSkillUnavailable, RecoveryPromptUser),
	declaredProblem(ErrMCPServerAlreadyExists, RecoveryRefetch),
	declaredProblem(ErrMCPServerDisabled, RecoveryRefetch),
	declaredProblem(ErrMCPAuthorizationAttemptNotFound, RecoveryStop),
	declaredProblem(ErrRunNotRoot, RecoveryRefetch),
	declaredProblem(ErrSessionBusy, RecoveryRefetch),
	declaredProblem(ErrRevisionConflict, RecoveryRefetch),
	declaredProblem(ErrInterruptNotOpen, RecoveryColdRecover),
	declaredProblem(ErrReplayUnavailable, RecoveryColdRecover),
	declaredProblem(ErrRunWaiting, RecoveryColdRecover),
	declaredProblem(ErrRunFinished, RecoveryColdRecover),
	declaredProblem(ErrStaleSegment, RecoveryRefetch),
	declaredProblem(ErrReplayCursorInvalid, RecoveryResubscribe),
	declaredProblem(ErrSessionHasActiveRun, RecoveryPromptUser),
	declaredProblem(ErrCapabilityNotNeg, RecoveryPromptUser),
	declaredProblem(ErrWorkspaceUnavailable, RecoveryPromptUser),
	declaredProblem(ErrWorkspaceFileNotFound, RecoveryRefetch),
	declaredProblem(ErrCheckpointUnavailable, RecoveryPromptUser),
	declaredProblem(ErrCheckpointConflict, RecoveryPromptUser),
	declaredProblem(ErrPromptSourceTooLarge, RecoveryPromptUser),
	declaredProblem(ErrPromptRejected, RecoveryStop),
	declaredProblem(ErrExportTooLarge, RecoveryPromptUser),
	declaredProblem(ErrUnsupportedMime, RecoveryPromptUser),
	declaredProblem(ErrPathOutsideRoot, RecoveryPromptUser),
	declaredProblem(ErrVcsUnavailable, RecoveryPromptUser),
	frameworkProblem(ErrInvalidProtocolVersion, RecoveryPromptUser),
	frameworkProblem(ErrIdempotencyConflict, RecoveryPromptUser),
	frameworkProblem(ErrIdempotencyStoreMismatch, RecoveryColdRecover),
	declaredProblem(ErrProviderError, RecoveryPromptUser),
	retryingProblem(ErrIdempotencyInProgress, 1),
})

func frameworkProblem(sentinel error, recovery RecoveryAction) problemSpec {
	return problemSpec{sentinel: sentinel, recovery: recovery}
}

func declaredProblem(sentinel error, recovery RecoveryAction) problemSpec {
	return problemSpec{sentinel: sentinel, methodDeclarable: true, recovery: recovery}
}

func retryingProblem(sentinel error, retryAfterSeconds int) problemSpec {
	return problemSpec{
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
	if data.ActiveRun != nil {
		data.ActiveRun = new(*data.ActiveRun)
	}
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
