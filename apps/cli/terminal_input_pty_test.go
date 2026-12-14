package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestInteractiveStructuredPromptSurvivesEdits(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	local := t.TempDir()
	const contents = "structured attachment evidence"
	if err := os.WriteFile(filepath.Join(local, "brief.md"), []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	hosted := startModelRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.endpoint)
	large := ptytest.Size{Cols: 96, Rows: 24}
	binary := standaloneBinary(t)
	env := append(terminalTestEnvironment(t, map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8"}), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.endpoint)
	open := func(flag, value string) *ptytest.Session {
		t.Helper()
		return launchTerminalPTY(t, binary, large, env, flag, value, "--cwd", local, "--notifications=false")
	}
	session := open("--workspace", hosted.workspace)
	waitForVisibleTerminalText(t, session, "Ask flame", "enter send")
	writeTerminalInput(t, session, "see @br")
	waitForVisibleTerminalText(t, session, "tab attach", "@brief.md")
	if err := session.Resize(ptytest.Size{Cols: 81, Rows: 3}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "i")
	waitForVisibleTerminalText(t, session, "see @bri")
	writeTerminalInput(t, session, "\tx")
	waitForVisibleTerminalText(t, session, "see @brix")
	if err := session.Resize(large); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "enter send", "see @brix")
	writeTerminalInput(t, session, "\x1b[D")
	waitForVisibleTerminalText(t, session, "tab attach", "@brief.md")
	writeTerminalInput(t, session, "\x1b[13;1:1u")
	waitForVisibleTerminalText(t, session, "attached brief.md", "see @brief.md")
	writeTerminalInput(t, session, "\x1b[13;1:2unote")
	waitForVisibleTerminalText(t, session, "see @brief.md note")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "stashed prompt", "Ask flame")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "restored stashed prompt", "see @brief.md note")
	writeTerminalInput(t, session, "\x1f!\x15")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x19")
	waitForVisibleTerminalText(t, session, "see @brief.md note!")
	id := readPTYSession(t, connection).Session.ID
	quitInteractiveSession(t, session)
	session = open("--session", id)
	waitForVisibleTerminalText(t, session, "see @brief.md note!", "enter send")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "complete", "enter send")
	var messages []string
	for _, block := range readPTYSession(t, connection).Transcript {
		if block.Kind == conversation.BlockUser {
			messages = append(messages, block.Text)
		}
	}
	if len(messages) != 1 || !strings.Contains(messages[0], "see note!") || strings.Count(messages[0], contents) != 1 {
		t.Fatalf("Runtime received %q", messages)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveRepeatCannotConfirmQuitOrCancelRun(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	provider, dispatched := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	connection := observePTYRuntime(t, hosted.endpoint)
	session := startTerminalPTY(t, standaloneBinary(t), hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x1b[113;5:1u")
	waitForVisibleTerminalText(t, session, "repeat ctrl+q")
	writeTerminalInput(t, session, "\x1b[113;5:2uhold this request\r")
	select {
	case <-dispatched:
	case <-time.After(15 * time.Second):
		t.Fatal("request never reached the model")
	}
	writeTerminalInput(t, session, "follow-up")
	waitForVisibleTerminalText(t, session, "follow-up")
	writeTerminalInput(t, session, "\x1b[99;5:1u")
	waitForVisibleTerminalText(t, session, "draft cleared", "to cancel")
	writeTerminalInput(t, session, "\x1b[99;5:2ucontinued draft")
	waitForVisibleTerminalText(t, session, "continued draft", "enter queue")
	if _, active := readPTYSession(t, connection).ActiveRun(); !active {
		t.Fatal("held clear key canceled the run")
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveSearchFollowsOccurrenceOnSessionRefresh(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	hosted := startModelRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.endpoint)
	binary := standaloneBinary(t)
	session := startTerminalPTY(t, binary, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x1b[200~ANCHOR first\n"+strings.Repeat("padding row\n", 44)+"ANCHOR second\x1b[201~")
	waitForVisibleTerminalText(t, session, "ANCHOR second")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "complete", "enter send")
	id := readPTYSession(t, connection).Session.ID
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the live transcript")
	writeTerminalInput(t, session, "obsolete")
	waitForVisibleTerminalText(t, session, "obsolete")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Ask flame", "enter send")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the live transcript")
	writeTerminalInput(t, session, "\x1fANCHOR\r")
	waitForVisibleTerminalText(t, session, "2 matches for", "ANCHOR first")
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "ANCHOR second")
	env := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.endpoint)
	runTestBinary(t, binary, env, "run", "--session", id, "ANCHOR third")
	waitForVisibleTerminalText(t, session, "3 matches for", "ANCHOR second")
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "ANCHOR third")
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "ANCHOR first")
	quitInteractiveSession(t, session)
}

func TestInteractiveCommandAliasesAndDashboardEditingScopes(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	hosted := startModelRuntime(t, runtimefixture.ServeInteractiveModel)
	config := filepath.Join(t.TempDir(), "keys.yaml")
	if err := os.WriteFile(config, []byte("keys:\n  new-session: ['ctrl+l']\n"), 0600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, standaloneBinary(t), hosted, ptytest.Size{Cols: 120, Rows: 32}, nil, "--config", config)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/permissions")
	waitForVisibleTerminalText(t, session, "/approval", "enter run")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "enter send")
	writeTerminalInput(t, session, "\x15")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x10")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "permissions")
	waitForVisibleTerminalText(t, session, "permissions", "/approval")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Ask flame", "enter send")
	writeTerminalInput(t, session, "\x1c")
	screen := waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle", "ctrl+l new")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "ctrl+l workspace") {
		t.Fatal("shadowed workspace shortcut is still advertised")
	}
	writeTerminalInput(t, session, "\x0c")
	waitForVisibleTerminalText(t, session, "Dispatch a new agent")
	writeTerminalInput(t, session, "private draft")
	waitForVisibleTerminalText(t, session, "private draft")
	writeTerminalInput(t, session, "\x15")
	waitForVisibleTerminalText(t, session, "Dispatch a new agent")
	writeTerminalInput(t, session, "\t\t")
	waitForVisibleTerminalText(t, session, "Reply to this agent")
	writeTerminalInput(t, session, "\x19other reply")
	screen = waitForVisibleTerminalText(t, session, "other reply")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "private draft") {
		t.Fatal("kill history crossed agent targets")
	}
	quitInteractiveSession(t, session)
}
