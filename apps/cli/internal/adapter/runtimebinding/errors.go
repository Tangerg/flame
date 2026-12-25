package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
)

type projectedError struct {
	kind    error
	source  error
	problem *protocol.FailureData
}

func (p projectedError) Error() string {
	switch {
	case p.problem != nil:
		return failure.Explain(p.problem)
	case errors.Is(p.kind, conversation.ErrDisconnected):
		// The request and the socket are named once, when the CLI connects.
		return conversation.ErrDisconnected.Error()
	default:
		return p.source.Error()
	}
}

func (p projectedError) Unwrap() []error {
	if p.kind == nil {
		return []error{p.source}
	}
	return []error{p.kind, p.source}
}

// startError tells the user what to do about a Runtime that cannot be used.
type startError struct {
	said  string
	cause error
}

func (e startError) Error() string { return e.said }
func (e startError) Unwrap() error { return e.cause }

func refusedStart(endpoint, tokenSource string, err error) error {
	const tokenFile = " the content of its token file (it prints the path when it starts)"
	refusal, answered := errors.AsType[*runtimeclient.TransportError](err)
	switch {
	case errors.Is(err, conversation.ErrDisconnected):
		return startError{fmt.Sprintf("%v at %s (%v), start it or name another one with --runtime-url",
			conversation.ErrDisconnected, endpoint, unreachable(err)), err}
	case errors.Is(err, runtimeclient.ErrInsecureEndpoint):
		return startError{"the token in " + tokenSource + " is only sent over HTTPS or to this machine, not to " + endpoint, err}
	case errors.Is(err, protocol.ErrUnauthenticated) && tokenSource == "":
		return startError{"the Runtime at " + endpoint + " needs a token, set " + TokenVariable + " to" + tokenFile, err}
	case errors.Is(err, protocol.ErrUnauthenticated):
		next := ", use"
		if tokenSource != TokenVariable {
			next = ", set " + TokenVariable + " to"
		}
		return startError{"the Runtime at " + endpoint + " did not accept the token in " + tokenSource + next + tokenFile, err}
	case answered && refusal.Problem == nil, errors.Is(err, protocol.ErrInvalidResponse):
		return startError{endpoint + " does not answer like a Flame Runtime, check --runtime-url", err}
	}
	return err
}

func unreachable(err error) string {
	if refused, ok := errors.AsType[syscall.Errno](err); ok {
		return refused.Error()
	}
	if lookup, ok := errors.AsType[*net.DNSError](err); ok {
		return lookup.Err
	}
	if request, ok := errors.AsType[*url.Error](err); ok {
		return request.Err.Error()
	}
	return err.Error()
}

func runtimeContractViolation(format string, arguments ...any) error {
	causes := []error{conversation.ErrIncompatibleRuntime}
	for _, argument := range arguments {
		if cause, ok := argument.(error); ok {
			causes = append(causes, cause)
		}
	}
	return &contractViolationError{
		detail: fmt.Sprintf(format, arguments...),
		causes: causes,
	}
}

type contractViolationError struct {
	detail string
	causes []error
}

func (e *contractViolationError) Error() string {
	return conversation.ErrIncompatibleRuntime.Error() + ": " + e.detail
}

func (e *contractViolationError) Unwrap() []error {
	return append([]error(nil), e.causes...)
}

func classifyError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[projectedError](err); ok {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var kind error
	for _, mapping := range []struct {
		source error
		target error
	}{
		{protocol.ErrNotFound, conversation.ErrNotFound},
		{protocol.ErrRequestClosed, conversation.ErrRequestClosed},
		{protocol.ErrRunWaiting, conversation.ErrRunWaiting},
		{protocol.ErrSessionBusy, conversation.ErrSessionBusy},
		{protocol.ErrSourceChanged, conversation.ErrPluginChanged},
		{protocol.ErrVersionConflict, conversation.ErrRevisionConflict},
		{protocol.ErrCommandProcessing, conversation.ErrCommandInProgress},
		{protocol.ErrDispatchUnconfirmed, authoring.ErrCommandOutcomeUnknown},
		{protocol.ErrKeyConflict, conversation.ErrCommandConflict},
		{protocol.ErrScopeMismatch, conversation.ErrCommandStoreMismatch},
		{protocol.ErrCapabilityUnavailable, conversation.ErrIncompatibleRuntime},
		{protocol.ErrRevisionMismatch, conversation.ErrIncompatibleRuntime},
		{protocol.ErrVcsUnavailable, workspace.ErrVersionControlUnavailable},
		{runtimeclient.ErrClosed, authoring.ErrCommandNotDispatched},
		{runtimeclient.ErrSessionGap, conversation.ErrSessionGap},
		{runtimeclient.ErrDisconnected, conversation.ErrDisconnected},
		{protocol.ErrInvalidResponse, conversation.ErrIncompatibleRuntime},
	} {
		if errors.Is(err, mapping.source) {
			kind = mapping.target
			break
		}
	}
	// HTTP admission describes this attempt, never the outcome retained under an
	// earlier command identity. Only an operation acknowledgement can settle it.
	_, transportFailure := errors.AsType[*runtimeclient.TransportError](err)
	if errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) || transportFailure {
		kind = errors.Join(kind, authoring.ErrCommandOutcomeUnknown)
	}
	problem := reportedProblem(err)
	if kind == nil && problem == nil {
		return err
	}
	return projectedError{kind: kind, source: err, problem: problem}
}

func reportedProblem(err error) *protocol.FailureData {
	if source, ok := errors.AsType[protocol.Failure](err); ok {
		problem := source.Problem()
		return &problem
	}
	if refusal, ok := errors.AsType[*runtimeclient.TransportError](err); ok && refusal.Problem != nil {
		return &refusal.Problem.Failure
	}
	if kind, ok := errors.AsType[protocol.ProblemKind](err); ok {
		return &protocol.FailureData{Code: kind.Code()}
	}
	return nil
}
