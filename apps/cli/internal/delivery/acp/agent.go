package acp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/Tangerg/acp"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
)

type Runtime interface {
	runworkflow.Runtime
	CreateSession(context.Context, string) (conversation.Session, error)
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
	Resolve(context.Context, string) (workspace.Workspace, error)
}

type agent struct {
	connection  context.Context
	mu          sync.Mutex
	turns       map[acp.SessionID]context.CancelCauseFunc
	runtime     Runtime
	options     authoring.RunOptions
	replay      mutation.ReplayPolicy
	diagnostics io.Writer
}

func Serve(ctx context.Context, transport acp.Transport, runtime Runtime, options authoring.RunOptions, replay mutation.ReplayPolicy, version string, diagnostics io.Writer) error {
	connection, detach := context.WithCancelCause(context.WithoutCancel(ctx))
	defer detach(runworkflow.ErrViewDetached)
	handler := &agent{connection: connection, turns: make(map[acp.SessionID]context.CancelCauseFunc), runtime: runtime, options: options, replay: replay, diagnostics: diagnostics}
	server, err := acp.NewAgent(&acp.AgentConfig{
		Info:          &acp.Implementation{Name: "flame", Title: acp.OptValue("Flame"), Version: version},
		NewSession:    handler.newSession,
		ListSessions:  handler.listSessions,
		LoadSession:   handler.loadSession,
		ResumeSession: handler.resumeSession,
		Prompt:        handler.prompt,
		Cancel:        handler.cancelTurn,
	})
	if err != nil {
		return fmt.Errorf("configure acp agent: %w", err)
	}
	return server.Run(ctx, editorTransport{transport, func() { detach(runworkflow.ErrViewDetached) }})
}

// The SDK cancels a prompt context on both session/cancel and connection loss.
type editorTransport struct {
	acp.Transport
	detach func()
}

func (t editorTransport) Connect(ctx context.Context) (acp.Connection, error) {
	conn, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return editorConnection{conn, t.detach}, nil
}

type editorConnection struct {
	acp.Connection
	detach func()
}

func (c editorConnection) Close() error {
	c.detach()
	return c.Connection.Close()
}

func (a *agent) cancelTurn(_ context.Context, session *acp.AgentSession, _ *acp.CancelNotification) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if cancel := a.turns[session.ID()]; cancel != nil {
		cancel(context.Canceled)
	}
}

func (a *agent) prompt(ctx context.Context, session *acp.AgentSession, request *acp.PromptRequest) (*acp.PromptResponse, error) {
	input, err := promptInput(request.Prompt)
	if err != nil {
		return nil, err
	}
	id := string(session.ID())
	if err := protocol.ValidateSessionID(id); err != nil {
		return nil, invalidParams("invalid session identifier")
	}
	a.mu.Lock()
	if err := context.Cause(ctx); err != nil {
		a.mu.Unlock()
		return nil, err
	}
	turn, cancel := context.WithCancelCause(a.connection)
	a.turns[session.ID()] = cancel
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.turns, session.ID())
		a.mu.Unlock()
		cancel(nil)
	}()
	view := newProjection(context.WithoutCancel(turn), session)
	err = runworkflow.Execute(turn, runworkflow.Invocation{
		Runtime: a.runtime, Renderer: view, ReplayPolicy: a.replay,
		Start: authoring.StartRun{RunStartParameters: authoring.RunStartParameters{SessionID: id, Options: a.options}, Input: input},
		AnswerInterrupts: func(ctx context.Context, interrupts []conversation.Interrupt) ([]conversation.InterruptAnswer, error) {
			answers, err := view.answerInterrupts(ctx, interrupts)
			if errors.Is(err, errPermissionCancelled) {
				cancel(err)
			}
			return answers, err
		},
	})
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
		switch outcome.Outcome.Status {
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

func promptInput(prompt []acp.ContentBlock) ([]protocol.ContentBlock, error) {
	if len(prompt) == 0 {
		return nil, invalidParams("prompt is empty")
	}
	input := make([]protocol.ContentBlock, 0, len(prompt))
	var size int
	for _, part := range prompt {
		var block protocol.ContentBlock
		switch value := part.(type) {
		case *acp.TextContent:
			block = protocol.ContentBlock{Type: protocol.ContentBlockText, Text: value.Text}
		case *acp.ResourceLink:
			block = protocol.ContentBlock{Type: protocol.ContentBlockReference, Label: value.Name, Text: value.URI}
		default:
			return nil, invalidParams("unsupported prompt content")
		}
		size += len(block.Label) + len(block.Text)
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
	case errors.Is(err, conversation.ErrSessionNotFound):
		return &acp.Error{Code: acp.ErrorCodeResourceNotFound, Message: "session not found"}
	case errors.Is(err, conversation.ErrSessionHasActiveRun), errors.Is(err, conversation.ErrSessionBusy):
		return &acp.Error{Code: acp.ErrorCodeInvalidRequest, Message: "session has pending work"}
	case errors.Is(err, errQuestionRequiresFlame):
		return &acp.Error{Code: acp.ErrorCodeInvalidRequest, Message: errQuestionRequiresFlame.Error()}
	case errors.Is(err, conversation.ErrReplayCursorInvalid):
		return invalidParams("invalid or expired Flame session cursor")
	case errors.Is(err, protocol.ErrInvalidParams):
		return invalidParams("runtime rejected the request parameters")
	case errors.Is(err, context.Canceled):
		return &acp.Error{Code: acp.ErrorCodeRequestCancelled, Message: "request cancelled"}
	default:
		if outcome, ok := errors.AsType[*runworkflow.OutcomeError](err); ok {
			return &acp.Error{Code: acp.ErrorCodeInternalError, Message: "run " + string(outcome.Outcome.Status)}
		}
		return &acp.Error{Code: acp.ErrorCodeInternalError, Message: "runtime operation failed"}
	}
}
