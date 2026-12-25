package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	rpcclient "github.com/Tangerg/flame/sdk/go/client"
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
	command.Stdin = strings.NewReader(piped)
	var diagnostics bytes.Buffer
	command.Stderr = &diagnostics
	out, err := command.Output()
	if err != nil {
		t.Fatalf("run with piped input: %v\n%s", err, diagnostics.Bytes())
	}
	result := decodeCommandJSON[struct {
		SessionID string `json:"sessionId"`
	}](t, out, "run result")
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
	requireStoredAttachments(t, remote, result.SessionID, piped, piped)
	want := []string{argument + "\n\n" + piped, "", mixedText}
	if !slices.Equal(userText, want) {
		t.Fatalf("saved user messages = %q; want %q", userText, want)
	}
}

func TestScriptLearnsOfAFailedRunAndAMistypedCommand(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(provider.Close)
	hosted := startTestRuntime(t, provider.URL)
	environment := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	for _, script := range []struct {
		arguments []string
		reason    string
	}{
		{[]string{"--workspace", hosted.workspace, "run", "inspect"}, "the API key was rejected"},
		{[]string{"sessions", "delte", "ses_1"}, `unknown command "delte"`},
	} {
		command := exec.CommandContext(t.Context(), standaloneBinary(t), script.arguments...)
		command.Env = environment
		output, err := command.Output()
		exit, failed := errors.AsType[*exec.ExitError](err)
		if !failed || exit.ExitCode() != 1 || strings.Count(string(exit.Stderr), script.reason) != 1 {
			t.Errorf("flame %q = %v, stdout = %q, exit = %+v", script.arguments, err, output, exit)
		}
	}
}

func requireStoredAttachments(t *testing.T, remote rpcclient.RemoteConfig, id string, want ...string) {
	t.Helper()
	client, err := rpcclient.Connect(t.Context(), remote)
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
