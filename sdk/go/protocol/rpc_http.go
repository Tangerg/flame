package protocol

import (
	"errors"
	"maps"
)

const (
	InfoPath             = "/info"
	RPCCallStatus        = 200
	RPCDocumentMediaType = "application/json"
	RPCStreamMediaType   = "text/event-stream"
	HTTPProblemMediaType = "application/problem+json"
)

type RuntimeInfo struct {
	Product  string `json:"product"`
	Revision string `json:"revision"`
	Build    string `json:"build"`
}

type HTTPProblem struct {
	RequestID         string      `json:"requestId"`
	Failure           FailureData `json:"failure"`
	SupportedRevision string      `json:"supportedRevision,omitempty"`
}

const (
	ErrMethodNotAllowed = ProblemKind("method_not_allowed")
	ErrUnsupportedMedia = ProblemKind("unsupported_media")
	ErrContentInvalid   = ProblemKind("content_invalid")
	ErrDigestMismatch   = ProblemKind("digest_mismatch")
	ErrPurposeForbidden = ProblemKind("purpose_forbidden")
)

type HTTPFailureSpec struct {
	Status   int
	Recovery Recovery
	sentinel ProblemKind
}

var httpFailures = func() map[string]HTTPFailureSpec {
	specs := map[string]HTTPFailureSpec{}
	for _, entry := range []HTTPFailureSpec{
		{405, RecoverFix, ErrMethodNotAllowed},
		{415, RecoverFix, ErrUnsupportedMedia},
		{422, RecoverFix, ErrContentInvalid},
		{422, RecoverFix, ErrDigestMismatch},
		{403, RecoverNone, ErrPurposeForbidden},
	} {
		specs[entry.sentinel.Code()] = entry
	}
	for kind, status := range map[ProblemKind]int{
		ErrInvalidRequest: 400, ErrDeliveryMismatch: 406, ErrUnauthenticated: 401, ErrForbidden: 403, ErrNotFound: 404,
		ErrRevisionMismatch: 409, ErrScopeMismatch: 409, ErrKeyConflict: 409, ErrCommandRetired: 409, ErrContentGone: 410,
		ErrTooLarge: 413, ErrRangeInvalid: 416, ErrQuotaExceeded: 429, ErrRateLimited: 429,
		ErrInternal: 500, ErrUnavailable: 503, ErrCommandProcessing: 503,
	} {
		recovery, ok := RecoveryFor(kind.Code())
		if !ok {
			panic("protocol: no recovery for HTTP failure " + kind.Code())
		}
		specs[kind.Code()] = HTTPFailureSpec{status, recovery, kind}
	}
	return specs
}()

func HTTPFailures() map[string]HTTPFailureSpec { return maps.Clone(httpFailures) }

func NewHTTPProblem(requestID string, kind error, message string) (HTTPProblem, int) {
	code := ProblemType(kind)
	spec, ok := httpFailures[code]
	if !ok {
		panic("protocol: unregistered HTTP failure " + code)
	}
	problem := HTTPProblem{RequestID: requestID, Failure: failureData(code, message, spec.Recovery)}
	if failure, ok := errors.AsType[Failure](kind); ok {
		problem.Failure.Recorded = failure.Problem().Recorded
	} else if spec.Status < 500 {
		problem.Failure.Recorded = new(false)
	}
	if code == ErrRevisionMismatch.Code() {
		problem.SupportedRevision = Version
	}
	return problem, spec.Status
}

// Only a recorded refusal settles the original command. Pre-dispatch errors
// apply to this delivery and cannot resolve an earlier lost acknowledgement.
func (p HTTPProblem) Cause() error {
	kind := httpFailures[p.Failure.Code].sentinel
	if p.Failure.Recorded != nil && *p.Failure.Recorded {
		return &operationFailure{cause: kind, data: *p.Failure.Clone()}
	}
	return kind
}

func (p HTTPProblem) Matches(status int, requestID string) bool {
	spec, ok := httpFailures[p.Failure.Code]
	return ok && p.RequestID != "" && p.RequestID == requestID && spec.Status == status && spec.Recovery == p.Failure.Recovery &&
		(status < 500 || p.Failure.Recorded == nil) &&
		(p.SupportedRevision != "") == (p.Failure.Code == ErrRevisionMismatch.Code()) &&
		(p.Failure.RequestID == "" || p.Failure.RequestID == requestID) && p.Failure.Plugin == nil
}
