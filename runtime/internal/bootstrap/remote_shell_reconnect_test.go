package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"iter"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/tools/content"
)

func TestRemoteShellReattachesToOriginalProcessAndOutput(t *testing.T) {
	workspace := t.TempDir()
	shell := filepath.Join(t.TempDir(), "workspace-shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nprintf 'distribution shell\\n'\nexec /bin/sh \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	const origin = "server workspace café\n"
	if err := os.WriteFile(filepath.Join(workspace, "origin.txt"), []byte(origin), 0600); err != nil {
		t.Fatal(err)
	}
	var selected atomic.Pointer[chat.ToolCall]
	observed := make(chan chat.ToolResult, 4)
	model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		call := selected.Load()
		if call == nil || len(request.Tools) == 0 {
			return completedTextResponse("Remote shell"), nil
		}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult == nil || part.ToolResult.ID != call.ID {
					continue
				}
				select {
				case observed <- *part.ToolResult:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				return completedTextResponse("Observed the command"), nil
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(*call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})
	cfg := testRuntimeConfig(t)
	cfg.distribution.Shell = shell
	cfg.modelProviders = scriptedProviders{model: model}
	host, api := buildProtocolRuntime(t, cfg, cfg.stores.DataDirectory)
	if err := cfg.stores.ApprovalModes.SetDefaultMode(t.Context(), approval.ModeYolo); err != nil {
		t.Fatal(err)
	}
	discovery, err := api.query[*protocol.DiscoverResponse](t.Context(), "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	const token = "remote-shell-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(),
		Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo, LocalToken: token,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	remote := httptest.NewServer(server.Handler())
	t.Cleanup(remote.Close)
	backend := newBackendClient(t, host)
	defer backend.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	connect := func() *runtimeclient.Client {
		t.Helper()
		client, err := runtimeclient.Connect(ctx, runtimeclient.RemoteConfig{Endpoint: remote.URL, Token: token})
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
	options := func(key string) protocol.CommandOptions {
		return protocol.CommandOptions{IdempotencyKey: fixtureCommandKey(key), IdempotencyNamespace: discovery.Scope}
	}
	first := connect()
	defer first.Close()
	session, err := first.CreateSession(ctx, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		Title: "Remote shell", WorkspaceID: testWorkspaceID(t, api, workspace),
	}}, options("remote-shell-session"))
	if err != nil {
		t.Fatal(err)
	}
	toolOutput := func(key string) string {
		t.Helper()
		select {
		case result := <-observed:
			output, _ := result.Output.Text()
			if result.ID != key || result.IsError {
				t.Fatalf("%s tool output: %s", key, output)
			}
			return output
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return ""
		}
	}
	start := func(client *runtimeclient.Client, key string) (*protocol.Started, *sessionObservation) {
		t.Helper()
		observation := observeRemote(t, ctx, client, session.ID)
		started, err := client.StartRun(ctx, protocol.StartRunRequest{
			Target: existingTarget(&observation.view.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: key}},
		}, options(key))
		if err != nil {
			t.Fatal(err)
		}
		observation.rootID = started.RunID
		return started, observation
	}
	call := func(client *runtimeclient.Client, key, name, arguments string) string {
		t.Helper()
		selected.Store(&chat.ToolCall{ID: key, Name: name, Arguments: arguments})
		ack, events := start(client, key)
		awaitBoundary(t, events, key)
		run, err := client.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: ack.RunID})
		if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("%s ended without an observed tool result: %+v %v", key, run, err)
		}
		return toolOutput(key)
	}
	var launched struct {
		ShellID string `json:"shell_id"`
	}
	if out, err := exec.CommandContext(ctx, "mkfifo", filepath.Join(workspace, "advance")).CombinedOutput(); err != nil {
		t.Fatalf("create watcher gate: %s %v", out, err)
	}
	output := call(first, "launch-remote-process", "shell", `{"command":"printf 'worker=%s\\n' \"$$\"; printf 'origin=%s\\n' \"$(cat origin.txt)\"; read -r line < advance; printf 'advanced\\n'; exec sleep 300","description":"Start a workspace watcher","run_in_background":true}`)
	if err := json.Unmarshal([]byte(output), &launched); err != nil || launched.ShellID == "" {
		t.Fatalf("background command has no retained identity: %s %v", output, err)
	}
	ref := protocol.ShellKey{SessionID: session.ID, ShellID: launched.ShellID}
	const initial = "origin=" + origin
	ack, pages, err := first.WatchShell(ctx, protocol.WatchShellRequest{ShellKey: ref})
	if err != nil || ack == nil || ack.Shell.SessionID != ref.SessionID || ack.Shell.ID != ref.ShellID || ack.From != "0" || ack.Shell.RunID == "" || ack.Shell.ItemID == "" {
		t.Fatalf("could not follow the live handle: %+v %v", ack, err)
	}
	var log string
	for page, err := range pages {
		if err != nil || page.Data == nil || page.Data.Offset != strconv.Itoa(len(log)) {
			t.Fatalf("streaming live log after %q: %+v %v", log, page, err)
		}
		log += string(page.Data.Bytes)
		if strings.HasSuffix(log, initial) {
			break
		}
	}
	pid := strings.TrimSuffix(strings.TrimPrefix(log, "distribution shell\nworker="), "\n"+initial)
	if n, err := strconv.Atoi(pid); err != nil || n <= 0 {
		t.Fatalf("missing remote worker PID in %q", log)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := connect()
	defer second.Close()
	active, err := second.ListShells(ctx, protocol.ListShellsRequest{SessionID: session.ID})
	if err != nil || len(active.Data) != 1 || active.Data[0].ID != ref.ShellID || active.Data[0].State != protocol.ShellRunning || active.Data[0].RunID != ack.Shell.RunID || active.Data[0].ItemID != ack.Shell.ItemID || active.Data[0].Title != "Start a workspace watcher" {
		t.Fatalf("reconnection did not find the live original command: %+v %v", active, err)
	}
	var waiting struct {
		ShellID string `json:"shell_id"`
		Status  string `json:"status"`
	}
	observation := call(second, "bounded-observation", "read_shell_output",
		`{"shell_id":"`+launched.ShellID+`","wait":true,"timeout_millis":1}`)
	if err := json.Unmarshal([]byte(observation), &waiting); err != nil || waiting.ShellID != ref.ShellID || waiting.Status != "still running" {
		t.Fatalf("bounded read of a live command = %s, %v", observation, err)
	}
	info, err := second.ReadFile(ctx, protocol.ReadFileRequest{
		WorkspaceID: testWorkspaceID(t, api, workspace), Path: "origin.txt", Mode: protocol.ReadText,
	})
	if err != nil || info.Text == nil || *info.Text != origin {
		t.Fatalf("workspace reader diverged from the shell's directory: %+v %v", info, err)
	}
	other, err := second.CreateSession(ctx, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		Title: "Another Session", WorkspaceID: testWorkspaceID(t, api, workspace),
	}}, options("other-shell-session"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.WatchShell(ctx, protocol.WatchShellRequest{
		ShellKey: protocol.ShellKey{SessionID: other.ID, ShellID: ref.ShellID},
	}); !errors.Is(err, protocol.ErrOutputReleased) {
		t.Fatalf("another Session could observe the original handle: %v", err)
	}
	stale := protocol.ReleaseShellRequest{ShellKey: ref, Version: active.Data[0].Version}
	if _, err := second.ReleaseShell(ctx, stale, options("release-before-exit")); !errors.Is(err, protocol.ErrShellRunning) {
		t.Fatalf("release before exit: %v", err)
	}
	if result := host.Endpoint().Invoke(ctx, delivery.Name("shells.stop"), ref, protocol.CommandOptions{}); !errors.Is(result.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("shell stop admitted no key: %v", result.Failure)
	}
	resume := protocol.WatchShellRequest{ShellKey: ref, Offset: strconv.Itoa(len(log))}
	beyond := resume
	beyond.Offset = strconv.Itoa(len(log) + 1)
	if _, _, err := second.WatchShell(ctx, beyond); !errors.Is(err, protocol.ErrOffsetInvalid) {
		t.Fatalf("subscribing beyond the live end: %v", err)
	}
	_, resumed, err := second.WatchShell(ctx, resume)
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(resumed)
	defer stop()
	if page, err, ok := next(); !ok || err != nil || page.Data == nil || page.Data.Offset != resume.Offset || page.Data.Next != resume.Offset || len(page.Data.Bytes) != 0 {
		t.Fatalf("first page after reconnect = %+v %v", page, err)
	}
	// A second observer may resume inside a UTF-8 scalar and leave without
	// advancing the live observer's cursor or stopping the process.
	split := strings.Index(log, "é") + 1
	part := protocol.WatchShellRequest{ShellKey: ref, Offset: strconv.Itoa(split)}
	_, partial, err := second.WatchShell(ctx, part)
	if err != nil {
		t.Fatal(err)
	}
	readPart, closePart := iter.Pull2(partial)
	piece, err, ok := readPart()
	closePart()
	if !ok || err != nil || piece.Data == nil || piece.Data.Offset != part.Offset || piece.Data.Next != resume.Offset || string(piece.Data.Bytes) != log[split:] {
		t.Fatalf("independent byte offset = %+v %v", piece, err)
	}
	prefixLength := int64(len(log) - len(initial))
	const follow = "follow-watcher"
	selected.Store(&chat.ToolCall{ID: follow, Name: "read_shell_output",
		Arguments: `{"shell_id":"` + ref.ShellID + `","offset":` + strconv.FormatInt(prefixLength, 10) + `,"wait":true}`})
	_, watcher := start(second, follow)
	advance := exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'continue\\n' > advance")
	advance.Dir = workspace
	if err := advance.Run(); err != nil {
		t.Fatal(err)
	}
	page, err, ok := next()
	if !ok || err != nil || page.Data == nil || page.Data.Offset != resume.Offset || string(page.Data.Bytes) != "advanced\n" {
		t.Fatalf("missing live output alongside model observation: %+v %v", page, err)
	}
	stopped, err := second.StopShell(ctx, ref, options("stop-watcher"))
	if err != nil || stopped.ID != ref.ShellID || stopped.State != protocol.ShellStopping && stopped.State != protocol.ShellExited {
		t.Fatalf("stop: %+v %v", stopped, err)
	}
	awaitBoundary(t, watcher, "read_shell_output")
	if raw := toolOutput(follow); !strings.Contains(raw, "advanced") || !strings.Contains(raw, "origin=server workspace") {
		t.Fatalf("model missed output since the requested offset: %q", raw)
	}
	arguments := `{"shell_id":"` + launched.ShellID + `","wait":true}`
	read := func(key string) string {
		t.Helper()
		raw := call(second, key, "read_shell_output", arguments)
		var page struct {
			ShellID string          `json:"shell_id"`
			Status  string          `json:"status"`
			Stdout  content.Content `json:"stdout"`
		}
		if err := json.Unmarshal([]byte(raw), &page); err != nil || page.ShellID != launched.ShellID || !strings.Contains(page.Status, "finished") {
			t.Fatalf("original finished shell output unavailable: %s %v", raw, err)
		}
		text, _ := page.Stdout.Text()
		return text
	}
	want := log + "advanced\n"
	if page, err, ok := next(); !ok || err != nil || page.Exit == nil || page.Exit.State != protocol.ShellExited || page.Exit.Signal == "" || page.Exit.Next != strconv.Itoa(len(want)) {
		t.Fatalf("missing exit after last output: %+v %v", page, err)
	}
	if page, err, ok := next(); ok {
		t.Fatalf("log continued after exit: %+v %v", page, err)
	}
	if got := read("first-log-read"); got != want {
		t.Fatalf("original log = %q, want %q", got, want)
	}
	if got := read("repeat-log-read"); got != want {
		t.Fatalf("reconnected client did not replay original log: %q", got)
	}
	replayFrom := protocol.WatchShellRequest{ShellKey: ref, Offset: strconv.FormatInt(prefixLength, 10)}
	checkReplay := func(start *protocol.ShellStart, replay iter.Seq2[protocol.ShellEvent, error], err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		start.Shell.ID = "released"
		last, closeReplay := iter.Pull2(replay)
		defer closeReplay()
		page, err, ok := last()
		if !ok || err != nil || page.Data == nil || page.Data.ShellID != ref.ShellID || string(page.Data.Bytes) != want[prefixLength:] || page.Data.Offset != strconv.FormatInt(prefixLength, 10) || page.Data.Next != strconv.Itoa(len(want)) || page.Data.HasMore {
			t.Fatalf("original terminal log page: %+v %v", page, err)
		}
		next := page.Data.Next
		page.Data.Next = "0"
		page.Data.HasMore = true
		clear(page.Data.Bytes)
		page.Data.Bytes = nil
		if end, err, ok := last(); !ok || err != nil || end.Exit == nil || end.Exit.Signal == "" || end.Exit.Next != next {
			t.Fatalf("original terminal log exit: %+v %v", end, err)
		}
	}
	direct := host.Endpoint().Invoke(ctx, delivery.Name("shells.watch"), replayFrom, protocol.CommandOptions{})
	checkReplay(direct.Stream[*protocol.ShellStart, protocol.ShellEvent]("shells.watch"))
	checkReplay(second.WatchShell(ctx, replayFrom))
	checkReplay(backend.WatchShell(ctx, replayFrom))
	if _, err := second.ReleaseShell(ctx, stale, options("release-stale")); !errors.Is(err, protocol.ErrVersionConflict) {
		t.Fatalf("stale release: %v", err)
	}
	done, err := second.ListShells(ctx, protocol.ListShellsRequest{SessionID: ref.SessionID, ShellID: ref.ShellID, RunID: ack.Shell.RunID, State: protocol.ShellExited})
	if err != nil || len(done.Data) != 1 || done.Data[0].Signal == "" || done.Data[0].Next != strconv.Itoa(len(want)) {
		t.Fatalf("terminal filter: %+v %v", done, err)
	}
	// Lose only the final write after dispatch. A later replay must not
	// attempt to stop the shell again, even after its handle disappears.
	uncertain := options("stop-ended-lost-receipt")
	questionCrashDatabase(t, cfg.stores.DataDirectory, `CREATE TRIGGER lose_stop_receipt
        BEFORE UPDATE OF kind ON idempotency_records
        WHEN OLD.method='shells.stop' AND OLD.kind='pending_response' AND NEW.kind='response'
        BEGIN SELECT RAISE(ABORT, 'lost stop receipt'); END`)
	_, err = second.StopShell(ctx, ref, uncertain)
	questionCrashDatabase(t, cfg.stores.DataDirectory, "DROP TRIGGER lose_stop_receipt")
	if errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) || !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("lost dispatch receipt: %v", err)
	}
	evidence, ok := errors.AsType[*protocol.CommandError](err)
	if !ok || evidence.Evidence.Receipt == nil || evidence.Evidence.Receipt.Key != uncertain.IdempotencyKey || evidence.Evidence.Outcome != protocol.DecisionUnconfirmed {
		t.Fatalf("stop error lost the accepted decision: %v", err)
	}
	lookup, err := second.GetCommand(ctx, protocol.GetCommandRequest{Key: uncertain.IdempotencyKey})
	if err != nil || lookup.State != protocol.LookupAccepted || lookup.Outcome != protocol.DecisionUnconfirmed || lookup.Decision == nil || lookup.Decision.Failure == nil || lookup.Decision.Failure.Code != protocol.ErrDispatchUnconfirmed.Error() {
		t.Fatalf("unconfirmed stop lookup: %+v %v", lookup, err)
	}
	if _, err := lookup.Result[protocol.Shell](discovery.Scope, "shells.stop", uncertain.IdempotencyKey); !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("stop outcome after receipt loss: %v", err)
	}
	release := protocol.ReleaseShellRequest{ShellKey: ref, Version: done.Data[0].Version}
	removed, err := second.ReleaseShell(ctx, release, options("release-ended"))
	if err != nil || removed.ID != ref.ShellID {
		t.Fatalf("release: %+v %v", removed, err)
	}
	again, err := second.ReleaseShell(ctx, release, options("release-ended"))
	if err != nil || *again != *removed {
		t.Fatalf("release replay: %+v %v", again, err)
	}
	if _, err := second.StopShell(ctx, ref, uncertain); errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) || !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("unconfirmed replay after release: %v", err)
	}
	proof, err := second.GetCommand(ctx, protocol.GetCommandRequest{Key: uncertain.IdempotencyKey, IncludeResult: new(false)})
	if err != nil || proof.State != protocol.LookupAccepted || proof.Outcome != protocol.DecisionUnconfirmed || proof.Receipt == nil || proof.Receipt.RequestID != lookup.Receipt.RequestID || proof.Decision != nil || proof.Body == nil || proof.Body.State != protocol.BodyNotRequested {
		t.Fatalf("stop receipt after release: %+v %v", proof, err)
	}
	if again, err := second.StopShell(ctx, ref, options("stop-watcher")); err != nil || again.Version != stopped.Version {
		t.Fatalf("stop replay: %+v %v", again, err)
	}
	if _, _, err := second.WatchShell(ctx, protocol.WatchShellRequest{ShellKey: ref}); !errors.Is(err, protocol.ErrOutputReleased) {
		t.Fatalf("the released log remained attached: %v", err)
	}
	if output, err := exec.CommandContext(ctx, "mkfifo", filepath.Join(workspace, "foreground-release"), filepath.Join(workspace, "foreground-started")).CombinedOutput(); err != nil {
		t.Fatalf("create foreground gate: %s %v", output, err)
	}
	const foreground = "foreground-shell"
	selected.Store(&chat.ToolCall{ID: foreground, Name: "shell", Arguments: `{"command":"printf 'before\\n\\344\\270' >&2; printf ready > foreground-started; read -r line < foreground-release; printf '\\255文 foreground result\\n'","description":"Read one line in the foreground","auto_background_after_seconds":20}`})
	acknowledged, events := start(second, foreground)
	ready := exec.CommandContext(ctx, "/bin/sh", "-c", "cat foreground-started")
	ready.Dir = workspace
	if out, err := ready.Output(); err != nil || string(out) != "ready" {
		t.Fatalf("foreground shell did not reach barrier: %s %v", out, err)
	}
	retained, err := second.ListShells(ctx, protocol.ListShellsRequest{SessionID: session.ID})
	if err != nil || len(retained.Data) != 0 {
		t.Fatalf("foreground shell published a retained handle: %+v %v", retained, err)
	}
	unblock := exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'continue\\n' > foreground-release")
	unblock.Dir = workspace
	if err := unblock.Run(); err != nil {
		t.Fatal(err)
	}
	const complete = "distribution shell\nbefore\n中文 foreground result\n"
	view := awaitBoundary(t, events, foreground)
	var completed int
	for _, item := range view.Items.Data {
		if item.RunID == acknowledged.RunID && item.Kind == protocol.ItemTool && item.State == protocol.ItemSettled {
			completed++
		}
	}
	if completed != 1 {
		t.Fatalf("expected a single committed foreground tool, got %d", completed)
	}
	var immediate struct {
		ShellID string          `json:"shell_id"`
		Stdout  content.Content `json:"stdout"`
	}
	if raw := toolOutput(foreground); json.Unmarshal([]byte(raw), &immediate) != nil || immediate.ShellID != "" {
		t.Fatalf("foreground result published a retained handle: %s", raw)
	}
	if output, _ := immediate.Stdout.Text(); output != complete {
		t.Fatalf("foreground output = %q", output)
	}
	execution := call(second, "bounded-execution", "shell",
		`{"command":"exec sleep 300","description":"Observe the execution deadline","timeout_millis":100}`)
	var finished struct {
		Killed   bool `json:"killed"`
		ExitCode *int `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(execution), &finished); err != nil || !finished.Killed || finished.ExitCode == nil || *finished.ExitCode == 0 {
		t.Fatalf("hard execution deadline did not terminate the process: %s, %v", execution, err)
	}
}

func TestShellReadersDrainTheRetainedLogBeforeReportingOverflow(t *testing.T) {
	const command = "read -r line < advance; exec head -c 10000000 /dev/zero"
	f := openCallingRuntime(t, approval.ModeYolo, shellCall(command, true))
	t.Cleanup(f.close)
	first := connectRuntimeHTTP(t, f.Instance, f.api, 0)
	second := connectRuntimeHTTP(t, f.Instance, f.api, 0)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "mkfifo", filepath.Join(f.workspace(), "advance")).Run(); err != nil {
		t.Fatal(err)
	}
	if outcome := f.start().end(); outcome.Kind != runoutcome.Completed {
		t.Fatalf("background launch failed: %+v", outcome)
	}
	launch := toolResultNamed(f.asked.Load(), "shell")
	if launch == nil || launch.IsError {
		t.Fatalf("background launch was not observed: %+v", launch)
	}
	output, _ := launch.Output.Text()
	var overflowing struct {
		ShellID string `json:"shell_id"`
	}
	if err := json.Unmarshal([]byte(output), &overflowing); err != nil || overflowing.ShellID == "" {
		t.Fatalf("overflow launch: %s, %v", output, err)
	}
	key := protocol.ShellKey{SessionID: f.session.ID, ShellID: overflowing.ShellID}
	type shellObservation struct {
		exit  *protocol.ShellExit
		err   error
		count int
	}
	outcomes := make(chan shellObservation, 2)
	for _, viewer := range []*runtimeclient.Client{first, second} {
		_, stream, err := viewer.WatchShell(ctx, protocol.WatchShellRequest{ShellKey: key})
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			var value shellObservation
			for event, err := range stream {
				if err != nil {
					value.err = err
					break
				}
				if event.Data != nil {
					value.count += len(event.Data.Bytes)
				}
				if event.Exit != nil {
					if value.exit != nil {
						value.err = errors.New("duplicate shell exit")
					}
					value.exit = event.Exit
				}
			}
			outcomes <- value
		}()
	}
	write := exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'overflow\\n' > advance")
	write.Dir = f.workspace()
	if err := write.Run(); err != nil {
		t.Fatal(err)
	}
	var owner *protocol.ShellExit
	for range 2 {
		seen := <-outcomes
		if seen.err != nil || seen.exit == nil || seen.exit.Problem == nil || seen.exit.EndedAt.IsZero() || seen.count != 8<<20 || seen.exit.Next != strconv.Itoa(seen.count) {
			t.Fatalf("overflow did not drain before exit: %+v, %v (%d bytes)", seen.exit, seen.err, seen.count)
		}
		if owner != nil && !reflect.DeepEqual(owner, seen.exit) {
			t.Fatalf("observers disagreed on exit: %+v vs %+v", owner, seen.exit)
		}
		owner = seen.exit
	}
	listed, err := second.ListShells(ctx, protocol.ListShellsRequest{SessionID: key.SessionID, ShellID: key.ShellID})
	if err != nil || len(listed.Data) != 1 {
		t.Fatalf("retained overflow process: %+v %v", listed, err)
	}
	ended := listed.Data[0]
	if ended.EndedAt == nil || !ended.EndedAt.Equal(owner.EndedAt) || ended.State != owner.State || ended.Next != owner.Next || ended.Signal != owner.Signal || !reflect.DeepEqual(ended.ExitCode, owner.ExitCode) {
		t.Fatalf("process result differs from observation: %+v vs %+v", ended, owner)
	}
	if _, err := second.ReleaseShell(ctx, protocol.ReleaseShellRequest{ShellKey: key, Version: ended.Version}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("release-overflow")}); err != nil {
		t.Fatal(err)
	}
}
