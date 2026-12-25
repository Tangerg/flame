//go:build darwin || linux

package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const piRegistryVersion = "0.0.35"

type nativePermission struct {
	ID, ToolID string
	Changes    []struct {
		Path, After string
		Before      *string
	}
	Options []struct{ ID, Kind string }
}

type nativeACPEvent struct {
	Kind, Text string
	Tool       *struct{ ID, Path, Status, Answer string }
}

type nativeACPSession struct {
	ID, NativeID, Agent, Machine, CWD, Title string
	Connected, Waiting                       bool
	Turn                                     *struct {
		ID, Status, StopReason string
		CancelRequested        bool
	}
	Permissions  []nativePermission
	AgentID      string
	Capabilities *struct{ List, Load, Resume bool }
	Events       []nativeACPEvent
}

type acpHost struct {
	*poMCPRuntime
	cfg            assemblyConfig
	installationID string
	request        func(string, any) protocol.CallPluginRequest
}

func installACP(t *testing.T, cwd, setting, value string) *acpHost {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = cwd
	r := poMCPOpen(t, cfg)
	installation := r.installAndInspect(filepath.Join(firstPartyPackages, "acp"), fixtureCommandKey("install-acp-registry"))
	if installation.Selected.Name != "flame.acp" {
		t.Fatalf("ACP package identity = %q", installation.Selected.Name)
	}
	r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: installation.ID, Release: installation.Selected.Digest}, Version: r.installation(installation.ID).Version,
		Inputs: map[string]protocol.SecretEdit{setting: {Op: protocol.SecretSet, Value: &value}},
	}, "configure-acp-registry")
	r.must(delivery.PluginsSetEnablement, r.enablement(installation.ID, true), fixtureCommandKey("enable-acp-registry"))
	waitCallContributorState(t, r, installation.ID, protocol.MCPServerReady)
	for _, contribution := range installation.Details.Contributions {
		if contribution.ID == "native-sessions" {
			request := installedCapabilityRequests(t, installation, contribution.ID)
			return &acpHost{r, cfg, installation.ID, request}
		}
	}
	t.Fatal("ACP has no native-sessions contribution")
	return nil
}

func (h *acpHost) restart() {
	h.t.Helper()
	h.poMCPRuntime = reopenPluginRuntime(h.t, h.poMCPRuntime, &h.cfg)
	waitCallContributorState(h.t, h.poMCPRuntime, h.installationID, protocol.MCPServerReady)
}

func (h *acpHost) invoke(method, key string, input any) *protocol.PluginOutput {
	h.t.Helper()
	request := h.request("flame.acp/"+method+".v1", input)
	return h.must(delivery.PluginsCall, request, key).(*protocol.PluginOutput)
}

func (h *acpHost) call(method, key string, input any) nativeACPSession {
	h.t.Helper()
	var out nativeACPSession
	decodeACP(h.t, h.invoke(method, key, input), &out)
	return out
}

func (h *acpHost) read(id string) nativeACPSession {
	h.t.Helper()
	return h.call("get", "", map[string]string{"id": id})
}

func TestACPCancellationSurvivesABlockedPromptWrite(t *testing.T) {
	cwd := t.TempDir()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(gate.Close)
	// Stop draining the OS pipe until the cancellation receipt is committed.
	// JSON escaping expands the prompt beyond the pipe's capacity.
	const peer = `import {createInterface} from "node:readline"
const lines = createInterface({input: process.stdin})[Symbol.asyncIterator]()
const read = async () => JSON.parse((await lines.next()).value)
const reply = ({id}, result) => console.log(JSON.stringify({jsonrpc:"2.0", id, result}))
reply(await read(), {protocolVersion:1, agentCapabilities:{}})
const create = await read()
process.stdin.pause()
reply(create, {sessionId:"original"})
await fetch(process.argv[2])
process.stdin.resume()
const first = await read()
if (first.method !== "session/prompt" || (await read()).method !== "session/cancel") process.exit(1)
reply(first, {stopReason:"cancelled"})
const next = await read()
if (next.method !== "session/prompt") process.exit(1)
reply(next, {stopReason:"end_turn"})`
	script := filepath.Join(cwd, "pipe.mjs")
	if err := os.WriteFile(script, []byte(peer), 0600); err != nil {
		t.Fatal(err)
	}
	profile := fmt.Sprintf(`[{"id":"pipe","executable":%q,"args":[%q,%q]}]`, node, script, gate.URL)
	r := installACP(t, cwd, "agents", profile)
	session := r.call("create", fixtureCommandKey("blocked"), map[string]string{"cwd": cwd, "agentId": "pipe", "text": strings.Repeat("\x01", 63*1024)})
	read := func() nativeACPSession { return r.read(session.ID) }
	request := r.call("cancel", fixtureCommandKey("cancel"), map[string]string{"id": session.ID, "turnId": session.Turn.ID})
	close(release)
	if !request.Turn.CancelRequested || request.Turn.StopReason != "" {
		t.Fatalf("premature cancellation outcome: %+v", request.Turn)
	}
	waitACP(t, read, "original cancellation", func(s nativeACPSession) bool {
		return s.Turn != nil && s.Turn.ID == session.Turn.ID && s.Turn.StopReason == "cancelled"
	})
	next := r.call("prompt", fixtureCommandKey("next"), map[string]string{"id": session.ID, "previousTurn": session.Turn.ID, "text": "next"})
	waitACP(t, read, "successor", func(s nativeACPSession) bool {
		return s.Turn != nil && s.Turn.ID == next.Turn.ID && s.Turn.StopReason == "end_turn"
	})
}

func TestACPSessionShowsWhatWasSaidAskedAndDecided(t *testing.T) {
	cwd := t.TempDir()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	starting, release := make(chan struct{}), make(chan struct{})
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(starting)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(gate.Close)
	const peer = `import {createInterface} from "node:readline"
if (process.argv[2]) {
  await fetch(process.argv[2])
  process.exit(1)
}
const lines = createInterface({input: process.stdin})[Symbol.asyncIterator]()
const read = async () => JSON.parse((await lines.next()).value)
const write = (message) => console.log(JSON.stringify({jsonrpc:"2.0", ...message}))
const update = (update) => write({method:"session/update", params:{sessionId:"original", update}})
const say = (sessionUpdate, messageId, text) => update({sessionUpdate, messageId, content:{type:"text", text}})
write({id:(await read()).id, result:{protocolVersion:1, agentCapabilities:{}}})
write({id:(await read()).id, result:{sessionId:"original"}})
const first = await read()
say("user_message_chunk", "question", first.params.prompt[0].text)
say("agent_thought_chunk", "thought", "The greeting ")
say("agent_thought_chunk", "thought", "is wrong.")
for (let word = 0; word < 5000; word++) say("agent_message_chunk", "plan", word + " ")
const path = "/work/greeting.txt"
update({sessionUpdate:"tool_call", toolCallId:"edit", title:"edit", kind:"edit", status:"pending"})
write({id:"ask", method:"session/request_permission", params:{sessionId:"original",
  toolCall:{toolCallId:"edit", locations:[{path}], content:[{type:"diff", path, oldText:"Helo", newText:"Hello"}]},
  options:[{optionId:"yes", name:"Allow once", kind:"allow_once"}, {optionId:"no", name:"Reject", kind:"reject_once"}]}})
if ((await read()).result.outcome.optionId !== "yes") process.exit(1)
update({sessionUpdate:"tool_call_update", toolCallId:"edit", status:"completed"})
update({sessionUpdate:"session_info_update", title:"Greeting corrected"})
say("agent_message_chunk", "result", "Done.")
write({id:first.id, result:{stopReason:"end_turn"}})
write({id:(await read()).id, error:{code:-32603, message:"the model is unavailable"}})
write({id:(await read()).id, result:{stopReason:"end_turn"}})
await read()`
	script := filepath.Join(cwd, "peer.mjs")
	if err := os.WriteFile(script, []byte(peer), 0600); err != nil {
		t.Fatal(err)
	}
	r := installACP(t, cwd, "agents", fmt.Sprintf(
		`[{"id":"peer","executable":%q,"args":[%q]},{"id":"slow","executable":%q,"args":[%q,%q]}]`,
		node, script, node, script, gate.URL,
	))
	session := r.call("create", fixtureCommandKey("create"), map[string]string{"cwd": cwd, "agentId": "peer", "text": "Correct the greeting."})
	read := func() nativeACPSession { return r.read(session.ID) }
	prompt := func(key, previous, text string) nativeACPSession {
		return r.call("prompt", fixtureCommandKey(key), map[string]string{"id": session.ID, "previousTurn": previous, "text": text})
	}
	settled := func(turn nativeACPSession) func(nativeACPSession) bool {
		return func(s nativeACPSession) bool { return s.Turn.ID == turn.Turn.ID && s.Turn.Status != "running" }
	}

	asked := waitACP(t, read, "permission", func(s nativeACPSession) bool { return s.Waiting }).Permissions[0]
	if len(asked.Changes) != 1 || asked.Changes[0].Before == nil || *asked.Changes[0].Before != "Helo" || asked.Changes[0].After != "Hello" {
		t.Fatalf("the permission does not show the change that it would allow: %+v", asked)
	}
	var registered struct{ Sessions []nativeACPSession }
	decodeACP(t, r.invoke("registered", "", struct{}{}), &registered)
	if len(registered.Sessions) != 1 || registered.Sessions[0].ID != session.ID || !registered.Sessions[0].Waiting {
		t.Fatalf("the waiting session is not among the registered ones: %+v", registered)
	}

	// An agent that is slow to start must not hold up the answer.
	slow := make(chan protocol.OperationResult, 1)
	request := r.request("flame.acp/create.v1", map[string]string{"cwd": cwd, "agentId": "slow", "text": "Start."})
	go func() {
		slow <- r.poMCPRuntime.invoke(delivery.PluginsCall, request, fixtureCommandKey("create-slow"))
	}()
	<-starting
	r.call("permission", fixtureCommandKey("allow"), map[string]string{"id": session.ID, "permissionId": asked.ID, "optionId": "yes"})
	done := waitACP(t, read, "first turn", settled(session))
	select {
	case <-slow:
		t.Fatal("the answer waited for the agent that is slow to start")
	default:
	}
	close(release)
	if result := <-slow; !errors.Is(result.Failure, protocol.ErrPluginRefused) || result.Failure.Problem().Plugin.Code != "agent_unavailable" {
		t.Fatalf("an agent that did not start was not reported: %+v", result)
	}

	var reply strings.Builder
	for word := range 5000 {
		fmt.Fprint(&reply, word, " ")
	}
	want := []nativeACPEvent{
		{Kind: "user", Text: "Correct the greeting."},
		{Kind: "thought", Text: "The greeting is wrong."},
		{Kind: "agent", Text: reply.String()},
		{Kind: "tool"},
		{Kind: "agent", Text: "Done."},
	}
	same := func(a, b nativeACPEvent) bool { return a.Kind == b.Kind && a.Text == b.Text }
	if done.Title != "Greeting corrected" || len(done.Permissions) != 0 || !slices.EqualFunc(done.Events, want, same) {
		t.Fatalf("the session does not read as it went: %+v", done)
	}
	if tool := done.Events[3].Tool; tool == nil || tool.ID != asked.ToolID || tool.Path != "/work/greeting.txt" || tool.Status != "completed" || tool.Answer != "allow_once" {
		t.Fatalf("the tool call lost what happened to it: %+v", tool)
	}

	second := prompt("second", session.Turn.ID, "Go on.")
	failed := waitACP(t, read, "second turn", settled(second))
	if last := failed.Events[len(failed.Events)-1]; failed.Turn.Status != "failed" || !strings.Contains(last.Text, "the model is unavailable") {
		t.Fatalf("the agent's own failure is not shown: %+v", failed)
	}
	third := prompt("third", second.Turn.ID, "Try again.")
	if next := waitACP(t, read, "third turn", settled(third)); next.Turn.StopReason != "end_turn" {
		t.Fatalf("the session did not go on after the failure: %+v", next.Turn)
	}
}

func TestACPRegistryPiChecksOriginalSessionPermissionAndCancellation(t *testing.T) {
	adapter, pi := os.Getenv("FLAME_PI_ACP_NATIVE_EXECUTABLE"), os.Getenv("FLAME_PI_NATIVE_EXECUTABLE")
	if adapter == "" || pi == "" {
		t.Skip("set the Pi ACP Registry executable and Pi binary to run their installed lifecycle")
	}
	cwd, launcher, pendingModel := preparePiRegistryFixture(t, adapter, pi)
	profiles := fmt.Sprintf(`[{"id":"pi","name":"Pi","executable":%q,"nativeName":"pi-acp","registry":"pi-acp","version":%q}]`, launcher, piRegistryVersion)
	r := installACP(t, cwd, "agents", profiles)
	call, invoke := r.call, r.invoke
	var catalog struct {
		Agents         []struct{ ID, Version string }
		DefaultAgentID string
	}
	decodeACP(t, invoke("agents", "", struct{}{}), &catalog)
	if catalog.DefaultAgentID != "opencode" || len(catalog.Agents) != 2 || catalog.Agents[0].ID != "opencode" || catalog.Agents[1].ID != "pi" || catalog.Agents[1].Version != piRegistryVersion {
		t.Fatalf("native ACP agent catalogue omitted a configured profile: %+v", catalog)
	}
	start := map[string]string{"cwd": cwd, "agentId": "pi", "text": "Read the fixture after permission."}
	begin := call("create", fixtureCommandKey("create-pi"), start)
	created := r.read(begin.ID)
	if created.ID == "" || created.NativeID == "" || !created.Connected || created.AgentID != "pi" ||
		created.Capabilities == nil || !created.Capabilities.List || !created.Capabilities.Load ||
		created.Capabilities.Resume {
		t.Fatalf("Pi receipt does not retain native identity and advertised capabilities: %+v", created)
	}
	if replay := call("create", fixtureCommandKey("create-pi"), start); replay.ID != created.ID {
		t.Fatalf("native creation replay allocated another session: %+v", replay)
	}
	ref := map[string]string{"id": created.ID}

	read := func() nativeACPSession { return r.read(created.ID) }
	waiting := waitACP(t, read, "Pi native permission", func(value nativeACPSession) bool { return value.Waiting })
	permission := waiting.Permissions[0]
	choice := slices.IndexFunc(permission.Options, func(option struct{ ID, Kind string }) bool { return option.Kind == "allow_once" })
	if choice < 0 {
		t.Fatalf("Pi did not return an original permission choice: %+v", permission)
	}
	call("permission", fixtureCommandKey("approve-pi-read"), map[string]string{"id": created.ID, "permissionId": permission.ID, "optionId": permission.Options[choice].ID})
	finished := waitACP(t, read, "authorized Pi prompt", func(value nativeACPSession) bool {
		return value.Turn != nil && value.Turn.ID == begin.Turn.ID && value.Turn.StopReason == "end_turn"
	})
	if len(finished.Permissions) != 0 || !slices.ContainsFunc(finished.Events, func(event nativeACPEvent) bool {
		return event.Tool != nil && event.Tool.ID == permission.ToolID && event.Tool.Answer == "allow_once"
	}) {
		t.Fatalf("the original permission failed to settle with its turn: %+v", finished)
	}
	var listed struct{ Rows []struct{ ID string } }
	decodeACP(t, invoke("list", "", map[string]string{"cwd": cwd, "agentId": "pi"}), &listed)
	if len(listed.Rows) != 1 || listed.Rows[0].ID != created.NativeID {
		t.Fatalf("the Pi process did not retain exactly the native session: %+v", listed)
	}

	cancelling := call("prompt", fixtureCommandKey("pi-prompt-to-cancel"), map[string]string{"id": created.ID, "previousTurn": finished.Turn.ID, "text": "Wait for the original cancellation."})
	select {
	case <-pendingModel:
	case <-time.After(15 * time.Second):
		t.Fatal("Pi's native provider never received the original prompt")
	}
	request := call("cancel", fixtureCommandKey("cancel-original-pi"), map[string]string{"id": created.ID, "turnId": cancelling.Turn.ID})
	if !request.Turn.CancelRequested || request.Turn.StopReason != "" {
		t.Fatalf("delivery was confused with the original cancellation result: %+v", request)
	}
	waitACP(t, read, "Pi native terminal cancellation", func(value nativeACPSession) bool {
		return value.Turn != nil && value.Turn.ID == cancelling.Turn.ID && value.Turn.StopReason == "cancelled"
	})
	r.restart()
	call("open", "reopen-pi-by-original-id", map[string]string{"id": created.ID, "mode": "load"})
	rebound := read()
	if rebound.ID != created.ID || rebound.NativeID != created.NativeID || rebound.CWD != cwd ||
		!rebound.Connected || rebound.Turn == nil || rebound.Turn.ID != cancelling.Turn.ID || rebound.Turn.StopReason != "cancelled" ||
		!slices.ContainsFunc(rebound.Events, func(event nativeACPEvent) bool {
			return strings.Contains(event.Text, "Pi inspected the approved fixture.")
		}) {
		t.Fatalf("Pi did not restore the native history and original receipt after restart: %+v", rebound)
	}
	refusal := r.pluginRefusal(r.request("flame.acp/open.v1", map[string]string{"cwd": t.TempDir(), "agentId": "pi", "nativeId": created.NativeID}), "pi-refuse-other-workspace")
	if refusal.Code != "session_unavailable" {
		t.Fatalf("the same native identity attached to another workspace: %+v", refusal)
	}
	program, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, append(program, '\n'), 0700); err != nil {
		t.Fatal(err)
	}
	r.restart()
	changed := r.pluginRefusal(r.request("flame.acp/open.v1", ref), "pi-refuse-replaced-program")
	if changed.Code != "agent_changed" {
		t.Fatalf("the original Session attached to a replaced executable: %+v", changed)
	}
}

func decodeACP(t *testing.T, response *protocol.PluginOutput, target any) {
	t.Helper()
	if err := json.Unmarshal(response.Output, target); err != nil {
		t.Fatal(err)
	}
}

func waitACP(t *testing.T, read func() nativeACPSession, phase string, ready func(nativeACPSession) bool) nativeACPSession {
	t.Helper()
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		last := read()
		if ready(last) {
			return last
		}
		select {
		case <-deadline.C:
			t.Fatalf("%s remained pending: turn=%+v permissions=%+v events=%+v", phase, last.Turn, last.Permissions, last.Events)
		case <-tick.C:
		}
	}
}

func preparePiRegistryFixture(t *testing.T, adapter, pi string) (string, string, <-chan struct{}) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	node, err := exec.LookPath("node")
	if err != nil || !filepath.IsAbs(adapter) || !filepath.IsAbs(pi) {
		t.Fatalf("Pi native test requires Node and absolute executables: %v", err)
	}
	pending := make(chan struct{}, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		servePiFixture(t, pending, w, request)
	}))
	t.Cleanup(provider.Close)
	work := filepath.Join(base, "work")
	piDir := filepath.Join(base, ".pi", "agent")
	extensions := filepath.Join(piDir, "extensions")
	for _, dir := range []string{work, extensions} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
	launcher := filepath.Join(base, "pi-acp-fixture")
	for path, body := range map[string]string{
		launcher: "#!/bin/sh\nexec env -i PATH=" + quote(filepath.Dir(node)+":/usr/bin:/bin") + " HOME=" + quote(base) +
			" PI_OFFLINE=1 PI_CODING_AGENT_DIR=" + quote(piDir) + " PI_ACP_PI_COMMAND=" + quote(pi) + " " + quote(adapter) + " \"$@\"\n",
		filepath.Join(piDir, "settings.json"): `{"defaultProvider":"fixture","defaultModel":"synthetic","quietStartup":true}`,
		filepath.Join(piDir, "models.json"):   fmt.Sprintf(`{"providers":{"fixture":{"baseUrl":%q,"api":"openai-completions","apiKey":"loopback","models":[{"id":"synthetic","name":"Fixture","contextWindow":8192,"maxTokens":512}]}}}`, provider.URL+"/v1"),
		filepath.Join(extensions, "require-permission.ts"): `export default function (pi) {
  pi.on("tool_call", async (event, context) => {
    if (event.toolName === "read" && !await context.ui.confirm("Read the fixture", "sample.txt"))
      return { block: true, reason: "Permission declined" };
  });
}`,
		filepath.Join(work, "sample.txt"): "Native Pi fixture\n",
	} {
		mode := os.FileMode(0600)
		if path == launcher {
			mode = 0700
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	return work, launcher, pending
}

func servePiFixture(t *testing.T, pending chan<- struct{}, w http.ResponseWriter, request *http.Request) {
	var input struct {
		Messages []struct {
			Role    string
			Content json.RawMessage
		}
	}
	if request.URL.Path != "/v1/chat/completions" || json.NewDecoder(request.Body).Decode(&input) != nil || len(input.Messages) == 0 {
		t.Errorf("unexpected Pi loopback provider request: %s", request.URL.Path)
		http.Error(w, "invalid fixture input", http.StatusBadRequest)
		return
	}
	last := input.Messages[len(input.Messages)-1]
	w.Header().Set("Content-Type", "text/event-stream")
	if strings.Contains(string(last.Content), "Wait for the original cancellation.") {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case pending <- struct{}{}:
		default:
		}
		select {
		case <-request.Context().Done():
		case <-t.Context().Done():
		}
		return
	}
	chunk := map[string]any{"role": "assistant", "content": "Pi inspected the approved fixture."}
	finish := "stop"
	if last.Role == "user" && strings.Contains(string(last.Content), "Read the fixture after permission.") {
		chunk = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "read_fixture", "type": "function", "function": map[string]string{"name": "read", "arguments": `{"path":"sample.txt"}`}}}}
		finish = "tool_calls"
	}
	for _, choice := range []map[string]any{
		{"index": 0, "delta": chunk, "finish_reason": nil},
		{"index": 0, "delta": map[string]any{}, "finish_reason": finish},
	} {
		event, _ := json.Marshal(map[string]any{"id": "pi-completion", "object": "chat.completion.chunk", "model": "synthetic", "created": 1, "choices": []any{choice}})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", event)
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}
