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
	writeTerminalInput(t, session, "\x1b[13;1:2u\x15\x19\x19")
	waitForVisibleTerminalText(t, session, "brief.md is already attached", "see @brief.md")
	writeTerminalInput(t, session, "note")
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
	writeTerminalInput(t, session, "draft\x1b[27;1:1u")
	waitForVisibleTerminalText(t, session, "press Esc again to stash", "❯ draft")
	writeTerminalInput(t, session, "\x1b[27;1:2u kept")
	afterRepeat := waitForVisibleTerminalText(t, session, "kept")
	if !strings.Contains(strings.Join(afterRepeat.Rows(), "\n"), "❯ draft kept") {
		t.Fatal("held Esc stashed the draft")
	}
	writeTerminalInput(t, session, "\x15")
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
	waitForVisibleTerminalText(t, session, "match 2/2", "ANCHOR second")
	env := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.endpoint)
	runTestBinary(t, binary, env, "run", "--session", id, "ANCHOR third")
	waitForVisibleTerminalText(t, session, "3 matches for", "ANCHOR second")
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "match 3/3", "ANCHOR third")
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "match 1/3", "ANCHOR first")
	quitInteractiveSession(t, session)
}

func TestInteractiveCommandAliasesAndDashboardEditingScopes(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	hosted := startModelRuntime(t, runtimefixture.ServeInteractiveModel)
	config := filepath.Join(t.TempDir(), "keys.yaml")
	if err := os.WriteFile(config, []byte("keys:\n  new-session: ['ctrl+l']\n  stash-prompt: ['q']\n  search: ['f4']\n"), 0600); err != nil {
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
	writeTerminalInput(t, session, "preq\x1b[47;5uEND")
	waitForVisibleTerminalText(t, session, "preqEND", "+ New Agent")
	writeTerminalInput(t, session, "\x15private draft")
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

func TestInteractiveTypingAndActionsFollowTheVisibleTarget(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	hosted := startModelRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.endpoint)
	full := ptytest.Size{Cols: 112, Rows: 28}
	s := startTerminalPTY(t, standaloneBinary(t), hosted, full, nil, "--notifications=false")
	resize := func(size ptytest.Size) {
		t.Helper()
		if err := s.Resize(size); err != nil {
			t.Fatal(err)
		}
	}
	waitForVisibleTerminalText(t, s, "Ask flame", "enter send")
	writeTerminalInput(t, s, "one local turn\r")
	waitForVisibleTerminalText(t, s, "input received", "complete", "tab read")
	writeTerminalInput(t, s, "\x1b[9;5u")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "tab prompt")
	writeTerminalInput(t, s, "\x1b[57400;1u2KPAD")
	waitForVisibleTerminalText(t, s, "❯ 12KPAD", "enter send")
	writeTerminalInput(t, s, "\x15")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "\x10")
	waitForVisibleTerminalText(t, s, "Commands", "search commands")
	writeTerminalInput(t, s, "ren")
	waitForVisibleTerminalText(t, s, "/rename", "ren")
	resize(ptytest.Size{Cols: 94, Rows: 4})
	writeTerminalInput(t, s, "ame")
	waitForVisibleTerminalText(t, s, "rename")
	writeTerminalInput(t, s, "\rZ9")
	waitForVisibleTerminalText(t, s, "renameZ9")
	resize(full)
	waitForVisibleTerminalText(t, s, "Commands", "renameZ9", "No matches")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Ask flame", "enter send")
	writeTerminalInput(t, s, "/timeline\r")
	waitForVisibleTerminalText(t, s, "Current session timeline", "Run 1 of 1", "alt+f fork")
	writeTerminalInput(t, s, "\x1b[102;3:2uRun")
	waitForVisibleTerminalText(t, s, "Current session timeline", "1/1")
	resize(ptytest.Size{Cols: 94, Rows: 5})
	writeTerminalInput(t, s, " 1")
	screen := waitForVisibleTerminalText(t, s, "Run 1", "alt+f fork")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "Run 1 of 1") {
		t.Fatal("timeline row still visible")
	}
	writeTerminalInput(t, s, "\x1b[102;3:1uX")
	waitForVisibleTerminalText(t, s, "Run 1X")
	resize(full)
	waitForVisibleTerminalText(t, s, "Current session timeline", "Run 1X", "No matches")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Ask flame", "enter send")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("unexpected fork, sessions %d, error %v", len(page.Items), err)
	}
	resize(ptytest.Size{Cols: 82, Rows: 26})
	writeTerminalInput(t, s, "\x1c")
	waitForVisibleTerminalText(t, s, "Agent Dashboard", "1 idle")
	writeTerminalInput(t, s, "?")
	waitForVisibleTerminalText(t, s, "Agent shortcuts", "hide help")
	writeTerminalInput(t, s, "\r?")
	waitForVisibleTerminalText(t, s, "Agent Dashboard", "enter open")
	quitInteractiveSession(t, s)
}

func TestInteractiveCompletionAndRepeatFollowEffectiveBindings(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	root := t.TempDir()
	config := filepath.Join(root, "keys.yaml")
	captured := filepath.Join(root, "captured.txt")
	bindings := "keys:\n  command-palette: ['tab', 'f5 f6']\n  stash-prompt: ['f5']\n  send: ['f4']\n  newline: ['enter', 'alt+enter']\n"
	for name, body := range map[string]string{config: bindings, filepath.Join(root, "brief.md"): "file contents"} {
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	hosted := startModelRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, standaloneBinary(t), hosted, ptytest.Size{Cols: 120, Rows: 31}, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8",
		"FLAME_EDITOR": "sh -c 'cp \"$1\" \"$FLAME_TEST_EDITOR_INPUT\"' sh", "FLAME_TEST_EDITOR_INPUT": captured,
	}, "--cwd", root, "--config", config, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "see @bri")
	screen := waitForVisibleTerminalText(t, session, "@brief.md", "f4 attach")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "tab attach") {
		t.Fatal("completion advertised a shortcut claimed by the palette")
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "see @bri", "f4 attach")
	writeTerminalInput(t, session, "\x1b[15~")
	waitForVisibleTerminalText(t, session, "f5 → f6 command-palette")
	settled := waitForVisibleTerminalText(t, session, "stashed prompt", "Ask flame")
	if strings.Contains(strings.Join(settled.Rows(), "\n"), "f5 → f6") {
		t.Fatal("stale key sequence after delayed action")
	}
	writeTerminalInput(t, session, "First\x1b[13;1:1u\x1b[13;1:2uSecond\x1b[13;3:1u\x1b[13;3:2uThird")
	waitForVisibleTerminalText(t, session, "First", "Second", "Third")
	writeTerminalInput(t, session, "\x05")
	waitForVisibleTerminalText(t, session, "updated prompt from external editor")
	contents, err := os.ReadFile(captured)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "First\n\nSecond\n\nThird" {
		t.Fatalf("repeated newline changed with its binding: %q", contents)
	}
	quitInteractiveSession(t, session)
}
