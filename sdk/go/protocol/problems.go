package protocol

import (
	"cmp"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	rpcParse          = -32700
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

// Common problems may arise at the transport or admission boundary. A
// dynamically bound extension inherits command failures only for commands.
const (
	ProblemCommon  = "common"
	ProblemCommand = "command"
	ProblemMethod  = "method"
)

type problemSpec struct {
	rpcCode          int
	sentinel         ProblemKind
	methodDeclarable bool
	recovery         Recovery
}

var problemSpecs = mustProblemSpecs([]problemSpec{
	frameworkProblem(ErrParseError, rpcParse, RecoverFix),
	frameworkProblem(ErrInvalidRequest, rpcInvalidRequest, RecoverFix),
	frameworkProblem(ErrMethodNotFound, rpcMethodNotFound, RecoverFix),
	frameworkProblem(ErrInvalidParams, rpcInvalidParams, RecoverFix),
	frameworkProblem(ErrInternal, RPCInternalError, RecoverLookup),
	frameworkProblem(ErrUnauthenticated, rpcAccess, RecoverReauthorize),
	frameworkProblem(ErrForbidden, rpcAccess, RecoverNone),
	declaredProblem(ErrNotFound, rpcAccess, RecoverRefresh),
	frameworkProblem(ErrAudienceForbidden, rpcAccess, RecoverNone),
	declaredProblem(ErrLookupForbidden, rpcAccess, RecoverNone),
	frameworkProblem(ErrRevisionMismatch, rpcConnection, RecoverUpgrade),
	frameworkProblem(ErrScopeMismatch, rpcConnection, RecoverRefresh),
	declaredProblem(ErrCapabilityUnavailable, rpcConnection, RecoverReview),
	frameworkProblem(ErrDeliveryMismatch, rpcConnection, RecoverFix),
	frameworkProblem(ErrKeyConflict, rpcCommand, RecoverReview),
	frameworkProblem(ErrCommandProcessing, rpcCommand, RecoverLookup),
	frameworkProblem(ErrCommandRetired, rpcCommand, RecoverNone),
	frameworkProblem(ErrDispatchUnconfirmed, rpcCommand, RecoverLookup),
	declaredProblem(ErrVersionConflict, rpcCondition, RecoverRefresh),
	declaredProblem(ErrConditionStale, rpcCondition, RecoverRefresh),
	declaredProblem(ErrPreviewExpired, rpcCondition, RecoverRefresh),
	declaredProblem(ErrPreviewChanged, rpcCondition, RecoverRefresh),
	declaredProblem(ErrCursorInvalid, rpcCursor, RecoverFix),
	declaredProblem(ErrCursorExpired, rpcCursor, RecoverRefresh),
	declaredProblem(ErrHistoryChanged, rpcCursor, RecoverRefresh),
	declaredProblem(ErrAccessChanged, rpcCursor, RecoverReauthorize),
	frameworkProblem(ErrTooLarge, rpcLimit, RecoverFix),
	frameworkProblem(ErrQuotaExceeded, rpcLimit, RecoverWait),
	frameworkProblem(ErrRateLimited, rpcLimit, RecoverWait),
	frameworkProblem(ErrOperationLimited, rpcLimit, RecoverFix),
	frameworkProblem(ErrUnavailable, rpcUnavailable, RecoverWait),
	frameworkProblem(ErrPluginUnavailable, rpcUnavailable, RecoverWait),
	frameworkProblem(ErrServerUnavailable, rpcUnavailable, RecoverWait),
	frameworkProblem(ErrDeadline, rpcUnavailable, RecoverLookup),
	frameworkProblem(ErrInterrupted, rpcUnavailable, RecoverLookup),
	frameworkProblem(ErrOutcomeUnknown, rpcUnavailable, RecoverReview),
	declaredProblem(ErrAnswerInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrAnswersIncomplete, rpcDomain, RecoverRefresh),
	declaredProblem(ErrArchiveInvalid, rpcDomain, RecoverReview),
	declaredProblem(ErrArchiveRevision, rpcDomain, RecoverUpgrade),
	declaredProblem(ErrAssetForbidden, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrAuthExpired, rpcDomain, RecoverReview),
	declaredProblem(ErrAuthInProgress, rpcDomain, RecoverLookup),
	declaredProblem(ErrAuthUnsupported, rpcDomain, RecoverFix),
	declaredProblem(ErrBindingInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrBindingLocked, rpcDomain, RecoverReview),
	declaredProblem(ErrBindingStale, rpcDomain, RecoverRefresh),
	declaredProblem(ErrBoundaryInvalid, rpcDomain, RecoverRefresh),
	declaredProblem(ErrBudgetExceeded, rpcDomain, RecoverReview),
	declaredProblem(ErrCatalogUnavailable, rpcDomain, RecoverWait),
	declaredProblem(ErrChangeInvalid, rpcDomain, RecoverRefresh),
	declaredProblem(ErrComponentInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrCompositionInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrConfigInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrContentGone, rpcDomain, RecoverRefresh),
	declaredProblem(ErrContractInvalid, rpcDomain, RecoverReview),
	declaredProblem(ErrDependencyInUse, rpcDomain, RecoverReview),
	declaredProblem(ErrDependencyMissing, rpcDomain, RecoverReview),
	declaredProblem(ErrDiagnosticForbidden, rpcDomain, RecoverNone),
	declaredProblem(ErrEditForbidden, rpcDomain, RecoverFix),
	declaredProblem(ErrEffectUnresolved, rpcDomain, RecoverLookup),
	declaredProblem(ErrEmbeddingIncompatible, rpcDomain, RecoverReview),
	declaredProblem(ErrEndpointForbidden, rpcDomain, RecoverFix),
	declaredProblem(ErrExportTooLarge, rpcDomain, RecoverReview),
	declaredProblem(ErrGoalExists, rpcDomain, RecoverRefresh),
	declaredProblem(ErrGoalLocked, rpcDomain, RecoverReview),
	declaredProblem(ErrGoalStale, rpcDomain, RecoverRefresh),
	declaredProblem(ErrGrantRequired, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrHooksInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrIdentityConflict, rpcDomain, RecoverReview),
	declaredProblem(ErrInputInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrInputUnavailable, rpcDomain, RecoverRefresh),
	declaredProblem(ErrIsolationUnavailable, rpcDomain, RecoverReview),
	declaredProblem(ErrItemNotCommitted, rpcDomain, RecoverLookup),
	declaredProblem(ErrLaunchForbidden, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrLocaleMissing, rpcDomain, RecoverRefresh),
	declaredProblem(ErrLocationInvalid, rpcDomain, RecoverRefresh),
	declaredProblem(ErrMaintenancePending, rpcDomain, RecoverLookup),
	declaredProblem(ErrMediaUnsupported, rpcDomain, RecoverFix),
	declaredProblem(ErrModeForbidden, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrModelUnavailable, rpcDomain, RecoverReview),
	declaredProblem(ErrNotResumable, rpcDomain, RecoverRefresh),
	declaredProblem(ErrOffsetInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrOperationUnknown, rpcDomain, RecoverRefresh),
	declaredProblem(ErrOutputReleased, rpcDomain, RecoverNone),
	declaredProblem(ErrPackageInvalid, rpcDomain, RecoverReview),
	declaredProblem(ErrPathForbidden, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrPlanUnavailable, rpcDomain, RecoverRefresh),
	declaredProblem(ErrPluginInUse, rpcDomain, RecoverLookup),
	declaredProblem(ErrPluginRefused, rpcDomain, RecoverReview),
	declaredProblem(ErrPolicyInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrPromptSourceTooLarge, rpcDomain, RecoverFix),
	declaredProblem(ErrProposalChanged, rpcDomain, RecoverRefresh),
	declaredProblem(ErrRangeInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrRealmInvalid, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrRecoveryRequired, rpcDomain, RecoverLookup),
	declaredProblem(ErrReleaseUnavailable, rpcDomain, RecoverRefresh),
	declaredProblem(ErrRememberForbidden, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrRendererUnavailable, rpcDomain, RecoverReview),
	declaredProblem(ErrRequestClosed, rpcDomain, RecoverRefresh),
	declaredProblem(ErrResultUnavailable, rpcDomain, RecoverReview),
	declaredProblem(ErrRoleInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrRuleConflict, rpcDomain, RecoverRefresh),
	declaredProblem(ErrRuleInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrRunFinished, rpcDomain, RecoverRefresh),
	declaredProblem(ErrRunStopping, rpcDomain, RecoverWait),
	declaredProblem(ErrRunWaiting, rpcDomain, RecoverRefresh),
	declaredProblem(ErrSecretInvalid, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrServerBusy, rpcDomain, RecoverLookup),
	declaredProblem(ErrServerDisabled, rpcDomain, RecoverReview),
	declaredProblem(ErrServerExists, rpcDomain, RecoverFix),
	declaredProblem(ErrServerManaged, rpcDomain, RecoverReview),
	declaredProblem(ErrSessionBusy, rpcDomain, RecoverWait),
	declaredProblem(ErrShellRunning, rpcDomain, RecoverWait),
	declaredProblem(ErrSourceChanged, rpcDomain, RecoverRefresh),
	declaredProblem(ErrSourceUnsettled, rpcDomain, RecoverWait),
	declaredProblem(ErrSourceUntrusted, rpcDomain, RecoverReauthorize),
	declaredProblem(ErrTargetInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrTaskConflict, rpcDomain, RecoverReview),
	declaredProblem(ErrTaskInUse, rpcDomain, RecoverReview),
	declaredProblem(ErrTaskNotReady, rpcDomain, RecoverWait),
	declaredProblem(ErrTopicInvalid, rpcDomain, RecoverFix),
	declaredProblem(ErrTriggerBlocked, rpcDomain, RecoverWait),
	declaredProblem(ErrVcsUnavailable, rpcDomain, RecoverReview),
	declaredProblem(ErrWorkspaceChanged, rpcDomain, RecoverRefresh),
	declaredProblem(ErrWorkspaceUnavailable, rpcDomain, RecoverReview),
})

func frameworkProblem(sentinel ProblemKind, code int, recovery Recovery) problemSpec {
	return problemSpec{rpcCode: code, sentinel: sentinel, recovery: recovery}
}

func declaredProblem(sentinel ProblemKind, code int, recovery Recovery) problemSpec {
	return problemSpec{rpcCode: code, sentinel: sentinel, methodDeclarable: true, recovery: recovery}
}

// A Failure preserves the original cause locally. Its projection is the only
// data visible to other processes, including replay after a lost response.
type Failure interface {
	error
	Problem() FailureData
	Recorded() bool
	withCause(error) Failure
}

type operationFailure struct {
	cause error
	data  FailureData
}

type problemDetailed interface {
	error
	Enrich(*FailureData)
}

func (f *operationFailure) Error() string { return f.data.Text() }

func (f *operationFailure) Unwrap() error { return f.cause }

func (f *operationFailure) Problem() FailureData { return *f.data.Clone() }

func (f *operationFailure) Recorded() bool { return f.data.Recorded != nil && *f.data.Recorded }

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

// WithRegistration is used at the command boundary when admission or a
// durable lookup has established whether a refusal consumed the key.
func WithRegistration(failure Failure, recorded bool) Failure {
	data := failure.Problem()
	data.Recorded = new(recorded)
	return &operationFailure{cause: errors.Unwrap(failure), data: data}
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
	if spec.sentinel == ErrInternal {
		return internalFailure(err)
	}
	return spec.failure(err.Error(), err)
}

func InvalidParameters(err error) Failure {
	return NewFailure(ErrInvalidParams, err.Error(), err)
}

func (s problemSpec) failure(detail string, cause error) Failure {
	data := s.problem(detail)
	if detailed, ok := errors.AsType[problemDetailed](cause); ok && s.sentinel != ErrInternal && errors.Is(detailed, s.sentinel) {
		detailed.Enrich(&data)
	}
	if s.sentinel == ErrInvalidParams || s.sentinel == ErrPolicyInvalid {
		if constraint, ok := errors.AsType[*ConstraintError](cause); ok {
			if len(constraint.Fields) > 0 {
				data.Field = string(constraint.Fields[0].Field)
			}
		} else if semantic, ok := errors.AsType[*json.SemanticError](cause); ok {
			data.Field = string(semantic.JSONPointer)
		}
	}
	if ValidateWireTree(data) != nil {
		return internalFailure(cause)
	}
	return &operationFailure{cause: cause, data: data}
}

func (s problemSpec) problem(detail string) FailureData {
	return failureData(s.sentinel.Code(), detail, s.recovery)
}

func failureData(code, detail string, recovery Recovery) FailureData {
	data := FailureData{Code: code, Recovery: recovery}
	// The text of a bare problem kind is its code.
	if detail != code {
		data.Message = detail
	}
	if data.Recovery == RecoverWait {
		data.RetryAfterMS = time.Second.Milliseconds()
	}
	return data
}

// Text describes a problem where a text is required.
func (data FailureData) Text() string { return cmp.Or(data.Message, data.Code) }

// Refusal carries a problem through Frame. DecodeProblem reads it again.
func (data FailureData) Refusal() *frame.Refusal {
	return &frame.Refusal{Code: data.Code, Message: data.Text()}
}

// Undecided reports a problem that leaves open what became of its command. A
// problem that the method declares is always a decision, even if it sends the
// caller to look up an earlier effect.
func (data FailureData) Undecided() bool {
	spec, ok := problemSpecForType(data.Code)
	return ok && !spec.methodDeclarable && spec.recovery == RecoverLookup
}

// RefusalOf reports the problem of a command that had no effect. After any other
// error the command may still have been carried out.
func RefusalOf(err error) (FailureData, bool) {
	failure, answered := errors.AsType[Failure](err)
	if !answered {
		return FailureData{}, false
	}
	problem := failure.Problem()
	return problem, !problem.Undecided()
}

func internalFailure(cause error) Failure {
	spec, _ := problemSpecForType(ProblemInternalError)
	return &operationFailure{
		cause: errors.Join(ErrInternal, cause),
		data:  spec.problem(""),
	}
}

// DecodeRecordedFailure restores the outcome from a matched durable receipt.
func DecodeRecordedFailure(data FailureData) (Failure, error) {
	if err := ValidateWireTree(data); err != nil {
		return nil, err
	}
	if data.Recorded != nil && !*data.Recorded {
		return nil, ErrInvalidResponse
	}
	data.Recorded = new(true)
	return decodedFailure(*data.Clone())
}

func DecodeRPCFailure(encoded []byte) (Failure, error) {
	var data FailureData
	if err := DecodeResponse(encoded, &data); err != nil {
		return nil, err
	}
	return decodedFailure(data)
}

func decodedFailure(data FailureData) (Failure, error) {
	spec, ok := problemSpecForType(data.Code)
	if !ok || data.Recovery != spec.recovery ||
		data.Plugin != nil && spec.sentinel != ErrPluginRefused ||
		spec.sentinel == ErrAuthInProgress && data.Ref == nil {
		return nil, ErrInvalidResponse
	}
	return &operationFailure{cause: spec.sentinel, data: data}, nil
}

func (data *FailureData) Clone() *FailureData {
	if data == nil {
		return nil
	}
	copy := *data
	if data.Recorded != nil {
		copy.Recorded = new(*data.Recorded)
	}
	if data.Plugin != nil {
		copy.Plugin = new(*data.Plugin)
	}
	if data.Ref != nil {
		copy.Ref = new(*data.Ref)
	}
	return &copy
}

func RecoveryFor(problemType string) (Recovery, bool) {
	spec, ok := problemSpecForType(problemType)
	return spec.recovery, ok
}

func ProblemType(err error) string {
	if failure, ok := errors.AsType[Failure](err); ok {
		return failure.Problem().Code
	}
	kind, _ := errors.AsType[ProblemKind](err)
	return kind.Code()
}

func ProblemScope(problemType string) string {
	spec, ok := problemSpecForType(problemType)
	switch {
	case !ok:
		return ""
	case spec.rpcCode == rpcCommand:
		return ProblemCommand
	case spec.methodDeclarable:
		return ProblemMethod
	default:
		return ProblemCommon
	}
}

func ProblemCode(problemType string) (int, bool) {
	spec, ok := problemSpecForType(problemType)
	return spec.rpcCode, ok
}

func ProblemCodes() map[string]int {
	codes := make(map[string]int, len(problemSpecs))
	for _, spec := range problemSpecs {
		codes[spec.sentinel.Code()] = spec.rpcCode
	}
	return codes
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
		if spec.sentinel.Code() == problemType {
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
		case spec.sentinel == "":
			panic(fmt.Sprintf("operation: problem spec %d has no sentinel", index))
		case seen[spec.sentinel.Code()]:
			panic(fmt.Sprintf("operation: problem type %q is registered twice", spec.sentinel))
		case spec.recovery == "":
			panic(fmt.Sprintf("operation: problem type %q has no recovery", spec.sentinel))
		}
		seen[spec.sentinel.Code()] = true
	}
	return specs
}

// DecodeProblem restores a failure a transport carried as its problem type and detail.
func DecodeProblem(problemType, detail string) (Failure, error) {
	spec, ok := problemSpecForType(problemType)
	if !ok {
		return nil, ErrInvalidResponse
	}
	return &operationFailure{cause: spec.sentinel, data: spec.problem(detail)}, nil
}

func ReferencedFailure(kind error, reference Ref, message string, cause error) Failure {
	spec, ok := problemSpecForError(kind)
	if !ok {
		return internalFailure(cause)
	}
	data := spec.problem(message)
	data.Ref = &reference
	return &operationFailure{cause: errors.Join(kind, cause), data: data}
}

func ProviderRefusal(failure PluginFailure) Failure {
	spec, _ := problemSpecForType(PluginRefused)
	data := spec.problem("")
	data.Plugin = &failure
	return &operationFailure{cause: ErrPluginRefused, data: data}
}
