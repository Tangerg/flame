package bootstrap

import (
	"context"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"iter"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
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
	"github.com/Tangerg/scope/core/chatclient"
	"github.com/Tangerg/scope/tools/content"
)

func TestRemoteShellReattachesToOriginalProcessAndOutput(t *testing.T) {
	workspace := t.TempDir()
	shell := filepath.Join(t.TempDir(), "workspace-shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nprintf 'distribution shell\\n'\nexec /bin/sh \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "origin.txt"), []byte("server workspace\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var selected atomic.Pointer[chat.ToolCall]
	observed := make(chan chat.ToolResult, 4)
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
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
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
	})}
	cfg := testRuntimeConfig(t)
	cfg.distribution.Shell = shell
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	host, api := buildProtocolRuntime(t, cfg, cfg.stores.DataDirectory)
	if err := cfg.stores.ApprovalModes.SetDefaultMode(t.Context(), approval.ModeYolo); err != nil {
		t.Fatal(err)
	}
	discovery, err := api.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	const token = "remote-shell-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(),
		Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo, Authentication: mustLocalToken(t, token),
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
		return protocol.CommandOptions{IdempotencyKey: key, IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace}
	}
	first := connect()
	defer first.Close()
	session, err := first.CreateSession(ctx, protocol.CreateSessionRequest{
		Title: "Remote shell", Workspace: &protocol.WorkspaceRef{Path: workspace},
	}, options("remote-shell-session"))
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
	call := func(client *runtimeclient.Client, key, name, arguments string) string {
		t.Helper()
		selected.Store(&chat.ToolCall{ID: key, Name: name, Arguments: arguments})
		ack, events, err := client.StartRun(ctx, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: key}},
		}, options(key))
		if err != nil {
			t.Fatal(err)
		}
		for _, err := range events {
			if err != nil {
				t.Fatal(err)
			}
		}
		run, err := client.GetRun(ctx, protocol.GetRunRequest{RunID: ack.RunID}, protocol.CallOptions{})
		if err != nil || run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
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
	ref := protocol.SessionShellRequest{SessionID: session.ID, ShellID: launched.ShellID}
	const initial = "origin=server workspace\n"
	ack, pages, err := first.SubscribeSessionShell(ctx, protocol.ReadSessionShellRequest{SessionShellRequest: ref}, protocol.SubscriptionOptions{})
	if err != nil || ack == nil || *ack != ref {
		t.Fatalf("could not follow the live handle: %+v %v", ack, err)
	}
	var log string
	for page, err := range pages {
		data, decodeErr := base64.StdEncoding.DecodeString(page.Base64)
		if err != nil || decodeErr != nil || page.Exit != nil || page.Offset != int64(len(log)) {
			t.Fatalf("streaming live log after %q: %+v %v %v", log, page, err, decodeErr)
		}
		log += string(data)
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
	active, err := second.ListSessionShells(ctx, protocol.GetSessionRequest{SessionID: session.ID}, protocol.CallOptions{})
	if err != nil || len(active.Data) != 1 || active.Data[0].ID != ref.ShellID || active.Data[0].Exit != nil ||
		!strings.Contains(active.Data[0].Command, "origin.txt") {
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
	info, err := second.ReadWorkspaceFile(ctx, protocol.ReadFileRequest{
		Workspace: protocol.WorkspaceRef{Path: active.Data[0].Directory}, Path: "origin.txt",
	}, protocol.CallOptions{})
	if err != nil || info.Content != "server workspace\n" {
		t.Fatalf("workspace reader diverged from the shell's directory: %+v %v", info, err)
	}
	other, err := second.CreateSession(ctx, protocol.CreateSessionRequest{
		Title: "Another Session", Workspace: &protocol.WorkspaceRef{Path: workspace},
	}, options("other-shell-session"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.SubscribeSessionShell(ctx, protocol.ReadSessionShellRequest{
		SessionShellRequest: protocol.SessionShellRequest{SessionID: other.ID, ShellID: ref.ShellID},
	}, protocol.SubscriptionOptions{}); !errors.Is(err, protocol.ErrShellNotFound) {
		t.Fatalf("another Session could observe the original handle: %v", err)
	}
	if err := second.ReleaseSessionShell(ctx, ref, protocol.CallOptions{}); !errors.Is(err, protocol.ErrSessionBusy) {
		t.Fatalf("release before exit = %v", err)
	}
	if result := host.Endpoint().Invoke(ctx, delivery.Name("sessions.shells.stop"), ref, options("unowned-shell-key").Metadata()); !errors.Is(result.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("shell stop admitted a key the Shell does not own: %v", result.Failure)
	}
	resume := protocol.ReadSessionShellRequest{SessionShellRequest: ref, Offset: int64(len(log))}
	beyond := resume
	beyond.Offset++
	if _, _, err := second.SubscribeSessionShell(ctx, beyond, protocol.SubscriptionOptions{}); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("subscribing beyond the live end = %v", err)
	}
	_, resumed, err := second.SubscribeSessionShell(ctx, resume, protocol.SubscriptionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(resumed)
	defer stop()
	if page, err, ok := next(); !ok || err != nil || page.Exit != nil || page.Offset != resume.Offset || page.NextOffset != resume.Offset || page.Base64 != "" {
		t.Fatalf("first page after reconnect = %+v %v", page, err)
	}
	prefixLength := int64(len(log) - len(initial))
	const follow = "follow-watcher"
	selected.Store(&chat.ToolCall{ID: follow, Name: "read_shell_output",
		Arguments: `{"shell_id":"` + ref.ShellID + `","offset":` + strconv.FormatInt(prefixLength, 10) + `,"wait":true}`})
	_, watcher, err := second.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: follow}},
	}, options(follow))
	if err != nil {
		t.Fatal(err)
	}
	const tail = initial + "advanced\n"
	var streamed string
	for event, err := range watcher {
		if err != nil {
			t.Fatalf("following the retained command after %q: %v", streamed, err)
		}
		if delta := event.Event.Delta; delta != nil && delta.Type == protocol.DeltaToolOutput {
			streamed += delta.Text
			switch streamed {
			case initial:
				advance := exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'continue\\n' > advance")
				advance.Dir = workspace
				if err := advance.Run(); err != nil {
					t.Fatal(err)
				}
			case tail:
				page, err, ok := next()
				if !ok || err != nil || page.Exit != nil || page.Offset != resume.Offset ||
					page.Base64 != base64.StdEncoding.EncodeToString([]byte("advanced\n")) {
					t.Fatalf("missing live output alongside model observation: %+v %v", page, err)
				}
				if err := second.StopSessionShell(ctx, ref, protocol.CallOptions{}); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatalf("wrong watcher output at offset %d: %q", prefixLength, streamed)
			}
		}
	}
	if streamed != tail || !strings.Contains(toolOutput(follow), "advanced") {
		t.Fatalf("waiting for the watcher did not stream its output: %q", streamed)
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
	if page, err, ok := next(); !ok || err != nil || page.Exit == nil || !page.Exit.Killed || page.Offset != int64(len(want)) || page.Base64 != "" {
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
	_, replay, err := second.SubscribeSessionShell(ctx, protocol.ReadSessionShellRequest{SessionShellRequest: ref, Offset: prefixLength}, protocol.SubscriptionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	last, closeReplay := iter.Pull2(replay)
	defer closeReplay()
	page, err, ok := last()
	if !ok || err != nil || page.ShellID != ref.ShellID || page.Exit == nil || !page.Exit.Killed ||
		page.Base64 != base64.StdEncoding.EncodeToString([]byte(want[prefixLength:])) ||
		page.Offset != prefixLength || page.NextOffset != int64(len(want)) || page.HasMore || page.Dropped {
		t.Fatalf("original terminal log page = %+v, %v", page, err)
	}
	if err := second.ReleaseSessionShell(ctx, ref, protocol.CallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.SubscribeSessionShell(ctx, protocol.ReadSessionShellRequest{SessionShellRequest: ref}, protocol.SubscriptionOptions{}); !errors.Is(err, protocol.ErrShellNotFound) {
		t.Fatalf("the released log remained attached: %v", err)
	}
	if output, err := exec.CommandContext(ctx, "mkfifo", filepath.Join(workspace, "foreground-release")).CombinedOutput(); err != nil {
		t.Fatalf("create foreground gate: %s %v", output, err)
	}
	const foreground = "foreground-shell"
	selected.Store(&chat.ToolCall{ID: foreground, Name: "shell", Arguments: `{"command":"printf 'before\\n\\344\\270' >&2; read -r line < foreground-release; printf '\\255文 foreground result\\n'","description":"Read one line in the foreground","auto_background_after_seconds":20}`})
	_, events, err := second.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: foreground}},
	}, options(foreground))
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "distribution shell\nbefore\n"
	const complete = prefix + "中文 foreground result\n"
	var preview, itemID string
	for event, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		delta := event.Event.Delta
		if delta == nil || delta.Type != protocol.DeltaToolOutput {
			continue
		}
		if itemID == "" {
			itemID = event.Event.ItemID
		}
		if itemID == "" || event.Event.ItemID != itemID {
			t.Fatalf("shell output changed items from %q to %q", itemID, event.Event.ItemID)
		}
		preview += delta.Text
		if !strings.HasPrefix(complete, preview) {
			t.Fatalf("unexpected streamed bytes: %q", preview)
		}
		if preview != prefix {
			continue
		}
		retained, err := second.ListSessionShells(ctx, protocol.GetSessionRequest{SessionID: session.ID}, protocol.CallOptions{})
		if err != nil || len(retained.Data) != 0 {
			t.Fatalf("foreground shell was published before transferring its output: %+v %v", retained, err)
		}
		unblock := exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'continue\\n' > foreground-release")
		unblock.Dir = workspace
		if err := unblock.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if preview != complete {
		t.Fatalf("foreground output stream = %q, want %q", preview, complete)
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
