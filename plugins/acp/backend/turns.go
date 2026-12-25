package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"
)

const maximumPromptBytes = 64 << 10

type turnHandle struct {
	id   string
	sent chan *acp.PromptTurn
}

func (t *turnHandle) cancel(ctx context.Context) {
	sent := <-t.sent
	if sent == nil {
		return
	}
	if err := sent.Cancel(ctx, nil); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "ACP cancellation failed", "error", err)
	}
}

// question is a permission that the agent waits for. Closing decided withdraws
// it.
type question struct {
	wire.PermissionRequest
	decided chan acp.RequestPermissionOutcome
}

func (s *attachedSession) withdrawQuestions() {
	for _, asked := range s.questions {
		close(asked.decided)
	}
	s.questions = nil
}

// decision is what an accepted command changes. Its effect follows once the
// change is stored, before anybody can read the session.
type decision struct {
	session  nativeSession
	observed []entry
	effect   func()
}

type sessionAction[P any] func(context.Context, P, string) (decision, error)

func localCommand[P any](c *connector, ctx context.Context, invocation frame.Invocation, decide sessionAction[P]) (wire.SessionReceipt, error) {
	id := invocation.CommandID()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveReports(ctx)
	var effect func()
	receipt, err := pluginstorage.Command(ctx, c.db, invocation.Member(), id, invocation.Input(), nil, func(tx context.Context, input P) (pluginstorage.CommandPlan[wire.SessionReceipt], error) {
		decided, err := decide(tx, input, id)
		if err != nil {
			return pluginstorage.CommandPlan[wire.SessionReceipt]{}, err
		}
		effect = decided.effect
		return pluginstorage.NewCommandPlan(decided.session.receipt(), func(tx context.Context) error {
			if err := c.saveState(tx, decided.session); err != nil {
				return err
			}
			return c.record(tx, decided.session.ID, decided.observed...)
		})
	})
	if err == nil && effect != nil {
		effect()
	}
	return receipt, err
}

func checkPrompt(text string) error {
	if strings.TrimSpace(text) == "" || len(text) > maximumPromptBytes {
		return refuse(invalidPrompt, "enter a prompt up to 64 KiB")
	}
	return nil
}

func (c *connector) prompt(ctx context.Context, in wire.PromptRequest, command string) (decision, error) {
	value, bound, err := c.current(ctx, in.ID)
	if err != nil {
		return decision{}, err
	}
	if err := checkPrompt(in.Text); err != nil {
		return decision{}, err
	}
	prior := ""
	if value.Turn != nil {
		prior = value.Turn.ID
		if value.Turn.Status == wire.TurnRunning {
			return decision{}, refuse(turnConflict, "the original prompt is still running")
		}
		if value.Turn.Status == wire.TurnUnconfirmed && !in.Continue {
			return decision{}, refuse(turnConflict, "acknowledge the unsettled turn before starting a new one")
		}
	}
	if in.PreviousTurn != prior {
		return decision{}, refuse(turnConflict, "the native turn changed after it was read")
	}
	if bound == nil {
		return decision{}, refuse(sessionDisconnected, "reopen the original native session before prompting")
	}
	return c.begin(value, bound, command, in.Text), nil
}

// begin decides on the turn that a prompt starts.
func (c *connector) begin(value nativeSession, bound *attachedSession, id, text string) decision {
	value.Title = cmp.Or(value.Title, titleFrom(text))
	value.UpdatedAt = time.Now()
	value.Turn = &wire.Turn{ID: id, Status: wire.TurnRunning}
	return decision{
		session:  value,
		observed: []entry{{Entry: wire.Entry{Kind: wire.UserMessage, Text: text}}},
		effect: func() {
			turn := &turnHandle{id: id, sent: make(chan *acp.PromptTurn, 1)}
			bound.turn = turn
			c.goLive(func() {
				var response *acp.PromptResponse
				sent, err := bound.handle.Prompt(c.ctx, &acp.PromptParams{Prompt: []acp.ContentBlock{&acp.TextContent{Text: text}}})
				if err != nil {
					close(turn.sent)
				} else {
					turn.sent <- sent
					response, err = sent.Wait(c.ctx)
				}
				c.settleTurn(bound, response, err)
			})
		},
	}
}

func (c *connector) settleTurn(bound *attachedSession, response *acp.PromptResponse, cause error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.ctx), 5*time.Second)
	defer cancel()
	c.mu.Lock()
	defer c.mu.Unlock()
	turn := bound.turn.id
	bound.turn = nil
	bound.withdrawQuestions()
	c.saveReports(ctx)
	c.warn(ctx, c.change(ctx, bound.id, func(value *nativeSession) []entry {
		if value.Turn == nil || value.Turn.ID != turn {
			return nil
		}
		value.UpdatedAt = time.Now()
		if response != nil {
			value.Turn.Status, value.Turn.StopReason = wire.TurnFinished, string(response.StopReason)
			return nil
		}
		if answer, failed := errors.AsType[*acp.Error](cause); failed {
			value.Turn.Status = wire.TurnFailed
			return []entry{{Entry: wire.Entry{Kind: wire.Failure, Text: agentWords(answer)}}}
		}
		value.Turn.Status = wire.TurnUnconfirmed
		lost := wire.Entry{Kind: wire.Disconnected}
		if c.ctx.Err() == nil {
			lost.Text = bounded(cause.Error(), maximumTitleBytes)
		}
		return []entry{{Entry: lost}}
	}))
	c.announce()
}

func (c *connector) cancel(ctx context.Context, in wire.TurnRequest, _ string) (decision, error) {
	value, bound, err := c.current(ctx, in.ID)
	if err != nil {
		return decision{}, err
	}
	if value.Turn == nil || value.Turn.ID != in.TurnID {
		return decision{}, refuse(turnConflict, "the native turn changed after it was read")
	}
	if value.Turn.CancelRequested || value.Turn.Status == wire.TurnFinished || value.Turn.Status == wire.TurnFailed {
		return decision{session: value}, nil
	}
	value.Turn.CancelRequested = true
	accepted := decision{session: value}
	if value.Turn.Status == wire.TurnRunning {
		// The durable request may precede the prompt write. Only this turn
		// can consume it, even if the session advances before delivery.
		original := bound.turn
		accepted.effect = func() {
			bound.withdrawQuestions()
			c.goLive(func() { original.cancel(c.ctx) })
		}
	}
	return accepted, nil
}

func (c *connector) answer(ctx context.Context, in wire.AnswerRequest, _ string) (decision, error) {
	value, bound, err := c.current(ctx, in.ID)
	if err != nil {
		return decision{}, err
	}
	index := -1
	if bound != nil {
		index = slices.IndexFunc(bound.questions, func(asked *question) bool { return asked.ID == in.PermissionID })
	}
	if index < 0 {
		return decision{}, refuse(permissionClosed, "the original permission is no longer answerable")
	}
	asked := bound.questions[index]
	choice := slices.IndexFunc(asked.Options, func(option wire.Option) bool { return option.ID == in.OptionID })
	if choice < 0 {
		return decision{}, refuse(permissionClosed, "choose an option offered by the agent")
	}
	answered := &wire.Tool{ID: asked.ToolID, Answer: asked.Options[choice].Kind}
	return decision{
		session:  value,
		observed: []entry{{Entry: wire.Entry{Kind: wire.ToolCall, Tool: answered}}},
		effect: func() {
			bound.questions = slices.Delete(bound.questions, index, index+1)
			asked.decided <- &acp.SelectedPermissionOutcome{OptionID: acp.PermissionOptionID(in.OptionID)}
		},
	}, nil
}

func (c *connector) onPermission(ctx context.Context, connection *acp.ClientConn, request *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	asked := &question{
		PermissionRequest: wire.PermissionRequest{ID: uuid.NewString(), ToolID: string(request.ToolCall.ToolCallID), Options: []wire.Option{}},
		decided:           make(chan acp.RequestPermissionOutcome, 1),
	}
	asked.Input, asked.Changes, asked.Truncated = proposal(request.ToolCall)
	for _, option := range request.Options {
		asked.Options = append(asked.Options, wire.Option{ID: string(option.OptionID), Name: option.Name, Kind: string(option.Kind)})
	}
	bound, err := c.ask(ctx, connection, request, asked)
	if err != nil {
		return nil, err
	}
	select {
	case outcome, answered := <-asked.decided:
		if !answered {
			outcome = &acp.RequestPermissionOutcomeCancelled{}
		}
		return &acp.RequestPermissionResponse{Outcome: outcome}, nil
	case <-ctx.Done():
		c.mu.Lock()
		bound.questions = slices.DeleteFunc(bound.questions, func(open *question) bool { return open == asked })
		c.mu.Unlock()
		c.announce()
		return &acp.RequestPermissionResponse{Outcome: &acp.RequestPermissionOutcomeCancelled{}}, nil
	}
}

func (c *connector) ask(ctx context.Context, connection *acp.ClientConn, request *acp.RequestPermissionRequest, asked *question) (*attachedSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	bound := c.nativeBinding(connection, request.SessionID)
	if bound == nil || bound.turn == nil {
		return nil, errors.New("acp: permission arrived outside the attached prompt")
	}
	// The call that asks may not have been reported yet.
	bound.observe(toolEntry(request.ToolCall))
	bound.questions = append(bound.questions, asked)
	c.saveReports(ctx)
	c.announce()
	return bound, nil
}

const (
	maximumInputBytes   = 16 << 10
	maximumChangedBytes = 512 << 10
)

// proposal is what a call wants to do. It says when a part was too large to
// show, because somebody decides on the strength of it.
func proposal(call acp.ToolCallUpdate) (input string, changes []wire.FileChange, truncated bool) {
	raw, _ := call.RawInput.Get()
	input = bounded(string(raw), maximumInputBytes)
	truncated = len(input) < len(raw)
	contents, _ := call.Content.Get()
	room := maximumChangedBytes
	for _, content := range contents {
		change, isChange := content.(*acp.Diff)
		if !isChange {
			continue
		}
		before, existed := change.OldText.Get()
		size := len(before) + len(change.NewText)
		if size > room {
			truncated = true
			continue
		}
		room -= size
		proposed := wire.FileChange{Path: change.Path, After: change.NewText}
		if existed {
			proposed.Before = &before
		}
		changes = append(changes, proposed)
	}
	return input, changes, truncated
}

func (c *connector) onUpdate(_ context.Context, connection *acp.ClientConn, notification *acp.SessionNotification) {
	observed, seen := observation(notification.Update)
	title := ""
	if info, isInfo := notification.Update.(*acp.SessionInfoUpdate); isInfo {
		title, _ = info.Title.Get()
	}
	if !seen && title == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	bound := c.nativeBinding(connection, notification.SessionID)
	if bound == nil {
		return
	}
	bound.title = cmp.Or(bounded(title, maximumTitleBytes), bound.title)
	// A prompt is recorded when it is accepted, and the agent may echo it.
	if seen && !(observed.Kind == wire.UserMessage && bound.turn != nil) {
		bound.observe(observed)
	}
	c.announce()
}

func (s *attachedSession) observe(next entry) {
	if last := len(s.unsaved) - 1; last >= 0 && next.continues(s.unsaved[last]) {
		s.unsaved[last].extend(next)
		return
	}
	s.unsaved = append(s.unsaved, next)
}

// saveReports stores what the agents reported. The caller holds mu.
func (c *connector) saveReports(ctx context.Context) {
	for _, link := range c.links {
		for _, bound := range link.bound {
			if bound.handle == nil || bound.unsaved == nil && bound.title == "" {
				continue
			}
			err := c.change(ctx, bound.id, func(value *nativeSession) []entry {
				value.Title = cmp.Or(bound.title, value.Title)
				return bound.unsaved
			})
			if err == nil {
				bound.unsaved, bound.title = nil, ""
			}
			c.warn(ctx, err)
		}
	}
}

func (c *connector) warn(ctx context.Context, err error) {
	if err != nil {
		slog.WarnContext(ctx, "ACP session could not be saved", "error", err)
	}
}
