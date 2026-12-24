package main

import (
	"context"
	stdjson "encoding/json"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	rpc "github.com/Tangerg/flame/plugins/a2a/internal/contract"
	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/a2aproject/a2a-go/v2/a2a"
)

type remoteFixture struct {
	mu         sync.Mutex
	server     *httptest.Server
	advertised string
	cards      int
	calls      map[string]int
	lost       map[string]bool
	task       a2a.Task
	message    *a2a.Message
	discovery  *discoveryBarrier
}

type discoveryBarrier struct {
	started chan struct{}
	release chan struct{}
}

func newRemoteFixture(t *testing.T) *remoteFixture {
	t.Helper()
	f := &remoteFixture{calls: make(map[string]int), lost: make(map[string]bool), task: a2a.Task{ID: "remote-task", ContextID: "remote-context", Status: a2a.TaskStatus{State: a2a.TaskStateWorking}}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		if r.URL.Path == "/card" {
			f.cards++
			barrier := f.discovery
			f.discovery = nil
			card := a2a.AgentCard{Name: "remote", SupportedInterfaces: []*a2a.AgentInterface{{URL: f.advertised, ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: a2a.Version}}}
			f.mu.Unlock()
			if barrier != nil {
				close(barrier.started)
				select {
				case <-barrier.release:
				case <-r.Context().Done():
					return
				}
			}
			if err := json.MarshalWrite(w, card); err != nil {
				t.Error(err)
			}
			return
		}
		f.mu.Unlock()
		if r.URL.Path != "/rpc" {
			t.Errorf("request moved to %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var request struct {
			ID     stdjson.RawMessage `json:"id"`
			Method string             `json:"method"`
			Params stdjson.RawMessage `json:"params"`
		}
		if err := json.UnmarshalRead(r.Body, &request); err != nil {
			t.Error(err)
			return
		}
		f.mu.Lock()
		f.calls[request.Method]++
		lost, task, message := f.lost[request.Method], f.task, f.message
		f.mu.Unlock()
		if lost {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0"`))
			return
		}
		var result any = task
		switch request.Method {
		case "SendMessage":
			var input a2a.SendMessageRequest
			if err := json.Unmarshal(request.Params, &input); err != nil {
				t.Error(err)
				return
			}
			if input.Config == nil || !input.Config.ReturnImmediately || input.Message == nil || input.Message.ID == "" {
				t.Error("send must request immediate response and carry a message identity")
			}
			if message != nil {
				result = struct {
					Message *a2a.Message `json:"message"`
				}{message}
			} else {
				result = struct {
					Task a2a.Task `json:"task"`
				}{task}
			}
		case "GetTask", "CancelTask":
			var input struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(request.Params, &input); err != nil || input.ID != "remote-task" {
				t.Errorf("lost original task identity: %s %v", request.Params, err)
			}
		default:
			t.Errorf("unexpected RPC %s", request.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, struct {
			JSONRPC string             `json:"jsonrpc"`
			ID      stdjson.RawMessage `json:"id"`
			Result  any                `json:"result"`
		}{"2.0", request.ID, result}); err != nil {
			t.Error(err)
		}
	}))
	f.advertised = f.server.URL + "/rpc"
	t.Cleanup(f.server.Close)
	return f
}

func (f *remoteFixture) spec() agentSpec {
	return agentSpec{Name: "research", CardURL: f.server.URL + "/card"}
}

func (f *remoteFixture) pauseNextDiscovery() *discoveryBarrier {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discovery = &discoveryBarrier{started: make(chan struct{}), release: make(chan struct{})}
	return f.discovery
}

func newTestConnector(t *testing.T, path string, spec agentSpec) *connector {
	t.Helper()
	c, err := openConnector(t.Context(), path, []agentSpec{spec})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.db.Close() })
	return c
}

func inputValue(t *testing.T, value any) framevalue.JSON {
	t.Helper()
	encoded, err := framevalue.EncodeJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func testContracts(t *testing.T) rpc.Contracts {
	t.Helper()
	c, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTaskBindingSurvivesRestartAndCardReplacement(t *testing.T) {
	remote := newRemoteFixture(t)
	path := filepath.Join(t.TempDir(), "a2a.db")
	c := newTestConnector(t, path, remote.spec())
	contracts := testContracts(t)
	input := inputValue(t, wire.SendRequest{Agent: "research", Message: "inspect the project"})
	original, err := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "send-original", input))
	if err != nil || original.TaskID != "remote-task" || original.ContextID != "remote-context" || original.State != string(a2a.TaskStateWorking) {
		t.Fatalf("original send: %+v %v", original, err)
	}
	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.advertised = remote.server.URL + "/replacement"
	remote.task.Status.State = a2a.TaskStateCompleted
	remote.mu.Unlock()
	c = newTestConnector(t, path, remote.spec())
	status, err := c.status(t.Context(), wire.TaskRequest{RequestID: original.RequestID})
	if err != nil || status.State != string(a2a.TaskStateCompleted) {
		t.Fatalf("status: %+v %v", status, err)
	}
	replayed, err := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "send-original", input))
	if err != nil || replayed != original {
		t.Fatalf("original receipt changed: %+v %v", replayed, err)
	}
	receipt, err := pluginstorage.ReadReceipt(t.Context(), c.db, pluginsdk.ReceiptRequest{ID: "send-original", Method: contracts.Send.Method().Name(), InputDigest: input.Digest()})
	if err != nil || !receipt.HasReply() {
		t.Fatalf("durable receipt: %+v %v", receipt, err)
	}
	decoded, err := pluginsdk.DecodeReply[wire.Result](receipt.Reply)
	if err != nil || decoded != original {
		t.Fatalf("receipt: %+v %v", decoded, err)
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.cards != 1 || remote.calls["SendMessage"] != 1 || remote.calls["GetTask"] != 1 {
		t.Fatalf("unexpected network calls: cards=%d rpc=%v", remote.cards, remote.calls)
	}
}

func TestLostMutationRepliesNeverResend(t *testing.T) {
	for _, method := range []string{"SendMessage", "CancelTask"} {
		t.Run(method, func(t *testing.T) {
			remote := newRemoteFixture(t)
			path := filepath.Join(t.TempDir(), "a2a.db")
			c := newTestConnector(t, path, remote.spec())
			contracts := testContracts(t)
			input := inputValue(t, wire.SendRequest{Agent: "research", Message: "work"})
			if method == "CancelTask" {
				if _, err := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "original", input)); err != nil {
					t.Fatal(err)
				}
				input = inputValue(t, wire.TaskRequest{RequestID: "original"})
			}
			remote.mu.Lock()
			remote.lost[method] = true
			remote.mu.Unlock()
			invoke := func(c *connector) (wire.Result, error) {
				if method == "SendMessage" {
					return callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "lost", input))
				}
				return callAgentCommand(t.Context(), c.cancel, agentCommand(t, contracts.Cancel.Method().Name(), "lost", input))
			}
			if result, err := invoke(c); err == nil || result.State != "" {
				t.Fatalf("lost result claimed a state: %+v %v", result, err)
			}
			if err := c.db.Close(); err != nil {
				t.Fatal(err)
			}
			c = newTestConnector(t, path, remote.spec())
			if _, err := invoke(c); !errors.Is(err, pluginstorage.ErrCommandUnconfirmed) {
				t.Fatalf("pending retry: %v", err)
			}
			remote.mu.Lock()
			count := remote.calls[method]
			remote.mu.Unlock()
			if count != 1 {
				t.Fatalf("mutation was replayed %d times", count)
			}
		})
	}
}

func TestUnreachableAgentRefusesTheSend(t *testing.T) {
	remote := newRemoteFixture(t)
	closed := httptest.NewServer(http.NotFoundHandler())
	remote.advertised = closed.URL + "/rpc"
	closed.Close()
	spec := remote.spec()
	spec.AllowedRPCOrigins = []string{closed.URL}
	c := newTestConnector(t, filepath.Join(t.TempDir(), "a2a.db"), spec)
	command := agentCommand(t, testContracts(t).Send.Method().Name(), "unreachable", inputValue(t, wire.SendRequest{Agent: "research", Message: "work"}))
	for range 2 {
		_, err := callAgentCommand(t.Context(), c.send, command)
		if refusal, refused := frame.RefusalOf(err); !refused || refusal.Code != refusalAgentUnreachable {
			t.Fatalf("a send that found no connection stayed unconfirmed: %v", err)
		}
	}
}

func TestInterruptedDiscoveryLeavesNoRemoteSendToRecover(t *testing.T) {
	remote := newRemoteFixture(t)
	barrier := remote.pauseNextDiscovery()
	path := filepath.Join(t.TempDir(), "a2a.db")
	c := newTestConnector(t, path, remote.spec())
	method := testContracts(t).Send.Method().Name()
	const id = "interrupted-before-send"
	input := inputValue(t, wire.SendRequest{Agent: "research", Message: "work"})
	command := agentCommand(t, method, id, input)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	returned := make(chan error, 1)
	go func() {
		_, err := callAgentCommand(ctx, c.send, command)
		returned <- err
	}()
	select {
	case <-barrier.started:
	case <-time.After(5 * time.Second):
		t.Fatal("connector did not start discovery")
	}
	cancel()
	if err := <-returned; !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted discovery returned %v", err)
	}
	remote.mu.Lock()
	sends := remote.calls["SendMessage"]
	remote.mu.Unlock()
	if sends != 0 {
		t.Fatalf("interrupted discovery sent %d requests", sends)
	}
	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	c = newTestConnector(t, path, remote.spec())
	result, err := callAgentCommand(t.Context(), c.send, command)
	if err != nil || result.RequestID != id || result.TaskID != "remote-task" {
		t.Fatalf("request never dispatched before restart: %+v %v", result, err)
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.cards != 2 || remote.calls["SendMessage"] != 1 {
		t.Fatalf("unexpected calls: cards=%d send=%d", remote.cards, remote.calls["SendMessage"])
	}
}

func TestConcurrentDiscoverySharesOneSendReceipt(t *testing.T) {
	remote := newRemoteFixture(t)
	barrier := remote.pauseNextDiscovery()
	c := newTestConnector(t, filepath.Join(t.TempDir(), "a2a.db"), remote.spec())
	method := testContracts(t).Send.Method().Name()
	const id = "concurrent-send"
	input := inputValue(t, wire.SendRequest{Agent: "research", Message: "work"})
	command := agentCommand(t, method, id, input)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type sendResult struct {
		reply wire.Result
		err   error
	}
	first := make(chan sendResult, 1)
	go func() {
		reply, err := callAgentCommand(ctx, c.send, command)
		first <- sendResult{reply, err}
	}()
	select {
	case <-barrier.started:
	case <-time.After(5 * time.Second):
		t.Fatal("connector did not start discovery")
	}
	winner, err := callAgentCommand(ctx, c.send, command)
	if err != nil || winner.TaskID != "remote-task" {
		t.Fatalf("send during discovery: %+v %v", winner, err)
	}
	close(barrier.release)
	resolved := <-first
	if resolved.err != nil || resolved.reply != winner {
		t.Fatalf("concurrent replay: %+v %v", resolved.reply, resolved.err)
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.cards != 2 || remote.calls["SendMessage"] != 1 {
		t.Fatalf("unexpected calls: cards=%d send=%d", remote.cards, remote.calls["SendMessage"])
	}
}

func TestChangedAgentAndWrongRemoteIdentityAreRefused(t *testing.T) {
	remote := newRemoteFixture(t)
	path := filepath.Join(t.TempDir(), "a2a.db")
	c := newTestConnector(t, path, remote.spec())
	contracts := testContracts(t)
	if _, err := callAgentCommand(t.Context(), c.send, agentCommand(t, contracts.Send.Method().Name(), "original", inputValue(t, wire.SendRequest{Agent: "research", Message: "work"}))); err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.task.ContextID = "different-context"
	remote.mu.Unlock()
	if _, err := c.status(t.Context(), wire.TaskRequest{RequestID: "original"}); err == nil {
		t.Fatal("accepted another task context")
	}
	if _, err := callAgentCommand(t.Context(), c.cancel, agentCommand(t, contracts.Cancel.Method().Name(), "wrong-task", inputValue(t, wire.TaskRequest{RequestID: "original"}))); err == nil {
		t.Fatal("accepted cancellation of another task context")
	}
	if err := c.db.Close(); err != nil {
		t.Fatal(err)
	}
	spec := remote.spec()
	spec.CardURL += "?replacement=true"
	c = newTestConnector(t, path, spec)
	_, err := c.status(t.Context(), wire.TaskRequest{RequestID: "original"})
	refusal, known := frame.RefusalOf(err)
	if !known || refusal.Code != "agent_changed" {
		t.Fatalf("changed source: %v", err)
	}
}

func callAgentCommand[P any](ctx context.Context, execute func(context.Context, frame.Invocation, P) (wire.Result, error), invocation frame.Invocation) (wire.Result, error) {
	var input P
	if err := invocation.Input().Decode(&input); err != nil {
		return wire.Result{}, err
	}
	return execute(ctx, invocation, input)
}

func agentCommand(t *testing.T, method, id string, input framevalue.JSON) frame.Invocation {
	t.Helper()
	command, err := frame.NewCommandInvocation(id, method, input)
	if err != nil {
		t.Fatal(err)
	}
	return command
}
