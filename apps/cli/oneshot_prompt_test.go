package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestOneShotRunRecordsExactArgumentsAndStdin(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		const chunk = `{"id":"chatcmpl_text","object":"chat.completion.chunk","model":"deepseek-chat","choices":[{"index":0,"delta":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`
		_, _ = io.WriteString(w, "data: "+chunk+"\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(provider.Close)
	environment := terminalTestEnvironment(t, map[string]string{
		"FLAME_PROVIDER": "deepseek", "FLAME_MODEL": "deepseek-chat",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": provider.URL,
	})
	remote := runtimefixture.StartService(t, t.TempDir(), environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
	binary := standaloneBinary(t)
	const argument = "  Review this block.  "
	const piped = "    first()\n    second()\n\n"
	command := exec.CommandContext(t.Context(), binary, "run", "--json", argument)
	command.Env = environment
	var out bytes.Buffer
	command.Stdout = &out
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	notices, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	// Input that is late is still input, so the run waits for it and says so.
	diagnostics := bufio.NewReader(notices)
	notice, err := diagnostics.ReadString('\n')
	if err != nil || !strings.Contains(notice, "waiting for the end of the piped input") {
		t.Errorf("run with late input said %q, %v", notice, err)
	}
	if _, err := io.WriteString(input, piped); err != nil {
		t.Fatal(err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	rest, readErr := io.ReadAll(diagnostics)
	if err := errors.Join(readErr, command.Wait()); err != nil {
		t.Fatalf("run with piped input: %v\n%s", err, rest)
	}
	result := decodeCommandJSON[struct {
		SessionID string `json:"sessionId"`
	}](t, out.Bytes(), "run result")
	local := t.TempDir()
	const filename = "source.txt"
	if err := os.WriteFile(filepath.Join(local, filename), []byte(piped), 0o600); err != nil {
		t.Fatal(err)
	}
	runTestBinary(t, binary, environment, "-C", local, "run", "--session", result.SessionID, "--file", filename)
	const mixedText = "  review this file  "
	runTestBinary(t, binary, environment, "-C", local, "run", "--session", result.SessionID, "--file", filename, mixedText)
	snapshot := decodeCommandJSON[struct {
		Transcript []struct {
			Kind        conversation.BlockKind `json:"kind"`
			Text        string                 `json:"text"`
			Attachments []struct {
				Name string `json:"name"`
				Size int64  `json:"size"`
			} `json:"attachments"`
		} `json:"transcript"`
	}](t, runTestBinary(t, binary, environment, "sessions", "show", result.SessionID, "--json"), "saved transcript")
	var userText []string
	for _, item := range snapshot.Transcript {
		if item.Kind == conversation.BlockUser {
			if len(userText) == 0 {
				if len(item.Attachments) != 0 {
					t.Fatalf("stdin became a file: %v", item)
				}
			} else if len(item.Attachments) != 1 || item.Attachments[0].Name != filename || item.Attachments[0].Size != int64(len(piped)) {
				t.Fatalf("missing file metadata: %v", item)
			}
			userText = append(userText, item.Text)
		}
	}
	requireStoredAttachments(t, remote.RemoteConfig, result.SessionID, piped, piped)
	want := []string{argument + "\n\n" + piped, "", mixedText}
	if !slices.Equal(userText, want) {
		t.Fatalf("saved user messages = %q; want %q", userText, want)
	}
}

func TestOneShotRunKeepsItsResultWhenItsRecordRemains(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeInteractiveModel))
	t.Cleanup(provider.Close)
	hosted := startTestRuntime(t, provider.URL)
	target, err := url.Parse(hosted.remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	forward := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
	// The folder of the recorded commands is moved away while the start is on its way.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Method") == "runs.start" {
			folders, err := filepath.Glob(filepath.Join(home, "cli", "targets", "*", "*", "commands"))
			if err != nil || len(folders) != 1 {
				t.Errorf("folders of recorded commands = %q, %v", folders, err)
			} else if err := os.Rename(folders[0], folders[0]+".moved"); err != nil {
				t.Error(err)
			}
		}
		forward.ServeHTTP(w, request)
	}))
	t.Cleanup(proxy.Close)
	command := exec.CommandContext(t.Context(), standaloneBinary(t), "run", "--json", "answer")
	command.Dir = hosted.workspace
	command.Env = append(terminalTestEnvironment(t, map[string]string{"FLAME_HOME": home}), "FLAME_CLI_RUNTIME_ENDPOINT="+proxy.URL, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	var warnings bytes.Buffer
	command.Stderr = &warnings
	output, err := command.Output()
	if err != nil {
		t.Fatalf("a run that completed ended with %v\n%s", err, warnings.String())
	}
	result := decodeCommandJSON[struct {
		Status string `json:"status"`
		Text   string `json:"text"`
	}](t, output, "run result")
	if result.Status != string(protocol.RunStatusFinished) || result.Text != "input received" ||
		strings.Count(warnings.String(), "record could not be removed") != 1 {
		t.Fatalf("run result = %+v, warnings = %q", result, warnings.String())
	}
}

func TestScriptLearnsWhyACommandFailed(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(provider.Close)
	hosted := startTestRuntime(t, provider.URL)
	environment := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	misspelled := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(misspelled, []byte("ui:\nkeys:\n  sesions: [ctrl+r]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, script := range []struct {
		variable  string
		arguments []string
		reason    string
	}{
		{"", []string{"--workspace", ".", "run", "inspect"}, "the API key was rejected"},
		{"", []string{"--workspace", "missing", "run", "inspect"}, "missing: the folder does not exist"},
		{"", []string{"--config", misspelled, "sessions", "ls"}, misspelled + ": keys.sesions is not a setting"},
		{"", []string{"--transcript-retain", "2", "sessions", "ls"}, "--transcript-retain must be between 4 and 500"},
		{"FLAME_CLI_UI_MOUSE=maybe", []string{"sessions", "ls"}, "FLAME_CLI_UI_MOUSE must be true or false"},
		{"FLAME_RUNTIME_TOKEN=wrong", []string{"sessions", "ls"}, "did not accept the token in FLAME_RUNTIME_TOKEN"},
		{"", []string{"sessions", "show"}, "usage: flame sessions show <session-id>"},
		{"", []string{"sessions", "delte", "ses_1"}, `unknown command "delte"`},
	} {
		command := exec.CommandContext(t.Context(), standaloneBinary(t), script.arguments...)
		command.Dir = hosted.workspace
		command.Env = append(environment, script.variable)
		output, err := command.Output()
		exit, failed := errors.AsType[*exec.ExitError](err)
		if !failed || exit.ExitCode() != 1 || strings.Count(string(exit.Stderr), script.reason) != 1 {
			t.Errorf("flame %q = %v, stdout = %q, exit = %+v", script.arguments, err, output, exit)
		}
	}
}

func requireStoredAttachments(t *testing.T, remote runtimeclient.RemoteConfig, id string, want ...string) {
	t.Helper()
	client, err := runtimeclient.Connect(t.Context(), remote)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	view, err := client.GetSessionSnapshot(t.Context(), protocol.GetSessionSnapshotRequest{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, item := range slices.Backward(view.Items.Data) {
		if item.Kind != protocol.ItemUser {
			continue
		}
		for _, part := range item.Body.Blocks {
			if part.Kind != protocol.BlockAttachment {
				continue
			}
			if part.Content == nil {
				t.Fatal("missing attachment reference")
			}
			data, err := client.ReadContent(t.Context(), part.Content.Ref)
			if err != nil || protocol.ContentDigest(data) != part.Content.SHA256 {
				t.Fatalf("saved attachment = %v, %v", part.Content, err)
			}
			files = append(files, string(data))
		}
	}
	if !slices.Equal(files, want) {
		t.Fatalf("received files %q, want %q", files, want)
	}
}
