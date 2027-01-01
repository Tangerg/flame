package mcp

import (
	"context"
	jsonv1 "encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"
	sdk "github.com/Tangerg/go-sdk/mcp"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// openCall is a Tool call from its dispatch until its server answers. A server
// can ask the user first. The Run then waits without a step of its own, and the
// call stays open.
type openCall struct {
	owner      *connections
	tool       listedTool
	invocation toolcontract.Invocation
	calling    context.Context
	cancel     context.CancelFunc
	questions  chan *openQuestion
	// The mutex of the owner guards asking, the number of questions without an
	// answer, and asked, the one that the user sees.
	asking int
	asked  *openQuestion
	// done closes once result and err are set.
	done   chan struct{}
	result toolcontract.Result
	err    error
	// retire forgets the call.
	retire func()
	// notified closes once the server was told that the call is cancelled, or
	// could not be told.
	notified chan struct{}
	notify   func()
}

type openCallKey struct{}

const cancelNoticeTimeout = 2 * time.Second

type openQuestion struct {
	form    *form
	request *toolcontract.InputRequest
	answer  chan run.QuestionAnswer
	// closed tells that the server no longer waits for the answer.
	closed chan struct{}
}

func (c *connections) open(ctx context.Context, t listedTool, invocation toolcontract.Invocation) *openCall {
	call := &openCall{
		owner: c, tool: t, invocation: invocation,
		questions: make(chan *openQuestion), done: make(chan struct{}), notified: make(chan struct{}),
	}
	call.notify = sync.OnceFunc(func() { close(call.notified) })
	call.calling, call.cancel = context.WithCancel(context.WithValue(context.WithoutCancel(ctx), openCallKey{}, call))
	c.mu.Lock()
	c.calls[call] = struct{}{}
	c.mu.Unlock()
	forget := func() {
		call.cancel()
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.calls, call)
	}
	ended := context.AfterFunc(executionctx.CallLifetime(ctx), forget)
	call.retire = func() {
		ended()
		forget()
	}
	go func() {
		defer close(call.done)
		call.result, call.err = call.exchange()
	}()
	return call
}

// exchange calls the Tool until its server returns a result. Since 2026-07-28 a
// server returns what it asks and gets the answer with the next call.
func (o *openCall) exchange() (toolcontract.Result, error) {
	invocation := o.invocation
	for {
		result, err := o.tool.Tool.Call(o.calling, invocation)
		if err != nil || result.InputRequest == nil {
			return result, err
		}
		requested, err := continuedForm(o.tool.server.Name, *result.InputRequest)
		if err != nil {
			return toolcontract.Result{}, err
		}
		reply, err := o.ask(o.calling, requested)
		if err != nil {
			return toolcontract.Result{}, err
		}
		invocation, err = o.continued(*result.InputRequest, reply)
		if err != nil {
			return toolcontract.Result{}, err
		}
	}
}

func (o *openCall) continued(request toolcontract.InputRequest, reply *sdk.ElicitResult) (toolcontract.Invocation, error) {
	response, err := jsonv1.Marshal(reply)
	if err != nil {
		return toolcontract.Invocation{}, err
	}
	continuation, err := request.Continuation(response)
	if err != nil {
		return toolcontract.Invocation{}, err
	}
	bound, err := toolcontract.Bind(o.tool.Tool)
	if err != nil {
		return toolcontract.Invocation{}, err
	}
	return bound.Contract().Prepare(
		toolcontract.Request{Name: bound.Contract().Name(), Arguments: o.invocation.Arguments()},
		toolcontract.Admission{IdempotencyKey: o.invocation.IdempotencyKey(), Continuation: &continuation},
	)
}

// next returns what the Run gets from the call: a question or the result.
func (o *openCall) next(ctx context.Context) (toolcontract.Result, error) {
	stop := context.AfterFunc(ctx, o.cancel)
	defer stop()
	select {
	case asked := <-o.questions:
		o.owner.mu.Lock()
		defer o.owner.mu.Unlock()
		o.asked = asked
		return toolcontract.Result{InputRequest: asked.request}, nil
	case <-o.done:
		o.retire()
		return o.result, o.err
	}
}

// resume gives the server the answer of the user and waits for what it does.
func (o *openCall) resume(ctx context.Context, asked *openQuestion, answer run.QuestionAnswer) (toolcontract.Result, error) {
	select {
	case asked.answer <- answer:
		return o.next(ctx)
	case <-asked.closed:
	}
	result, err := o.next(ctx)
	if errors.Is(err, frame.ErrOutcomeUnknown) {
		return toolcontract.Result{}, unfinishedCall(o.tool.server.Name)
	}
	return result, err
}

// unfinishedCall ends a call whose server was waiting for an answer when its
// connection ended, so the rest of the call cannot have run.
func unfinishedCall(server mcpserver.Name) error {
	return &pluginsdk.Unconfirmed{Message: fmt.Sprintf(
		"The connection to the MCP server %s ended while it waited for the user's answer. The call did not finish, but it may have taken effect in part.", server)}
}

// ask puts a form before the user and waits for the answer.
func (o *openCall) ask(ctx context.Context, asked *form) (*sdk.ElicitResult, error) {
	arguments, err := tool.ParseArguments(o.invocation.Arguments())
	if err != nil {
		return nil, err
	}
	request, err := runinput.Request(o.calling, runs.QuestionPrompt{
		ToolName: o.invocation.Definition().Name, Arguments: arguments, Asker: asked.asker, Fields: asked.fields,
	})
	if err != nil {
		return nil, err
	}
	if err := o.beginAsking(); err != nil {
		return nil, err
	}
	defer o.endAsking()
	question := &openQuestion{form: asked, request: request, answer: make(chan run.QuestionAnswer), closed: make(chan struct{})}
	defer close(question.closed)
	select {
	case o.questions <- question:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-o.calling.Done():
		return nil, o.calling.Err()
	}
	select {
	case answer := <-question.answer:
		return asked.reply(answer), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-o.calling.Done():
		return nil, o.calling.Err()
	}
}

func (o *openCall) beginAsking() error {
	o.owner.mu.Lock()
	defer o.owner.mu.Unlock()
	if owned := o.owner.sessions[o.tool.session]; owned == nil || owned.close != nil {
		return errSessionEnded
	}
	o.asking++
	return nil
}

func (o *openCall) endAsking() {
	o.owner.mu.Lock()
	defer o.owner.mu.Unlock()
	o.asking--
}

// elicit answers a request that a server of an earlier protocol sends while it
// works on a call.
func (c *connections) elicit(ctx context.Context, request *sdk.ElicitRequest) (*sdk.ElicitResult, error) {
	call, err := c.askingCall(request.Session)
	if err != nil {
		return nil, err
	}
	asked, err := elicitedForm(call.tool.server.Name, request.Params)
	if err != nil {
		return nil, err
	}
	reply, err := call.ask(ctx, asked)
	if call.calling.Err() != nil {
		call.awaitCancelNotice(ctx)
	}
	return reply, err
}

// awaitCancelNotice keeps the question of a cancelled call open until its server
// hears of the cancellation. A closing session sends no reply, and it sends that
// notice only while a request is open. Without either the server would wait for
// its user and never let go of the session.
func (o *openCall) awaitCancelNotice(question context.Context) {
	patience := time.NewTimer(cancelNoticeTimeout)
	defer patience.Stop()
	select {
	case <-o.notified:
	case <-question.Done():
	case <-patience.C:
	}
}

// cancelledCall returns the open call that a request tells its server to cancel.
// The SDK sends this notice with the values of the call's context after that has
// ended.
func cancelledCall(request *http.Request) *openCall {
	if call, open := request.Context().Value(openCallKey{}).(*openCall); open && call.calling.Err() != nil {
		return call
	}
	return nil
}

// askingCall finds the call that a request belongs to. The request does not tell,
// and the question of one Session must never show up in another.
func (c *connections) askingCall(session *sdk.ClientSession) (*openCall, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var running, asking []*openCall
	for call := range c.calls {
		switch {
		case call.tool.session != session:
		case call.asking > 0:
			asking = append(asking, call)
		default:
			running = append(running, call)
		}
	}
	switch {
	case c.readings[session] > 0:
		return nil, errors.New("mcp: resources are being read, and the request does not say whether a call asks the user")
	case len(running) == 1:
		return running[0], nil
	case len(running) == 0 && len(asking) == 1:
		return asking[0], nil
	case len(running)+len(asking) == 0:
		return nil, errors.New("mcp: the server asks the user without a call in progress")
	default:
		return nil, errors.New("mcp: several calls are in progress, and the request does not say which one asks the user")
	}
}

// continueCall gives an open call the answer that its Run waited for.
func (t listedTool) continueCall(ctx context.Context, key toolcontract.IdempotencyKey, continued toolcontract.Continuation) (toolcontract.Result, error) {
	_, resolution, err := runinput.Resolve(continued)
	if err != nil {
		return toolcontract.Result{}, err
	}
	call, asked := t.owner.takeQuestion(key)
	if call == nil {
		return toolcontract.Result{}, unfinishedCall(t.server.Name)
	}
	return call.resume(ctx, asked, *resolution.Question())
}

func (c *connections) takeQuestion(key toolcontract.IdempotencyKey) (*openCall, *openQuestion) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for call := range c.calls {
		if asked := call.asked; asked != nil && call.invocation.IdempotencyKey() == key {
			call.asked = nil
			return call, asked
		}
	}
	return nil, nil
}

// endQuestionsLocked ends the calls that a closing session would otherwise wait
// for as long as the user takes to answer.
func (c *connections) endQuestionsLocked(session *sdk.ClientSession) {
	for call := range c.calls {
		if call.tool.session == session && call.asking > 0 {
			call.cancel()
		}
	}
}

// awaitCalls lets the calls of a session end before it closes. From then on the
// SDK sends no reply, and a server that asks would never hear that it cannot.
func (c *connections) awaitCalls(session *sdk.ClientSession) {
	c.mu.Lock()
	var running []<-chan struct{}
	for call := range c.calls {
		if call.tool.session == session {
			running = append(running, call.done)
		}
	}
	c.mu.Unlock()
	for _, done := range running {
		<-done
	}
}
