package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	adapterhooks "github.com/Tangerg/flame/runtime/internal/adapter/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chatclient"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
)

func activateHookProvider(t *testing.T, api *protocolFixture) string {
	t.Helper()
	r := &poMCPRuntime{t: t, Instance: api.host, api: api}
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "hooks"), fixtureCommandKey("install-hooks"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-hooks"))
	r.must(delivery.BindingsChoose, r.choose("flame.hooks.v1", installed.ID, "hook-provider"), fixtureCommandKey("activate-hooks"))
	return installed.ID
}

func writeHookSource(t *testing.T, root string, rules string) {
	t.Helper()
	directory := filepath.Join(root, ".flame")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "hooks.json"), []byte(rules), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestInstalledHooksRetainRulesAndOriginalCommandReceipt(t *testing.T) {
	cfg := testRuntimeConfig(t)
	if err := os.Mkdir(filepath.Join(cfg.defaultWorkspacePath, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	command := `printf 'once\n' >> hook-effects; printf '%s' '{"decision":"ask","reason":"confirm original","injectContext":"captured","rewriteArguments":"{\"command\":\"echo policy\"}"}'`
	document, err := json.Marshal(map[string]any{"hooks": []any{map[string]string{"event": "PreToolUse", "matcher": "shell", "command": command}}})
	if err != nil {
		t.Fatal(err)
	}
	writeHookSource(t, cfg.userHome, string(document))
	r := poMCPOpen(t, cfg)
	id := activateHookProvider(t, r.api)
	source := r.application.delivery.PluginCalls.(adapterhooks.Source)
	resolver, err := newHookResolver(cfg.userHome, cfg.stores.Trust, source)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := resolver.For(t.Context(), cfg.defaultWorkspacePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bound.Close() })
	writeHookSource(t, cfg.userHome, `{"hooks":[{"event":"PreToolUse","matcher":"shell","inject":"replacement"}]}`)
	input := hook.Input{Event: hook.PreToolUse, SessionID: "session:hooks", CWD: cfg.defaultWorkspacePath, Tool: &hook.ToolInput{Name: "shell", Arguments: `{"command":"echo original"}`}}
	for range 2 {
		decision, err := bound.Run(t.Context(), input)
		if err != nil || decision.Verdict != hook.CommandAsk || decision.Reason != "confirm original" || decision.InjectContext != "captured" || decision.RewriteArguments != `{"command":"echo policy"}` {
			t.Fatalf("captured command changed its result: %+v, %v", decision, err)
		}
	}
	if content, err := os.ReadFile(filepath.Join(cfg.defaultWorkspacePath, "hook-effects")); err != nil || string(content) != "once\n" {
		t.Fatalf("original command was redispatched: %q %v", content, err)
	}
	blocked := r.Endpoint().Invoke(t.Context(), delivery.PluginsUninstall, r.uninstall(id), protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("remove-held-hooks")})
	if !errors.Is(blocked.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("captured source was not retained: %v", blocked.Failure)
	}
	if err := bound.Close(); err != nil {
		t.Fatal(err)
	}
	current, err := resolver.For(t.Context(), cfg.defaultWorkspacePath)
	if err != nil {
		t.Fatal(err)
	}
	if decision, err := current.Run(t.Context(), input); err != nil || decision.InjectContext != "replacement" {
		t.Fatalf("new discovery did not see the edited source: %+v, %v", decision, err)
	}
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(id, false), "disable-released-hooks")
	r.must(delivery.PluginsUninstall, r.retiredInstallation(id), fixtureCommandKey("remove-released-hooks"))
}

func TestInstalledHooksAbsenceTrustAndDisablementThroughRuntime(t *testing.T) {
	cfg := testRuntimeConfig(t)
	if err := os.Mkdir(filepath.Join(cfg.defaultWorkspacePath, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	const globalPolicy = `{"hooks":[{"event":"UserPromptSubmit","command":"printf x > global-hook-effect; printf '%s' '{\"decision\":\"deny\",\"reason\":\"global policy\"}'"}]}`
	writeHookSource(t, cfg.userHome, globalPolicy)
	writeHookSource(t, cfg.defaultWorkspacePath, "{")
	r := poMCPOpen(t, cfg)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "optional hook source"}}, fixtureCommandKey("hook-session")).(*protocol.SessionInfo)
	start := func(key string) protocol.OperationResult {
		t.Helper()
		watch := observeBefore(t, t.Context(), r.api, session.ID)
		result := r.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{Target: existingTarget(&watch.view.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "continue"}}}, protocol.CommandOptions{IdempotencyKey: key})
		if result.Failure == nil {
			watch.rootID = result.Value.(*protocol.Started).RunID
			awaitBoundary(t, watch, key)
		} else {
			watch.cancel()
		}
		return result
	}
	if result := start(fixtureCommandKey("without-hook-provider")); result.Failure != nil {
		t.Fatalf("absent optional hooks prevented execution: %v", result.Failure)
	}
	id := activateHookProvider(t, r.api)
	requireDisconnectedBackend(t, r, id)
	if result := start(fixtureCommandKey("global-policy")); result.Failure == nil {
		t.Fatal("installed global policy did not block the prompt")
	}
	waitCallContributorState(t, r, id, protocol.MCPServerReady)
	if content, err := os.ReadFile(filepath.Join(cfg.defaultWorkspacePath, "global-hook-effect")); err != nil || string(content) != "x" {
		t.Fatalf("untrusted malformed project prevented the global command: %q %v", content, err)
	}
	query := protocol.WorkspaceRequest{WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)}
	namesItsFile := func(failure error, reason string) bool {
		return errors.Is(failure, protocol.ErrHooksInvalid) && strings.Contains(failure.Error(), "/.flame/hooks.json: "+reason)
	}
	if _, err := r.api.query[*protocol.Hooks](t.Context(), "hooks.list", query); !namesItsFile(err, "line 1: unexpected EOF") {
		t.Fatalf("management inspection of a malformed project file: %v", err)
	}
	writeHookSource(t, cfg.userHome, `{"hooks":[{"event":"Stop","matcher":"shell","inject":"unreachable"}]}`)
	if result := start(fixtureCommandKey("broken-global-policy")); !namesItsFile(result.Failure, `at "/hooks/0": invalid hook: matcher`) {
		t.Fatalf("Run under a broken global file: %v", result.Failure)
	}
	writeHookSource(t, cfg.userHome, globalPolicy)
	writeHookSource(t, cfg.defaultWorkspacePath, `{"hooks":[{"event":"UserPromptSubmit","inject":"trusted project"}]}`)
	const trustMethod delivery.Name = "hooks.setTrust"
	const trustKey = "test-command-trust-hook-project"
	review, err := r.api.query[*protocol.Hooks](t.Context(), "hooks.list", query)
	if err != nil {
		t.Fatal(err)
	}
	trust := protocol.SetHookTrustRequest{WorkspaceID: query.WorkspaceID, Version: review.Version, Trusted: true}
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refused := r.Endpoint().Invoke(t.Context(), trustMethod, trust, protocol.CommandOptions{IdempotencyKey: trustKey})
	allowReceipt()
	if refused.Failure == nil {
		t.Fatal("trusted the repository despite a refused command receipt")
	}
	if view, err := r.api.query[*protocol.Hooks](t.Context(), "hooks.list", query); err != nil || view == nil || view.Trusted {
		t.Fatalf("repository trust after a refused receipt = %+v, %v, want untrusted", view, err)
	}
	r.must(trustMethod, trust, trustKey)
	view, err := r.api.query[*protocol.Hooks](t.Context(), "hooks.list", query)
	if err != nil || !view.Trusted || len(view.Items) != 2 {
		t.Fatalf("installed rules lost Runtime trust: %+v %v", view, err)
	}
	writeHookSource(t, cfg.defaultWorkspacePath, `{"hooks":[{"event":"UserPromptSubmit","inject":"updated project"}]}`)
	changed, err := r.api.query[*protocol.Hooks](t.Context(), "hooks.list", query)
	if err != nil || changed.Trusted || changed.Version == view.Version || changed.Items[1].Active {
		t.Fatalf("changed repository inherited trust: %+v, %v", changed, err)
	}
	stale := protocol.SetHookTrustRequest{WorkspaceID: query.WorkspaceID, Version: view.Version, Trusted: true}
	r.mustFail(trustMethod, stale, fixtureCommandKey("stale-trust"), protocol.ErrWorkspaceChanged)
	stale.Version = changed.Version
	r.must(trustMethod, stale, "trust-reviewed-replacement")
	r.must(delivery.PluginsSetEnablement, r.enablement(id, false), fixtureCommandKey("disable-hooks"))
	if result := start(fixtureCommandKey("without-enabled-hooks")); result.Failure != nil {
		t.Fatalf("disabled hooks still contributed rules: %v", result.Failure)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	view, err = r.api.query[*protocol.Hooks](context.Background(), "hooks.list", query)
	if err != nil || view.Trusted || len(view.Items) != 0 {
		t.Fatalf("disabled source retained effective trust across restart: %+v %v", view, err)
	}
	r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: session.ID}, "")
}

func TestInstalledWaitingHookSurvivesCancelingTheParkedRun(t *testing.T) {
	f := startRunWithHeldHook(t, hook.Notification)
	f.releaseModel()
	awaitBoundary(t, f.events, "the completed park")
	pending, err := f.runtime.api.query[*protocol.Page[protocol.Request]](f.ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: f.started.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("the notification has no committed interrupt: %+v, %v", pending, err)
	}
	f.waitForHookFile(t, f.hookStarted)
	canceled, err := f.runtime.api.command[*protocol.Cancellation](f.ctx, "runs.cancel", cancelRequest(t, f.runtime.api, f.started.RunID, "Cancel the parked Run during its notification"))
	if err != nil || canceled.Outcome == nil || canceled.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("the running notification blocked cancellation: %+v, %v", canceled, err)
	}
	f.releaseHook()
	f.waitForHookFile(t, f.hookFinished)
}

func TestInstalledStopHookDoesNotDelayCancellation(t *testing.T) {
	f := startRunWithHeldHook(t, hook.Stop)
	request := cancelRequest(t, f.runtime.api, f.started.RunID, "Cancel while the stop notification is held")
	key := protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("cancel-with-stop-hook")}
	replies := make(chan protocol.OperationResult, 1)
	go func() { replies <- f.runtime.Endpoint().Invoke(f.ctx, delivery.RunsCancel, request, key) }()
	f.waitForHookFile(t, f.hookStarted)
	stopped, err := f.runtime.api.query[*protocol.RunDetail](f.ctx, "runs.get", getRunRequest(t, f.runtime.api, f.started.RunID))
	if err != nil || stopped.Run.Outcome == nil || stopped.Run.Outcome.Kind != runoutcome.Canceled {
		t.Errorf("the stop hook has no committed cancellation: %+v, %v", stopped, err)
	}
	select {
	case reply := <-replies:
		response, ok := reply.Value.(*protocol.Cancellation)
		if reply.Failure != nil || !ok || response.Outcome == nil ||
			response.Outcome.Kind != runoutcome.Canceled || response.Outcome.Detail != request.Reason {
			t.Errorf("the public cancellation could not return while the stop hook was running: %+v", reply)
		}
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("the public cancellation did not return")
	}
	f.releaseHook()
	f.waitForHookFile(t, f.hookFinished)
	body, err := os.ReadFile(f.hookStarted)
	if err != nil {
		t.Fatal(err)
	}
	var input hook.Input
	if err := json.Unmarshal(body, &input); err != nil ||
		input.Event != hook.Stop || input.Reason != string(runoutcome.Canceled) {
		t.Fatalf("the installed stop hook did not receive the committed outcome: %+v, %v", input, err)
	}
}

type heldRunHook struct {
	runtime      *poMCPRuntime
	ctx          context.Context
	started      *protocol.Started
	events       *sessionObservation
	watcher      *fsnotify.Watcher
	hookStarted  string
	hookFinished string
	releaseHook  func()
	releaseModel func()
}

func startRunWithHeldHook(t *testing.T, event hook.Event) heldRunHook {
	t.Helper()
	cfg := testRuntimeConfig(t)
	model := newLifecycleModel()
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	const (
		startedMarker  = "hook-input.json"
		finishedMarker = "hook-finished"
		releasePipe    = "hook-release"
	)
	workspace := cfg.defaultWorkspacePath
	pipePath := filepath.Join(workspace, releasePipe)
	if err := unix.Mkfifo(pipePath, 0600); err != nil {
		t.Fatal(err)
	}
	pipe, err := os.OpenFile(pipePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pipe.Close() })
	command := `cat > ` + startedMarker +
		`; IFS= read -r release < ` + releasePipe +
		`; printf 'finished' > ` + finishedMarker + `; printf '%s' '{}'`
	type commandRule struct {
		Event   hook.Event `json:"event"`
		Command string     `json:"command"`
	}
	rules, err := json.Marshal(struct {
		Hooks []commandRule `json:"hooks"`
	}{Hooks: []commandRule{{Event: event, Command: command}}})
	if err != nil {
		t.Fatal(err)
	}
	writeHookSource(t, cfg.userHome, string(rules))
	runtime := poMCPOpen(t, cfg)
	releaseModel := sync.OnceFunc(func() { close(model.releaseFirstCall) })
	releaseHook := sync.OnceFunc(func() {
		if _, err := io.WriteString(pipe, "continue\n"); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(releaseModel)
	t.Cleanup(releaseHook)
	activateHookProvider(t, runtime.api)
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watcher.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := watcher.Add(workspace); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, runtime.api, workspace), Title: "observe Run lifecycle hook",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, stream, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Start the Run."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	events := stream
	waitForSignal(t, model.firstCallStarted, "the first model call")
	return heldRunHook{
		runtime: runtime, ctx: ctx, started: started, events: events, watcher: watcher,
		hookStarted: filepath.Join(workspace, startedMarker), hookFinished: filepath.Join(workspace, finishedMarker),
		releaseHook: releaseHook, releaseModel: releaseModel,
	}
}

func (f heldRunHook) waitForHookFile(t *testing.T, marker string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 5*time.Second)
	defer cancel()
	for {
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		select {
		case <-f.watcher.Events:
		case err := <-f.watcher.Errors:
			t.Fatalf("observe the installed hook: %v", err)
		case <-ctx.Done():
			t.Fatalf("the installed hook did not create %s", filepath.Base(marker))
		}
	}
}
