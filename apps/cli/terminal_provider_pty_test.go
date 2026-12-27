package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestInteractiveFirstPromptConnectsItsProvider(t *testing.T) {
	requirePTY(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch key := r.Header.Get("Authorization"); {
		case key == "Bearer unanswered-key":
			// The server only notices that the client has left once the body is read.
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		case key != "Bearer accepted-key":
			http.Error(w, `{"error":{"message":"invalid key"}}`, http.StatusUnauthorized)
		case r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"deepseek-flash","object":"model"}]}`)
		default:
			runtimefixture.ServeInteractiveModel(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	workspace := t.TempDir()
	runtime := hostedTestRuntime{workspace: workspace, remote: runtimefixture.StartService(t, workspace,
		terminalTestEnvironment(t, map[string]string{"FLAME_PROVIDER": "deepseek", "FLAME_MODEL": "deepseek-flash"})).RemoteConfig}
	connection := observePTYRuntime(t, runtime.remote)
	terminal := startTerminalPTY(t, runtime, ptytest.Size{Cols: 100, Rows: 32}, nil)
	waitForVisibleTerminalText(t, terminal, "deepseek is not connected")

	writeTerminalInput(t, terminal, "run after cancellation")
	draft := waitForVisibleTerminalText(t, terminal, "run after cancellation", "Connect a provider")
	clickTerminalLabel(t, terminal, draft, "Connect a provider")
	waitForVisibleTerminalText(t, terminal, "Model providers", "the current model needs it")
	writeTerminalInput(t, terminal, "\x1b[27u")
	waitForVisibleTerminalText(t, terminal, "run after cancellation", "Connect a provider")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Model providers", "the current model needs it")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "Connect deepseek", "enter connect")
	writeTerminalInput(t, terminal, "unanswered-key\t"+upstream.URL+"\r")
	waitForVisibleTerminalText(t, terminal, "testing the connection to deepseek")

	// The next test is about the new key, whatever becomes of the one before.
	writeTerminalInput(t, terminal, "\x1b[Z\x15refused-key\r")
	waitForVisibleTerminalText(t, terminal, "deepseek rejected the API key", "enter connect")
	catalog, err := connection.ListModels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if provider, known := catalog.Provider("deepseek"); !known || provider.Configured || provider.Credential.Configured {
		t.Fatalf("a refused key was saved: %+v", provider)
	}

	writeTerminalInput(t, terminal, "accepted-key\r")
	waitForVisibleTerminalText(t, terminal, "deepseek is connected", "run after cancellation", "deepseek/deepseek-flash")
	writeTerminalInput(t, terminal, "\r")
	waitForVisibleTerminalText(t, terminal, "input received")

	if err := terminal.Resize(ptytest.Size{Cols: 80, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, terminal, "/providers\r")
	providers := waitForVisibleTerminalText(t, terminal, "Model providers", "❯ ● deepseek", "alt+d remove", "alt+t test")
	x, y := terminalLabelCell(t, providers, "❯ ● deepseek")
	writeTerminalInput(t, terminal, fmt.Sprintf("\x1b[<65;%d;%dM", x, y))
	scrolled := waitForVisibleTerminalText(t, terminal, "Model providers", "2–", "esc close")
	if visible := strings.Join(scrolled.Rows(), "\n"); strings.Contains(visible, "alt+d remove") || strings.Contains(visible, "alt+t test") {
		t.Fatalf("actions for an offscreen provider are still offered:\n%s", visible)
	}
	// Alt+D must leave the search field active until its target is visible.
	writeTerminalInput(t, terminal, "\x1b[100;3udeepseek")
	waitForVisibleTerminalText(t, terminal, "❯ deepseek", "❯ ● deepseek", "alt+d remove")
	writeTerminalInput(t, terminal, "\x1b[100;3u")
	waitForVisibleTerminalText(t, terminal, "Remove the connection to deepseek?")
	writeTerminalInput(t, terminal, "\x1b[27u")
	waitForVisibleTerminalText(t, terminal, "Model providers", "❯ ● deepseek", "alt+t test")
	writeTerminalInput(t, terminal, "\x1b[116;3u")
	waitForVisibleTerminalText(t, terminal, "deepseek is reachable")
	quitInteractiveSession(t, terminal)
}
