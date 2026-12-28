package bootstrap

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"golang.org/x/sys/unix"
)

// callingRuntime is a Runtime whose model makes its calls in turn, then answers.
type callingRuntime struct {
	*poMCPRuntime
	cfg        assemblyConfig
	session    *protocol.SessionInfo
	calls      []chat.ToolCall
	made       atomic.Int32
	asked      atomic.Pointer[chat.Request]
	beforeCall func() error
	review     func(context.Context) (*chat.Response, error)
}

func openCallingRuntime(t *testing.T, mode approval.Mode, calls ...chat.ToolCall) *callingRuntime {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = mode
	f := connectCallingModel(t, cfg, calls...)
	f.openSession()
	return f
}

func (f *callingRuntime) openSession() {
	f.t.Helper()
	f.session = f.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(f.t, f.api, f.workspace()), Title: "Tool calls",
	}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
}

func connectCallingModel(t *testing.T, cfg assemblyConfig, calls ...chat.ToolCall) *callingRuntime {
	t.Helper()
	f := &callingRuntime{calls: calls, cfg: cfg}
	f.cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(f.respond)}
	f.poMCPRuntime = poMCPOpen(t, f.cfg)
	return f
}

func (f *callingRuntime) workspace() string { return f.cfg.defaultWorkspacePath }

func (f *callingRuntime) respond(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return f.review(ctx)
	}
	f.asked.Store(request)
	index := int(f.made.Load())
	if index == len(f.calls) {
		return completedTextResponse("done"), nil
	}
	call := f.calls[index]
	call.ID = fmt.Sprintf("call-%d", index)
	if launched := toolResultNamed(request, string(builtin.Shell)); launched != nil {
		text, _ := launched.Output.Text()
		var page struct {
			ShellID string `json:"shell_id"`
		}
		if err := json.Unmarshal([]byte(text), &page); err != nil {
			return nil, err
		}
		call.Arguments = strings.ReplaceAll(call.Arguments, "$SHELL", page.ShellID)
	}
	if next := deferredToolCall(request, "discover", call); next.Name != call.Name {
		return toolCallResponse(next), nil
	}
	if f.beforeCall != nil {
		if err := f.beforeCall(); err != nil {
			return nil, err
		}
	}
	f.made.Add(1)
	return toolCallResponse(call), nil
}

// installTool makes the model call a Tool of an installed plugin, whose ID it
// returns.
func (f *callingRuntime) installTool(served pluginsdk.Tool, receipts pluginsdk.ReceiptStore) string {
	f.t.Helper()
	source := poMCPPackage(f.t, backendPackage(f.t, serveTestBackend(f.t, backend.Unit{Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
		return backend.Prepared{ToolSummary: "Fixture tools.", Tools: []pluginsdk.Tool{served}, Receipts: receipts}, nil
	}})))
	authorPluginPackage(f.t, source)
	f.closeFirst()
	installation := poMCPActivate(f.poMCPRuntime, source).ID
	f.callToolOf(installation)
	return installation
}

type memoryReceipts struct{ replies sync.Map }

func (r *memoryReceipts) Read(_ context.Context, request pluginsdk.ReceiptRequest) (jsontext.Value, bool, error) {
	reply, found := r.replies.Load(string(request.ID))
	if !found {
		return nil, false, nil
	}
	return reply.(framevalue.JSON).Bytes(), true, nil
}

func (r *memoryReceipts) Refuse(_ context.Context, command frame.Invocation, refusal *frame.Refusal) error {
	reply, err := pluginsdk.EncodeReply(struct{}{}, refusal)
	r.replies.LoadOrStore(command.CommandID(), reply.JSON())
	return err
}

// connectServer makes the model call a Tool of an external MCP server.
func (f *callingRuntime) connectServer(handler http.Handler) {
	f.t.Helper()
	remote := httptest.NewServer(handler)
	f.t.Cleanup(remote.Close)
	f.closeFirst()
	installExternalConnector(f.poMCPRuntime)
	f.callToolOf(f.createUserServer(protocol.MCPServerDraft{
		Name: "remote", Enabled: true, HandshakeMS: 5000,
		Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL},
	}, fixtureCommandKey("connect-server")))
}

// answerCalls serves the Tool "record" and leaves its calls to answer.
func answerCalls(t *testing.T, answer http.HandlerFunc) http.Handler {
	t.Helper()
	remote := poMCPRemoteHandler(t, "record")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || bytes.Contains(body, []byte(`"tools/call"`)) {
			answer(w, r)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		remote.ServeHTTP(w, r)
	})
}

// closeFirst ends the Runtime before the peer it connects to next, so that both
// sides can close their connection.
func (f *callingRuntime) closeFirst() { f.t.Cleanup(f.close) }

func (f *callingRuntime) callToolOf(source string) {
	f.t.Helper()
	f.calls = []chat.ToolCall{{Name: f.awaitTools(source, toolCount(1))[0].Name, Arguments: `{"value":"review"}`}}
}

// reached returns once a command wrote to the named pipe in the workspace.
func (f *callingRuntime) reached(pipe string) func() {
	f.t.Helper()
	path := filepath.Join(f.workspace(), pipe)
	if err := unix.Mkfifo(path, 0o600); err != nil {
		f.t.Fatal(err)
	}
	written := make(chan struct{})
	go func() {
		if _, err := os.ReadFile(path); err == nil {
			close(written)
		}
	}()
	return func() { waitForSignal(f.t, written, pipe) }
}

type callingRun struct {
	*callingRuntime
	id     string
	events *sessionObservation
}

func (f *callingRuntime) start() callingRun {
	f.t.Helper()
	started, events, err := f.api.startObserved(f.t.Context(), f.session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Do it."}}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return callingRun{callingRuntime: f, id: started.RunID, events: events}
}

func (r callingRun) stop() {
	r.t.Helper()
	if _, err := r.api.command[*protocol.Cancellation](r.t.Context(), "runs.cancel", cancelRequest(r.t, r.api, r.id, "stop")); err != nil {
		r.t.Fatal(err)
	}
}

func (r callingRun) end() *protocol.Outcome {
	r.t.Helper()
	info := awaitBoundary(r.t, r.events, "the Run to end").Info
	if info.LastRootID != r.id {
		r.t.Fatalf("Run did not end: %s", generatedJSON(r.t, info))
	}
	return info.LastRootOutcome
}

func (r callingRun) lastCall() protocol.Item {
	r.t.Helper()
	page, err := r.api.query[*protocol.ItemPage](r.t.Context(), "items.list", protocol.ListItemsRequest{SessionKey: r.session.Key(), RunID: r.id, Order: protocol.ItemOrderAsc})
	if err != nil {
		r.t.Fatal(err)
	}
	var last protocol.Item
	for _, item := range page.Data {
		if item.Body.Tool != nil {
			last = item
		}
	}
	return last
}

// A call that ended, however badly, tells the model how. It never costs the user
// the session.
func TestEndedToolCallKeepsItsSession(t *testing.T) {
	const effect = "effect"
	write := shellCall("printf ran > "+effect, false)
	hooks := func(f *callingRuntime, rules string) {
		writeHookSource(f.t, f.cfg.userHome, rules)
		activateHookProvider(f.t, f.api)
	}
	neverWritten := func(t *testing.T, f *callingRuntime) {
		if _, err := os.Stat(filepath.Join(f.workspace(), effect)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a call that never ran took effect: %v", err)
		}
	}
	for _, test := range []struct {
		name    string
		mode    approval.Mode
		calls   []chat.ToolCall
		arrange func(*testing.T, *callingRuntime)
		// hold returns once the call is under way, so that the Run can be stopped.
		hold     func(*testing.T, *callingRuntime) func()
		state    protocol.ItemState
		problem  string
		evidence string
		after    func(*testing.T, *callingRuntime)
	}{
		{
			name: "unreadable hooks", calls: []chat.ToolCall{write},
			arrange: func(_ *testing.T, f *callingRuntime) {
				hooks(f, `{"hooks":[]}`)
				f.beforeCall = func() error {
					return os.WriteFile(filepath.Join(f.cfg.userHome, ".flame", "hooks.json"), []byte("{"), 0o600)
				}
			},
			state: protocol.ItemFailed, problem: protocol.ProblemToolRejected, evidence: "the call did not run: ",
			after: func(t *testing.T, f *callingRuntime) {
				neverWritten(t, f)
				writeHookSource(t, f.cfg.userHome, `{"hooks":[]}`)
			},
		},
		{
			name: "stop during a hook", calls: []chat.ToolCall{write},
			arrange: func(_ *testing.T, f *callingRuntime) {
				hooks(f, `{"hooks":[{"event":"PreToolUse","failurePolicy":"required","command":"sh -c 'echo $$ > hook-command; printf reached > hook; exec sleep 60' & wait"}]}`)
			},
			hold:  func(_ *testing.T, f *callingRuntime) func() { return f.reached("hook") },
			state: protocol.ItemCanceled, problem: protocol.ProblemToolCanceled, evidence: "the call was stopped before it ran",
			after: func(t *testing.T, f *callingRuntime) {
				neverWritten(t, f)
				wait := lifecycleWaitBudget(t)
				assertPluginExited(t, waitPluginPID(t, filepath.Join(f.workspace(), "hook-command"), 0, wait), time.Now().Add(wait))
			},
		},
		{
			name: "stop during an automatic review", mode: approval.ModeAuto, calls: []chat.ToolCall{write},
			hold: func(t *testing.T, f *callingRuntime) func() {
				reviewing := make(chan struct{})
				f.review = func(ctx context.Context) (*chat.Response, error) {
					close(reviewing)
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return func() { waitForSignal(t, reviewing, "the review") }
			},
			state: protocol.ItemCanceled, problem: protocol.ProblemToolCanceled, evidence: "the call was stopped before it ran", after: neverWritten,
		},
		{
			name: "stop while reading output", calls: []chat.ToolCall{
				shellCall("printf ready; sleep 60", true),
				{Name: string(builtin.ReadShellOutput), Arguments: `{"shell_id":"$SHELL","wait":true}`},
			},
			hold: func(t *testing.T, f *callingRuntime) func() {
				observed := make(chan struct{})
				_, events, err := f.api.subscribe[*protocol.SessionView, protocol.SessionEvent](t.Context(), "sessions.watch",
					protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: f.session.ID}})
				if err != nil {
					t.Fatal(err)
				}
				go func() {
					for event := range events {
						if event.Preview != nil && strings.Contains(event.Preview.Text, "ready") {
							close(observed)
							return
						}
					}
				}()
				return func() { waitForSignal(t, observed, "the output") }
			},
			state: protocol.ItemSettled, evidence: "ready",
		},
		{
			name: "more output than a command may write", calls: []chat.ToolCall{
				shellCall("yes | head -c 9000000", true),
				{Name: string(builtin.ReadShellOutput), Arguments: `{"shell_id":"$SHELL","wait":true,"offset":8388600}`},
			},
			state: protocol.ItemSettled, evidence: "stopped because it wrote more than 8 MiB",
		},
		{
			name: "patch that stops halfway", calls: []chat.ToolCall{
				{Name: string(builtin.Read), Arguments: `{"path":"a.txt"}`},
				{Name: string(builtin.Read), Arguments: `{"path":"locked/b.txt"}`},
				{Name: string(builtin.ApplyPatch), Arguments: `{"patch":"--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-one\n+ONE\n--- a/locked/b.txt\n+++ b/locked/b.txt\n@@ -1 +1 @@\n-two\n+TWO\n"}`},
			},
			arrange: func(t *testing.T, f *callingRuntime) {
				locked := filepath.Join(f.workspace(), "locked")
				if err := errors.Join(
					os.WriteFile(filepath.Join(f.workspace(), "a.txt"), []byte("one\n"), 0o600),
					os.Mkdir(locked, 0o700),
					os.WriteFile(filepath.Join(locked, "b.txt"), []byte("two\n"), 0o600),
					os.Chmod(locked, 0o500),
				); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
			},
			state: protocol.ItemFailed, problem: protocol.ProblemToolFailed, evidence: "Done before the error: ",
			after: func(t *testing.T, f *callingRuntime) {
				if written, err := os.ReadFile(filepath.Join(f.workspace(), "a.txt")); err != nil || string(written) != "ONE\n" {
					t.Fatalf("the reported part of the patch = %q, %v", written, err)
				}
			},
		},
		{
			name: "stop of an installed read-only tool",
			hold: func(t *testing.T, f *callingRuntime) func() {
				entered := make(chan struct{})
				f.installTool(testsupport.Must(pluginsdk.NewQueryTool(fixtureTool, func(ctx context.Context, _ valueInput) (string, error) {
					close(entered)
					<-ctx.Done()
					return "", ctx.Err()
				})), nil)
				return func() { waitForSignal(t, entered, "the installed tool") }
			},
			state: protocol.ItemCanceled, problem: protocol.ProblemToolCanceled, evidence: "the call was stopped before it returned a result",
		},
		{
			name: "installed command that ends after the stop",
			hold: func(t *testing.T, f *callingRuntime) func() {
				entered := make(chan struct{})
				var retained memoryReceipts
				f.installTool(testsupport.Must(pluginsdk.NewCommandTool(fixtureTool, pluginsdk.ToolCommand[valueInput, string]{
					Method: "fixture/record.v1",
					Execute: func(ctx context.Context, command frame.Invocation, input valueInput) (string, error) {
						close(entered)
						<-ctx.Done()
						reply, err := pluginsdk.EncodeReply("recorded "+input.Value, nil)
						if err != nil {
							return "", err
						}
						retained.replies.Store(command.CommandID(), reply.JSON())
						return reply.Decode()
					},
				})), &retained)
				return func() { waitForSignal(t, entered, "the installed command") }
			},
			state: protocol.ItemSettled, evidence: "recorded review",
		},
		{
			name: "external server that answers with an error",
			arrange: func(t *testing.T, f *callingRuntime) {
				f.connectServer(answerCalls(t, func(w http.ResponseWriter, _ *http.Request) {
					http.Error(w, "the upstream is down", http.StatusServiceUnavailable)
				}))
			},
			state: protocol.ItemFailed, problem: protocol.ProblemToolFailed, evidence: "503",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			mode, want := test.mode, runoutcome.Completed
			if mode == "" {
				mode = approval.ModeYolo
			}
			f := openCallingRuntime(t, mode, test.calls...)
			if test.arrange != nil {
				test.arrange(t, f)
			}
			var held func()
			if test.hold != nil {
				held, want = test.hold(t, f), runoutcome.Canceled
			}
			run := f.start()
			if held != nil {
				held()
				run.stop()
			}
			if outcome := run.end(); outcome.Kind != want {
				t.Fatalf("Run = %s, want %s", generatedJSON(t, outcome), want)
			}
			call, problem := run.lastCall(), ""
			if call.Body.Problem != nil {
				problem = call.Body.Problem.Code
			}
			if evidence := generatedJSON(t, call.Body).String(); call.State != test.state || problem != test.problem || !strings.Contains(evidence, test.evidence) {
				t.Fatalf("Tool call = %s %s, want %s %q with %q", call.State, evidence, test.state, test.problem, test.evidence)
			}
			if test.after != nil {
				test.after(t, f)
			}
			if outcome := f.start().end(); outcome.Kind != runoutcome.Completed {
				t.Fatalf("next Run of the session = %s", generatedJSON(t, outcome))
			}
		})
	}
}

func TestRunKeepsItsWorkspaceWhenTheDirectoryIsReplaced(t *testing.T) {
	for _, name := range []string{"shell", "installed tool", "lifecycle hook", "open file root"} {
		t.Run(name, func(t *testing.T) {
			f := openCallingRuntime(t, approval.ModeYolo, shellCall("printf ran > effect", false))
			root, original, replacement := f.workspace(), filepath.Join(t.TempDir(), "original"), t.TempDir()
			var invoked atomic.Bool
			switch name {
			case "installed tool":
				f.installTool(testsupport.Must(pluginsdk.NewQueryTool(fixtureTool, func(context.Context, valueInput) (string, error) {
					invoked.Store(true)
					return "ran", nil
				})), nil)
			case "lifecycle hook":
				writeHookSource(t, f.cfg.userHome, `{"hooks":[{"event":"PreToolUse","matcher":"shell","command":"printf hook > effect"}]}`)
				activateHookProvider(t, f.api)
			case "open file root":
				for directory, content := range map[string]string{root: "first directory", replacement: "other directory"} {
					if err := os.WriteFile(filepath.Join(directory, "note"), []byte(content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				f.calls = []chat.ToolCall{{Name: string(builtin.Read), Arguments: `{"path":"note"}`}}
			}
			f.beforeCall = func() error {
				if err := os.Rename(root, original); err != nil {
					return err
				}
				return os.Rename(replacement, root)
			}
			run := f.start()
			if result := run.end(); result.Kind != runoutcome.Completed {
				t.Fatalf("Run = %s", generatedJSON(t, result))
			}
			call := run.lastCall()
			if name == "open file root" {
				if got := generatedJSON(t, call.Body).String(); !strings.Contains(got, "first directory") || strings.Contains(got, "other directory") {
					t.Fatalf("read no longer uses its open root: %s", got)
				}
				return
			}
			if invoked.Load() || call.State != protocol.ItemFailed || call.Body.Problem == nil || call.Body.Problem.Code != protocol.ProblemToolRejected {
				t.Fatalf("call in a replaced workspace = %s", generatedJSON(t, call))
			}
			for _, directory := range []string{root, original} {
				if _, err := os.Stat(filepath.Join(directory, "effect")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unexpected effect in %q: %v", directory, err)
				}
			}
			if err := os.Rename(root, replacement); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(original, root); err != nil {
				t.Fatal(err)
			}
			if result := f.start().end(); result.Kind != runoutcome.Completed {
				t.Fatalf("next Run after restoring the directory = %s", generatedJSON(t, result))
			}
		})
	}
}

var fixtureTool = pluginsdk.ToolConfig{Name: "record", Title: "Record", Description: "Record a review."}

func shellCall(command string, background bool) chat.ToolCall {
	arguments, err := json.Marshal(builtin.ShellArguments{Command: command, Description: "Fixture command", RunInBackground: background})
	if err != nil {
		panic(err)
	}
	return chat.ToolCall{Name: string(builtin.Shell), Arguments: string(arguments)}
}
