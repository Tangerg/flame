//go:build darwin || linux

package bootstrap

import (
	"context"
	"encoding/base64"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// A person's terminal belongs to its session. Its program goes on while nobody
// looks at it, and whoever comes back sees what it wrote meanwhile.
func TestAPersonsTerminalBelongsToItsSession(t *testing.T) {
	temp := t.TempDir()
	c := openConsole(t, func(cfg *assemblyConfig) {
		cfg.environment = environment.With(cfg.environment, "SHELL=/bin/bash", "TMPDIR="+temp)
	})
	work := func(session *protocol.SessionInfo, terminal, name string) (pid int) {
		t.Helper()
		person, file := c.watch(session, terminal), name+".pid"
		person.types("echo $$ > " + file + "; until [ -e " + name + " ]; do sleep 0.01; done; echo went'' on\r")
		pid = waitPluginPID(t, filepath.Join(c.folder, file), 0, lifecycleWaitBudget(t))
		person.leaves()
		return pid
	}

	session := c.session("Kept")
	terminal := c.openTerminal(session)
	pid := work(session, terminal, "kept")
	if err := os.WriteFile(filepath.Join(c.folder, "kept"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.watch(session, terminal).sees("went on")
	c.must(delivery.SessionsDelete, deletionRequest(t, c.api, session.ID), fixtureCommandKey("delete the session"))
	assertPluginExited(t, pid, time.Now().Add(lifecycleWaitBudget(t)))

	session = c.session("Forgotten")
	pid = work(session, c.openTerminal(session), "forgotten")
	c.close()
	assertPluginExited(t, pid, time.Now().Add(lifecycleWaitBudget(t)))
	if files, err := os.ReadDir(temp); err != nil || len(files) > 0 {
		t.Fatalf("terminal left files in its private temp directory: %v, %v", files, err)
	}
}

// The model and a person work on the same screen. What a person types is never
// followed by input that the model chose without having seen it.
func TestTheAgentAndAPersonShareTheAgentsTerminal(t *testing.T) {
	c := openConsole(t)
	session, elsewhere := c.session("Dialogue"), c.session("Elsewhere")
	opened := c.use(session, openTerminalTool, map[string]any{
		"command": `while printf 'name? '; read -r name; do echo "hello $name"; done; exit 3`, "wait_for": "name? ",
	})
	if opened.Screen != "name?" || opened.Status != "running" {
		t.Fatalf("opened terminal = %+v", opened)
	}
	typing := func(text string) map[string]any {
		return map[string]any{"terminal": opened.Terminal, "text": text, "wait_for": "hello"}
	}
	if answered := c.use(session, writeTerminalTool, typing("ana\n")); answered.Screen != "name? ana\nhello ana\nname?" {
		t.Fatalf("the program answered %q", answered.Screen)
	}
	if refusal := c.refusal(elsewhere, writeTerminalTool, typing("eve\n")); !strings.Contains(refusal, "no terminal "+opened.Terminal) {
		t.Fatalf("another session typed in the terminal: %q", refusal)
	}

	person := c.watch(session, opened.Terminal)
	person.sees("hello ana")
	person.types("bob\r")
	person.sees("hello bob")
	if refusal := c.refusal(session, writeTerminalTool, typing("eve\n")); !strings.Contains(refusal, "read it again") {
		t.Fatalf("the model typed without having seen what the person did: %q", refusal)
	}
	seen := c.use(session, readTerminalTool, map[string]any{"terminal": opened.Terminal})
	if !seen.UserTyped || !strings.HasSuffix(seen.Screen, "name? bob\nhello bob\nname?") {
		t.Fatalf("the model read %+v", seen)
	}
	c.use(session, writeTerminalTool, typing("cleo\n"))
	person.sees("hello cleo")

	ended := c.use(session, writeTerminalTool, map[string]any{"terminal": opened.Terminal, "keys": []string{"ctrl+d"}})
	if ended.Status != "exited" || ended.ExitCode == nil || *ended.ExitCode != 3 || !strings.Contains(ended.Screen, "hello cleo") {
		t.Fatalf("ended terminal = %+v", ended)
	}
	person.awaits("exit")

	if open := c.terminals(""); len(open) != 1 || open[0].Id != opened.Terminal || open[0].SessionId != session.ID || open[0].ExitCode.String() != "3" {
		t.Fatalf("terminals = %+v", open)
	}
	if open := c.terminals(elsewhere.ID); len(open) != 0 {
		t.Fatalf("another session lists the terminal: %+v", open)
	}
	c.watch(session, opened.Terminal).sees("hello cleo")
	closing := c.request(testsupport.WorkspaceConsoleCloseV1Method, testsupport.WorkspaceConsoleCloseV1Input{Terminal: opened.Terminal})
	pluginOutput[testsupport.WorkspaceConsoleCloseV1Output](c.poMCPRuntime, closing, fixtureCommandKey("close the terminal"))
	if open := c.terminals(session.ID); len(open) != 0 {
		t.Fatalf("closed terminal is still listed: %+v", open)
	}
}

// A cursor query uses the terminal's short reply deadline. The program
// pauses longer than that deadline while a paste is still in progress.
func TestTerminalAnswersDoNotCutShortAPaste(t *testing.T) {
	c := openConsole(t)
	session := c.session("Paste")
	opened := c.use(session, openTerminalTool, map[string]any{
		"command": `stty raw -echo
printf ready
dd bs=1 count=1 >/dev/null 2>&1
printf '\033[6n'
sleep 0.2
paste=$(dd bs=1 count=32767 2>/dev/null)
reply=$(dd bs=1 count=6 2>/dev/null)
if [ "${#paste}" = 32767 ] && [ "$reply" = "$(printf '\033[1;6R')" ]; then printf complete; fi`,
		"wait_for": "ready",
	})
	written := c.use(session, writeTerminalTool, map[string]any{
		"terminal": opened.Terminal, "text": strings.Repeat("x", 32768), "wait_for": "complete",
	})
	if written.Screen != "readycomplete" {
		t.Fatalf("program did not receive the paste and cursor report in order: %+v", written)
	}
}

func TestTerminalWaitIgnoresTheWindowTitle(t *testing.T) {
	c := openConsole(t)
	session := c.session("Terminal title")
	// The last 64 KiB of raw output after typing start inside the second title.
	padding := (64 << 10) - len("ready\adone")
	opened := c.use(session, openTerminalTool, map[string]any{
		"command": fmt.Sprintf(`
printf '\033]0;看 ready\007\033[36m姓\033[0m名? '
read -r name
printf '\033]0;build ready\007%%%dsdone' ''
read -r name`, padding),
		"wait_for": "姓名?",
	})
	if opened.Screen != "姓名?" || opened.Status != "running" {
		t.Fatalf("opened terminal = %+v", opened)
	}
	waitForTitle := func() {
		t.Helper()
		start := time.Now()
		c.use(session, readTerminalTool, map[string]any{
			"terminal": opened.Terminal, "wait_for": "ready", "wait_seconds": 1,
		})
		if elapsed := time.Since(start); elapsed < time.Second {
			t.Fatalf("the window title satisfied a wait for program output in %s", elapsed)
		}
	}
	waitForTitle()
	written := c.use(session, writeTerminalTool, map[string]any{"terminal": opened.Terminal, "text": "Lin\n"})
	if !strings.HasSuffix(written.Screen, "done") || written.Status != "running" {
		t.Fatalf("after the output window moved = %+v", written)
	}
	waitForTitle()
}

func TestTerminalHistoryShowsTheLinkLabel(t *testing.T) {
	c := openConsole(t)
	session := c.session("Scrollback")
	opened := c.use(session, openTerminalTool, map[string]any{
		"command": `
printf '\033]8;;https://example.invalid/看/hidden\007manual\033]8;;\007\n'
i=0
while [ "$i" -lt 40 ]; do echo "line $i"; i=$((i+1)); done
printf 'ready'
read -r name`,
		"wait_for": "ready",
	})
	read := c.use(session, readTerminalTool, map[string]any{"terminal": opened.Terminal, "history_lines": 40})
	if !strings.HasPrefix(read.History, "manual\nline 0\n") {
		t.Fatalf("scrollback = %q", read.History)
	}
}

func TestCanceledTerminalReadLeavesThePersonsInputUnread(t *testing.T) {
	c := openConsole(t)
	session := c.session("Interrupted answer")
	opened := c.use(session, openTerminalTool, map[string]any{
		"command": `while printf 'name? '; read -r name; do echo "hello $name"; done`, "wait_for": "name? ",
	})
	person := c.watch(session, opened.Terminal)
	person.sees("name?")

	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	watch := observeBefore(t, ctx, c.api, session.ID)
	waiting := c.start(session, readTerminalTool, map[string]any{
		"terminal": opened.Terminal, "wait_for": "finished",
	})
	var reading string
	for event, err := range watch.changes {
		if err != nil {
			t.Fatal(err)
		}
		if event.Change == nil {
			continue
		}
		for _, item := range event.Change.Items {
			if item.RunID == waiting.rootID && item.State == protocol.ItemOpen && item.Body.Tool != nil && item.Body.Tool.Name == readTerminalTool {
				reading = item.ID
			}
		}
		if reading != "" {
			break
		}
	}
	if reading == "" {
		t.Fatal("the model did not start reading the terminal")
	}
	person.types("bob\r")
	person.sees("hello bob")
	c.must(delivery.RunsCancel, cancelRequest(t, c.api, waiting.rootID, ""), fixtureCommandKey("stop reading"))
	awaitBoundary(t, waiting, "the canceled terminal read")
	item := c.must(delivery.ItemsGet, protocol.GetItemRequest{SessionKey: session.Key(), ItemID: reading}, "").(*protocol.Item)
	if item.State != protocol.ItemCanceled || item.Body.Problem == nil || item.Body.Problem.Code != protocol.ProblemToolCanceled || len(item.Body.Structured) != 0 {
		t.Fatalf("the canceled read returned %+v", item)
	}

	write := map[string]any{"terminal": opened.Terminal, "text": "lee\n", "wait_for": "hello lee"}
	if refusal := c.refusal(session, writeTerminalTool, write); !strings.Contains(refusal, "read it again") {
		t.Fatalf("write after a canceled read: %s", refusal)
	}
	seen := c.use(session, readTerminalTool, map[string]any{"terminal": opened.Terminal})
	if !seen.UserTyped || !strings.Contains(seen.Screen, "hello bob") {
		t.Fatalf("the model read %+v", seen)
	}
	c.use(session, writeTerminalTool, write)
	person.sees("hello lee")
}

// The program gets what a person made of the input, and the record tells it
// from what the model wanted to type.
func TestAPersonRevisesWhatTheAgentTypes(t *testing.T) {
	c := openConsole(t, func(cfg *assemblyConfig) { cfg.approvalMode = approval.ModeBalanced })
	session := c.session("Revision")
	allow := func(watch *sessionObservation, phase string, revised map[string]any) protocol.Request {
		t.Helper()
		awaitBoundary(t, watch, phase)
		request := c.pendingRequest(watch.rootID, protocol.RequestApproval)
		reply := decision(request, protocol.DecisionAllow)
		if revised != nil {
			preview := c.must(delivery.RequestsPreview, previewApprovalRequest(t, request, protocol.DecisionAllow, revised, false), "").(*protocol.ApprovalPreview)
			reply.Answers[0].Preview = &preview.Preview
		}
		c.poMCPRuntime.respond(reply, fixtureCommandKey("allow "+phase))
		return request
	}
	allow(c.start(session, openTerminalTool, map[string]any{"command": `printf 'name? '; read -r name; echo "hello $name"`, "wait_for": "name? "}), "the program", nil)
	terminal := shownBy(t, <-c.results).Terminal

	input := map[string]any{"terminal": terminal, "text": "ana\n"}
	revised := map[string]any{"terminal": terminal, "text": "bob\n"}
	request := allow(c.start(session, writeTerminalTool, input), "the input", revised)
	if screen := shownBy(t, <-c.results).Screen; screen != "name? bob\nhello bob" {
		t.Fatalf("the program got %q", screen)
	}
	recorded := c.must(delivery.ItemsGet, protocol.GetItemRequest{SessionKey: request.SessionKey, ItemID: request.ItemID}, "").(*protocol.Item)
	for _, side := range []struct {
		encoded []byte
		want    map[string]any
	}{{recorded.Body.Arguments, input}, {recorded.Body.EditedArguments, revised}} {
		var arguments map[string]any
		if err := json.Unmarshal(side.encoded, &arguments); err != nil || !maps.Equal(arguments, side.want) {
			t.Fatalf("recorded arguments = %s, %v; want %v", side.encoded, err, side.want)
		}
	}
}

// A program of the agent outlives the Run that started it and nothing else.
func TestAgentTerminalsEndWithTheirSessionAndTheRuntime(t *testing.T) {
	c := openConsole(t)
	// The program ignores that its terminal hangs up, and it has a child.
	program := func(name string) (command string, started func() []int) {
		parent, child := filepath.Join(c.folder, name+".pid"), filepath.Join(c.folder, name+"-child.pid")
		return fmt.Sprintf("trap '' HUP; sleep 600 & echo $! > %s; echo $$ > %s; echo started; while :; do wait; done", filepath.Base(child), filepath.Base(parent)), func() []int {
			wait := lifecycleWaitBudget(t)
			return []int{waitPluginPID(t, parent, 0, wait), waitPluginPID(t, child, 0, wait)}
		}
	}
	gone := func(pids []int) {
		t.Helper()
		for _, pid := range pids {
			assertPluginExited(t, pid, time.Now().Add(lifecycleWaitBudget(t)))
		}
	}

	closed := c.session("Closed by the agent")
	command, started := program("closed")
	terminal := c.use(closed, openTerminalTool, map[string]any{"command": command, "wait_for": "started"}).Terminal
	c.call(closed, closeTerminalTool, map[string]any{"terminal": terminal})
	gone(started())

	deleted := c.session("Deleted")
	command, started = program("deleted")
	c.use(deleted, openTerminalTool, map[string]any{"command": command, "wait_for": "started"})
	c.must(delivery.SessionsDelete, deletionRequest(t, c.api, deleted.ID), fixtureCommandKey("delete the session"))
	gone(started())

	waiting := c.session("Waiting")
	command, started = program("waiting")
	c.start(waiting, openTerminalTool, map[string]any{"command": command, "wait_for": "never", "wait_seconds": 120})
	pids := started()
	c.close()
	gone(pids)
}

const (
	openTerminalTool  = "workspace_console_open_terminal"
	readTerminalTool  = "workspace_console_read_terminal"
	writeTerminalTool = "workspace_console_write_terminal"
	closeTerminalTool = "workspace_console_close_terminal"
)

type consoleFixture struct {
	*poMCPRuntime
	home, folder string
	request      func(string, any) protocol.CallPluginRequest
	calls        int
	next         atomic.Pointer[chat.ToolCall]
	results      chan chat.ToolResult
}

func openConsole(t *testing.T, configure ...func(*assemblyConfig)) *consoleFixture {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	for _, adjust := range configure {
		adjust(&cfg)
	}
	c := &consoleFixture{home: cfg.userHome, folder: cfg.defaultWorkspacePath, results: make(chan chat.ToolResult, 1)}
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(c.respond)}
	c.poMCPRuntime = poMCPOpen(t, cfg)
	installed := poMCPActivate(c.poMCPRuntime, filepath.Join(firstPartyPackages, "workspace-console"))
	c.awaitTool(installed.ID, openTerminalTool)
	c.request = installedCapabilityRequests(t, installed, "console")
	return c
}

// respond makes one tool call in each Run.
func (c *consoleFixture) respond(_ context.Context, request *chat.Request) (*chat.Response, error) {
	call := c.next.Load()
	for _, result := range clonedToolResults(request.Messages) {
		if result.ID == call.ID {
			c.results <- result
			return completedTextResponse("Done."), nil
		}
	}
	return toolCallResponse(deferredToolCall(request, "discover-"+call.ID, *call)), nil
}

func (c *consoleFixture) session(title string) *protocol.SessionInfo {
	c.t.Helper()
	return c.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(c.t, c.api, c.folder), Title: title,
	}}, fixtureCommandKey("open "+title)).(*protocol.SessionInfo)
}

func (c *consoleFixture) start(session *protocol.SessionInfo, tool string, arguments map[string]any) *sessionObservation {
	c.t.Helper()
	c.calls++
	id := fmt.Sprintf("call-%d", c.calls)
	c.next.Store(&chat.ToolCall{ID: id, Name: tool, Arguments: generatedJSON(c.t, arguments).String()})
	return c.startText(session.ID, tool, fixtureCommandKey(id))
}

func (c *consoleFixture) call(session *protocol.SessionInfo, tool string, arguments map[string]any) chat.ToolResult {
	c.t.Helper()
	awaitBoundary(c.t, c.start(session, tool, arguments), tool)
	return <-c.results
}

type shownTerminal struct {
	Terminal  string `json:"terminal"`
	Status    string `json:"status"`
	ExitCode  *int   `json:"exit_code"`
	UserTyped bool   `json:"user_typed"`
	History   string `json:"history"`
	Screen    string `json:"screen"`
}

func shownBy(t *testing.T, result chat.ToolResult) shownTerminal {
	t.Helper()
	text, _ := result.Output.Text()
	var shown shownTerminal
	if result.IsError || json.Unmarshal([]byte(text), &shown) != nil {
		t.Fatalf("%s returned %q", result.Name, text)
	}
	return shown
}

func (c *consoleFixture) use(session *protocol.SessionInfo, tool string, arguments map[string]any) shownTerminal {
	c.t.Helper()
	return shownBy(c.t, c.call(session, tool, arguments))
}

func (c *consoleFixture) refusal(session *protocol.SessionInfo, tool string, arguments map[string]any) string {
	c.t.Helper()
	result := c.call(session, tool, arguments)
	text, _ := result.Output.Text()
	if !result.IsError {
		c.t.Fatalf("%s returned %q instead of a refusal", tool, text)
	}
	return text
}

func (c *consoleFixture) terminals(session string) []*testsupport.WorkspaceConsoleAgentTerminal {
	c.t.Helper()
	input := testsupport.WorkspaceConsoleTerminalsV1Input{}
	if session != "" {
		input.SessionId = &session
	}
	return pluginOutput[testsupport.WorkspaceConsoleTerminalsV1Output](c.poMCPRuntime, c.request(testsupport.WorkspaceConsoleTerminalsV1Method, input), "").Terminals
}

// openTerminal opens a terminal of the person and returns its ID.
func (c *consoleFixture) openTerminal(session *protocol.SessionInfo) string {
	c.t.Helper()
	input := testsupport.WorkspaceConsoleOpenV1Input{SessionId: session.ID, Project: session.ProjectID, Directory: c.directory(session)}
	return pluginOutput[testsupport.WorkspaceConsoleOpenV1Output](c.poMCPRuntime, c.request(testsupport.WorkspaceConsoleOpenV1Method, input), fixtureCommandKey("open a terminal in "+session.ID)).Terminal
}

func (c *consoleFixture) directory(session *protocol.SessionInfo) string {
	c.t.Helper()
	return testWorkspace(c.t, c.api, session.WorkspaceID).Root.HostPath
}

// consolePerson has a terminal open in the Dock.
type consolePerson struct {
	t      *testing.T
	ctx    context.Context
	socket *websocket.Conn
	shown  strings.Builder
}

func (c *consoleFixture) watch(session *protocol.SessionInfo, terminal string) *consolePerson {
	c.t.Helper()
	const origin = "http://localhost"
	input := testsupport.WorkspaceConsoleChannelV1Input{
		SessionId: session.ID, Project: session.ProjectID, Directory: c.directory(session), Terminal: &terminal, Origin: origin,
	}
	address := pluginOutput[testsupport.WorkspaceConsoleChannelV1Output](c.poMCPRuntime, c.request(testsupport.WorkspaceConsoleChannelV1Method, input), "")
	ctx, cancel := context.WithTimeout(c.t.Context(), lifecycleWaitBudget(c.t))
	c.t.Cleanup(cancel)
	socket, _, err := websocket.Dial(ctx, address.Url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { _ = socket.CloseNow() })
	person := &consolePerson{t: c.t, ctx: ctx, socket: socket}
	person.sends(map[string]any{"type": "open", "width": 80, "height": 24})
	return person
}

func (p *consolePerson) sends(packet map[string]any) {
	p.t.Helper()
	if err := wsjson.Write(p.ctx, p.socket, packet); err != nil {
		p.t.Fatal(err)
	}
}

func (p *consolePerson) types(text string) {
	p.t.Helper()
	p.sends(map[string]any{"type": "input", "data": text})
}

// leaves closes the view, as switching to another session does.
func (p *consolePerson) leaves() {
	p.t.Helper()
	if err := p.socket.Close(websocket.StatusNormalClosure, ""); err != nil {
		p.t.Fatal(err)
	}
}

func (p *consolePerson) next() string {
	p.t.Helper()
	var event struct {
		Type    string `json:"type"`
		Data    string `json:"data"`
		Seq     uint64 `json:"seq"`
		Message string `json:"message"`
	}
	if err := wsjson.Read(p.ctx, p.socket, &event); err != nil {
		p.t.Fatalf("the terminal showed %q: %v", p.shown.String(), err)
	}
	switch event.Type {
	case "error":
		p.t.Fatalf("the terminal failed: %s", event.Message)
	case "output":
		written, err := base64.StdEncoding.DecodeString(event.Data)
		if err != nil {
			p.t.Fatal(err)
		}
		p.shown.Write(written)
		p.sends(map[string]any{"type": "ack", "seq": event.Seq})
	}
	return event.Type
}

func (p *consolePerson) sees(text string) {
	p.t.Helper()
	for !strings.Contains(p.shown.String(), text) {
		p.next()
	}
}

func (p *consolePerson) awaits(event string) {
	p.t.Helper()
	for p.next() != event {
	}
}
