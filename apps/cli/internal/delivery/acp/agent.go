package acp

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/Tangerg/acp"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type Runtime interface {
	runworkflow.Runtime
	GetSession(context.Context, string) (conversation.View, error)
	ReadSessionTranscript(context.Context, string) (conversation.View, error)
	CreateSession(context.Context, string) (protocol.Session, error)
	AcknowledgeEffects(context.Context, conversation.Session) error
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	Resolve(context.Context, string) (workspace.Binding, error)
}

type agent struct {
	runtime     Runtime
	options     authoring.RunOptions
	diagnostics io.Writer
}

func Serve(ctx context.Context, transport acp.Transport, runtime Runtime, options authoring.RunOptions, version string, diagnostics io.Writer) error {
	handler := &agent{runtime: runtime, options: options, diagnostics: diagnostics}
	server, err := acp.NewAgent(&acp.AgentConfig{
		Info:          &acp.Implementation{Name: "flame", Title: acp.OptValue("Flame"), Version: version},
		NewSession:    handler.newSession,
		ListSessions:  handler.listSessions,
		LoadSession:   handler.loadSession,
		ResumeSession: handler.resumeSession,
		Prompt:        handler.prompt,
	})
	if err != nil {
		return fmt.Errorf("configure acp agent: %w", err)
	}
	return server.Run(ctx, transport)
}

// A lost editor detaches its view and leaves the Run to finish; any other end
// of the prompt cancels the Run.
func turnContext(prompt context.Context) (context.Context, context.CancelCauseFunc, func() bool) {
	turn, cancel := context.WithCancelCause(context.WithoutCancel(prompt))
	stop := context.AfterFunc(prompt, func() {
		if errors.Is(context.Cause(prompt), acp.ErrConnectionClosed) {
			cancel(runworkflow.ErrViewDetached)
			return
		}
		cancel(context.Canceled)
	})
	return turn, cancel, stop
}

func (a *agent) prompt(ctx context.Context, session *acp.AgentSession, request *acp.PromptRequest) (*acp.PromptResponse, error) {
	input, err := promptInput(request.Prompt)
	if err != nil {
		return nil, err
	}
	id := string(session.ID())
	if err := identity.ValidateSession(id); err != nil {
		return nil, invalidParams("invalid session identifier")
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	turn, cancel, stop := turnContext(ctx)
	defer func() {
		stop()
		cancel(nil)
	}()
	view := newProjection(context.WithoutCancel(turn), session)
	run := func() error {
		return runworkflow.Execute(turn, runworkflow.Invocation{
			Runtime: a.runtime, Renderer: view,
			Destination: authoring.Destination{SessionID: id}, Options: a.options, Input: input,
			AnswerInterrupts: func(ctx context.Context, interrupts []conversation.Interrupt) (conversation.InterruptDecisions, error) {
				answers, err := view.answerInterrupts(ctx, interrupts)
				if errors.Is(err, errPermissionCancelled) {
					cancel(err)
				}
				return answers, err
			},
		})
	}
	err = run()
	if errors.Is(err, conversation.ErrSessionHeld) {
		checked, checkErr := a.continueHeld(turn, view, id)
		switch {
		case errors.Is(checkErr, errPermissionCancelled):
			return &acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
		case checkErr != nil:
			return nil, runtimeError(checkErr)
		case !checked:
			return &acp.PromptResponse{StopReason: acp.StopReasonRefusal}, nil
		}
		err = run()
	}
	if err == nil {
		return &acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
	}
	if _, unconfirmed := errors.AsType[*runworkflow.CancellationError](err); unconfirmed {
		_, _ = fmt.Fprintln(a.diagnostics, "acp: runtime could not confirm cancellation for session", id)
		return nil, &acp.Error{Code: acp.ErrorCodeInternalError, Message: "runtime could not confirm cancellation"}
	}
	if errors.Is(context.Cause(turn), errPermissionCancelled) {
		return &acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	}
	if outcome, ok := errors.AsType[*runworkflow.OutcomeError](err); ok {
		switch outcome.Outcome.Kind {
		case runoutcome.Canceled:
			return &acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
		case runoutcome.Lost:
			if turn.Err() != nil {
				_, _ = fmt.Fprintln(a.diagnostics, "acp: run lost after cancelling session", id, "-", outcome.Outcome.Explanation())
			}
		}
	}
	return nil, runtimeError(err)
}

// continueHeld releases the Session once the user has checked the actions that
// hold it.
func (a *agent) continueHeld(ctx context.Context, view *projection, id string) (bool, error) {
	snapshot, err := a.runtime.GetSession(ctx, id)
	if err != nil {
		return false, err
	}
	held := snapshot.Session()
	checked, err := view.confirmChecked(ctx, held.Current.Unresolved)
	if err != nil || !checked {
		return false, err
	}
	err = a.runtime.AcknowledgeEffects(ctx, held)
	return err == nil, err
}

func promptInput(prompt []acp.ContentBlock) ([]protocol.InputBlock, error) {
	if len(prompt) == 0 {
		return nil, invalidParams("prompt is empty")
	}
	input := make([]protocol.InputBlock, 0, len(prompt))
	var size int
	for _, part := range prompt {
		var block protocol.InputBlock
		switch value := part.(type) {
		case *acp.TextContent:
			block = protocol.InputBlock{Kind: protocol.InputText, Text: value.Text}
		case *acp.ResourceLink:
			block = protocol.InputBlock{Kind: protocol.InputText, Text: "Reference: " + value.Name + "\n" + value.URI}
		default:
			return nil, invalidParams("unsupported prompt content")
		}
		size += len(block.Text)
		if size > authoring.MaxMessageTextBytes {
			return nil, invalidParams(fmt.Sprintf("prompt exceeds the %d-byte limit", authoring.MaxMessageTextBytes))
		}
		input = append(input, block)
	}
	if err := protocol.ValidateWireTree(input); err != nil {
		return nil, invalidParams(err.Error())
	}
	return input, nil
}

func invalidParams(message string) error {
	return &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: message}
}

func runtimeError(err error) error {
	switch {
	case errors.Is(err, conversation.ErrNotFound):
		return &acp.Error{Code: acp.ErrorCodeResourceNotFound, Message: "resource not found"}
	case errors.Is(err, protocol.ErrHistoryChanged):
		return &acp.Error{Code: acp.ErrorCodeInvalidRequest, Message: "the session history changed"}
	case errors.Is(err, conversation.ErrSessionBusy):
		return &acp.Error{Code: acp.ErrorCodeInvalidRequest, Message: "session has pending work"}
	case errors.Is(err, errQuestionRequiresFlame):
		return &acp.Error{Code: acp.ErrorCodeInvalidRequest, Message: errQuestionRequiresFlame.Error()}
	case errors.Is(err, protocol.ErrCursorInvalid), errors.Is(err, protocol.ErrCursorExpired):
		return invalidParams("invalid or expired Flame session cursor")
	case errors.Is(err, protocol.ErrInvalidParams):
		return invalidParams("runtime rejected the request parameters")
	case errors.Is(err, context.Canceled):
		return &acp.Error{Code: acp.ErrorCodeRequestCancelled, Message: "request cancelled"}
	default:
		if outcome, ok := errors.AsType[*runworkflow.OutcomeError](err); ok {
			return &acp.Error{Code: acp.ErrorCodeInternalError, Message: outcome.Error()}
		}
		return &acp.Error{Code: acp.ErrorCodeInternalError, Message: "runtime operation failed"}
	}
}
