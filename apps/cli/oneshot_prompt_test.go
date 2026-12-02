package main

import (
	"bytes"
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
	endpoint := runtimefixture.StartService(t, t.TempDir(), environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+endpoint)
	binary := buildProductionBinary(t)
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
			Kind conversation.BlockKind `json:"kind"`
			Text string                 `json:"text"`
		} `json:"transcript"`
	}](t, runTestBinary(t, binary, environment, "sessions", "show", result.SessionID, "--json"), "saved transcript")
	var userText []string
	for _, item := range snapshot.Transcript {
		if item.Kind == conversation.BlockUser {
			userText = append(userText, item.Text)
		}
	}
	attached := "--- attached file: \"source.txt\" ---\n" + piped + "\n--- end attached file ---"
	want := []string{argument + "\n\n" + piped, attached, mixedText + "\n\n" + attached}
	if !slices.Equal(userText, want) {
		t.Fatalf("saved user messages = %q; want %q", userText, want)
	}
}
