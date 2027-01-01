package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"iter"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

type terminalModeCase struct {
	name         string
	args         []string
	environment  map[string]string
	mouse        bool
	keyboardMode bool
}

func TestInteractiveBinaryReturnsTheTerminalIntact(t *testing.T) {
	requirePTY(t)
	hosted := startTestRuntime(t, "http://127.0.0.1:1")

	for _, test := range []terminalModeCase{
		{
			name: "xterm_truecolor", environment: map[string]string{
				"TERM": "xterm-256color", "COLORTERM": "truecolor", "LANG": "en_US.UTF-8",
			},
			mouse: true, keyboardMode: true,
		},
		{
			name: "screen_ascii_without_mouse", args: []string{"--mouse=false", "--notifications=false"},
			environment: map[string]string{
				"TERM": "screen-256color", "COLORTERM": "", "LANG": "C", "LC_ALL": "C",
			},
			mouse: false, keyboardMode: true,
		},
		{
			name: "vscode_wsl_keyboard_guard", environment: map[string]string{
				"TERM": "xterm-256color", "TERM_PROGRAM": "vscode", "WSL_INTEROP": "/run/WSL/1_interop",
			},
			mouse: true, keyboardMode: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) { requireTerminalModeLifecycle(t, hosted, test) })
	}
}

func requireTerminalModeLifecycle(t *testing.T, hosted hostedTestRuntime, test terminalModeCase) {
	t.Helper()
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 80, Rows: 24}, test.environment, test.args...)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x11")
	waitForVisibleTerminalText(t, session, "repeat ctrl+q or ctrl+d to quit")
	writeTerminalInput(t, session, "\x11")
	waitForInteractiveExit(t, session)

	transcript := session.Transcript().Bytes()
	ptytest.RequireContains(t, transcript, "\x1b[?25h")
	ptytest.RequireSymmetricModes(t, transcript,
		ptytest.Mode{Name: "alternate screen", On: "\x1b[?1049h", Off: "\x1b[?1049l"},
		ptytest.Mode{Name: "focus", On: "\x1b[?1004h", Off: "\x1b[?1004l"},
		ptytest.Mode{Name: "bracketed paste", On: "\x1b[?2004h", Off: "\x1b[?2004l"},
	)
	assertOptionalTerminalMode(t, transcript, test.mouse, ptytest.Mode{
		Name: "mouse", On: "\x1b[?1003h\x1b[?1006h", Off: "\x1b[?1006l\x1b[?1003l",
	})
	assertOptionalTerminalMode(t, transcript, test.keyboardMode, ptytest.Mode{
		Name: "keyboard", On: "\x1b[>7u", Off: "\x1b[<u",
	})
}

type submittedInputCase struct {
	name  string
	input string
	want  []string
}

func TestInteractiveBinaryPreservesSubmittedInputSequences(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	size := ptytest.Size{Cols: 100, Rows: 30}

	for _, test := range []submittedInputCase{
		{
			name:  "fast_utf8_input_followed_by_enter",
			input: "contract-tail-你好终\r",
			want:  []string{"contract-tail-你好终"},
		},
		{
			name:  "long_input_burst_preserves_its_unicode_tail",
			input: strings.Repeat("rapid-input-", 64) + "最后字符终\r",
			want:  []string{"最后字符终"},
		},
		{
			name:  "kitty_associated_text_preserves_one_composed_input_event",
			input: "associated-\x1b[120;1;20320:22909u-tail\r",
			want:  []string{"associated-你好-tail"},
		},
		{
			name:  "combining_and_zwj_graphemes_survive_at_the_submission_tail",
			input: "grapheme-tail-e\u0301-👩\u200d💻\r",
			want:  []string{"grapheme-tail-e\u0301-👩\u200d💻"},
		},
		{
			name:  "kitty_shift_enter_inserts_a_newline",
			input: "kitty-first\x1b[13;2u第二行-kitty-tail\r",
			want:  []string{"kitty-first", "第二行-kitty-tail"},
		},
		{
			name:  "legacy_alt_enter_inserts_a_newline",
			input: "legacy-first\x1b\r第二行-legacy-tail\r",
			want:  []string{"legacy-first", "第二行-legacy-tail"},
		},
		{
			name:  "bracketed_paste_and_trailing_enter_stay_separate",
			input: "\x1b[200~pasted-first\npasted-tail-终\x1b[201~\r",
			want:  []string{"pasted-first", "pasted-tail-终"},
		},
		{
			name:  "bracketed_paste_canonicalizes_carriage-return_line_endings",
			input: "\x1b[200~crlf-first\r\ncr-second\rcrlf-tail-终\x1b[201~\r",
			want:  []string{"crlf-first", "cr-second", "crlf-tail-终"},
		},
		{
			name:  "paste_terminator_trailing_character_and_enter_stay_ordered",
			input: "\x1b[200~paste-body\x1b[201~末\r",
			want:  []string{"paste-body末"},
		},
	} {
		t.Run(test.name, func(t *testing.T) { requireSubmittedInputSequence(t, hosted, size, test) })
	}
}

func TestProductionTerminalPreservesTrailingLinesThroughExternalEditor(t *testing.T) {
	requirePTY(t)
	capture := filepath.Join(t.TempDir(), "editor-input.md")
	environment := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "XDG_CONFIG_HOME": t.TempDir(),
		"FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": "http://127.0.0.1:1",
		"FLAME_EDITOR":            `sh -c 'cp "$1" "$FLAME_TEST_EDITOR_INPUT"' sh`,
		"FLAME_TEST_EDITOR_INPUT": capture,
	})
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, environment)
	const original = "  First paragraph.\n\n"
	session := launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 28}, append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token), "--workspace", workspace, "--mouse=false", "--notifications=false", original)
	waitForVisibleTerminalText(t, session, "First paragraph.")
	writeTerminalInput(t, session, "\x05")
	waitForVisibleTerminalText(t, session, "updated prompt from external editor")
	const tail = "Second paragraph."
	writeTerminalInput(t, session, tail+"\x05")
	quitInteractiveSession(t, session)
	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original+tail {
		t.Fatalf("second editor input = %q; want %q", got, original+tail)
	}
}

func TestInteractiveEditorReturnsOrPreservesEachEdit(t *testing.T) {
	hosted := startPTYRuntime(t, nil)
	for _, test := range []struct {
		name   string
		editor string
		notice string
		prompt string
		kept   string
	}{
		{"saved", `sh -c 'printf "new text" > "$1"' sh`, "updated prompt from external editor", "new text", ""},
		{"invalid", `sh -c 'printf "an hour of work \377" > "$1"' sh`, "could not take the draft back", "first thought", "an hour of work \377"},
		{"failed after saving", `sh -c 'printf "an hour of work" > "$1"; exit 2' sh`, "could not edit the draft", "first thought", "an hour of work"},
		{"failed without saving", `sh -c 'exit 2' sh`, "could not edit the draft", "first thought", ""},
		{"missing editor", "flame-no-such-draft-editor", "could not edit the draft", "first thought", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 28}, map[string]string{
				"TERM": "xterm-256color", "TMPDIR": dir, "FLAME_EDITOR": test.editor,
			})
			waitForVisibleTerminalText(t, session, "Ask flame")
			writeTerminalInput(t, session, "first thought\x05")
			waitForVisibleTerminalText(t, session, test.notice, test.prompt)
			if test.kept != "" {
				waitForVisibleTerminalText(t, session, "It is still in")
			}
			quitInteractiveSession(t, session)
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if test.kept == "" {
				if len(files) != 0 {
					t.Fatalf("editor left files behind: %v", files)
				}
				return
			}
			if len(files) != 1 {
				t.Fatalf("wanted one recoverable edit, got %v", files)
			}
			written, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
			if err != nil || string(written) != test.kept {
				t.Fatalf("the edited text was lost: %q, %v", written, err)
			}
		})
	}
}

// A small terminal has less room than the reason of a failure needs.
func TestInteractiveLongFailureLeavesTheComposerUsable(t *testing.T) {
	provider, dispatched := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect this\r")
	select {
	case <-dispatched:
	case <-time.After(30 * time.Second):
		t.Fatal("the request did not reach the provider")
	}
	missing := strings.Repeat("a-folder-that-is-not-there/", 6)
	writeTerminalInput(t, session, "/attach "+missing+"notes.txt\r")
	waitForVisibleTerminalText(t, session, "could not attach", "no such file or directory", "/attach ", "[stop]")
	for _, size := range []ptytest.Size{{Cols: 60, Rows: 9}, {Cols: 24, Rows: 5}, {Cols: 60, Rows: 9}} {
		if err := session.Resize(size); err != nil {
			t.Fatal(err)
		}
		waitForVisibleTerminalText(t, session, "❯", "no such file", "[stop]", "notes.txt")
	}
	writeTerminalInput(t, session, "\x03")
	cleared := waitForVisibleTerminalText(t, session, "Ask flame", "ctrl+c stop")
	if strings.Contains(strings.Join(cleared.Rows(), "\n"), "could not attach") {
		t.Fatal("the cleared command still obscures the run")
	}
	writeTerminalInput(t, session, "\x15follow up")
	waitForVisibleTerminalText(t, session, "❯ follow up")
	quitInteractiveSession(t, session)
}

func TestProductionTerminalRetainsUnsentIndentationAcrossRestart(t *testing.T) {
	requirePTY(t)
	binary := standaloneBinary(t)
	capture := filepath.Join(t.TempDir(), "editor-input.md")
	environment := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "XDG_CONFIG_HOME": t.TempDir(),
		"FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": "http://127.0.0.1:1",
		"FLAME_EDITOR":            `sh -c 'cp "$1" "$FLAME_TEST_EDITOR_INPUT"' sh`,
		"FLAME_TEST_EDITOR_INPUT": capture,
	})
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
	open := func(flags ...string) *ptytest.Session {
		t.Helper()
		return launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 28}, environment, append(flags, "--mouse=false", "--notifications=false")...)
	}
	first := open("--workspace", workspace)
	waitForVisibleTerminalText(t, first, "Flame CLI", "Ask flame")
	const indentation = "    \n  "
	writeTerminalInput(t, first, "\x1b[200~"+indentation+"\x1b[201~\x05")
	waitForVisibleTerminalText(t, first, "updated prompt from external editor")
	quitInteractiveSession(t, first)
	catalog := decodeCommandJSON[struct {
		Items []protocol.Session `json:"items"`
	}](t,
		runTestBinary(t, binary, environment, "sessions", "ls", "--json"), "session catalog")
	if len(catalog.Items) != 1 {
		t.Fatalf("session count = %d; want one", len(catalog.Items))
	}
	reopened := open("--session", catalog.Items[0].ID)
	draft := waitForVisibleTerminalText(t, reopened, "❯", "Balanced", "ctrl+x shortcuts")
	visible := strings.Join(draft.Rows(), "\n")
	if strings.Contains(visible, "enter send") || strings.Contains(visible, "Quick actions") || strings.Contains(visible, "Ask flame") {
		t.Fatalf("the restored indentation is a draft without a message to send:\n%s", visible)
	}
	writeTerminalInput(t, reopened, "\r\x05")
	waitForVisibleTerminalText(t, reopened, "updated prompt from external editor")
	quitInteractiveSession(t, reopened)
	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != indentation {
		t.Fatalf("reopened draft = %q; want %q", got, indentation)
	}
	snapshot := decodeCommandJSON[struct {
		Runs []struct{} `json:"runs"`
	}](t, runTestBinary(t, binary, environment, "sessions", "show", catalog.Items[0].ID, "--json"), "session")
	if len(snapshot.Runs) != 0 {
		t.Fatal("pressing Enter on an indentation-only draft started a run")
	}
}

func requireSubmittedInputSequence(t *testing.T, hosted hostedTestRuntime, size ptytest.Size, test submittedInputCase) {
	t.Helper()
	session := startTerminalPTY(t, hosted, size, nil, "--mouse=false", "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, test.input)
	waitForVisibleTerminalText(t, session, "input received")
	quitInteractiveSession(t, session)
	screen, err := session.Transcript().Screen()
	if err != nil {
		t.Fatalf("decode final screen: %v", err)
	}
	visible := strings.Join(screen.Rows(), "\n")
	for _, token := range test.want {
		if !strings.Contains(visible, token) {
			t.Errorf("submitted screen does not contain %q:\n%s", token, visible)
		}
	}
}

func TestInteractiveBinarySurvivesResizeAndApprovalRoundTrip(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeDelegatedApproval)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--mouse=false", "--notifications=false")

	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, runtimefixture.ChildApprovalProbe+"\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ")
	narrowSize := ptytest.Size{Cols: 70, Rows: 18}
	if err := session.Resize(narrowSize); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "3")
	waitForVisibleTerminalText(t, session, "3. Deny once")
	writeTerminalInput(t, session, "\t123jkz_NARROW_APPROVAL_MARKER")
	narrow := waitForVisibleTerminalText(t, session, "╭─ Approve ", "NARROW_APPROVAL_MARKER")
	requireDecisionSheet(t, narrow, "Approve ")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "tab approval")
	if pending := readPTYSession(t, observePTYRuntime(t, hosted.remote)).Interrupts; len(pending) != 1 {
		t.Fatalf("reading the conversation resolved the pending approval: %+v", pending)
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "NARROW_APPROVAL_MARKER")
	wideSize := ptytest.Size{Cols: 128, Rows: 36}
	if err := session.Resize(wideSize); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "_WIDE_MARKER")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "123jkz_NARROW_APPROVAL_MARKER_WIDE_MARKER")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "child complete", "completed", "$0.")
	snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if len(snapshot.Items.Runs) != 1 || snapshot.Items.Runs[0].Usage.Cost == nil {
		t.Fatalf("missing Run cost in %v", snapshot.Items.Runs)
	}
	cost := snapshot.Items.Runs[0].Usage.Cost
	if amount, ok := new(big.Rat).SetString(cost.Amount); !ok || amount.Sign() <= 0 || cost.Currency != "USD" {
		t.Fatalf("cost = %+v, want a positive USD amount", cost)
	}
	estimate := "USD " + cost.Amount
	for _, test := range []struct{ command, window string }{
		{"/usage 7", "last 7 days"}, {"/usage all", "all time"}, {"/usage", "all time"},
	} {
		writeTerminalInput(t, session, test.command+"\r")
		waitForVisibleTerminalText(t, session, "Runtime usage", test.window, "Current session", "Runtime total", "Estimated cost", "800", "400", estimate)
		writeTerminalInput(t, session, "\x1b")
		waitForVisibleTerminalText(t, session, "Ask flame")
	}
	writeTerminalInput(t, session, "/usage 0\r")
	waitForVisibleTerminalText(t, session, "usage: /usage [days|all]")
	quitInteractiveSession(t, session)
}

func TestInteractiveEscapeKeepsTheRunAndFollowUp(t *testing.T) {
	requirePTY(t)
	provider, dispatched := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 88, Rows: 22}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "start a long run\r")
	select {
	case <-dispatched:
	case <-time.After(30 * time.Second):
		t.Fatal("the initial request did not reach the provider")
	}
	writeTerminalInput(t, session, "keep this draft\x1b")
	waitForVisibleTerminalText(t, session, "use ctrl+c to clear draft, repeat to stop", "keep this draft", "enter queue")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "1 queued", "keep this draft")
	writeTerminalInput(t, session, "\x1b[A")
	waitForVisibleTerminalText(t, session, "enter edit")
	writeTerminalInput(t, session, "e")
	waitForVisibleTerminalText(t, session, "enter save", "keep this draft")
	if _, ok := readPTYSession(t, connection).ActiveRun(); !ok {
		t.Fatal("reading the queued follow-up canceled the active run")
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveClearHintExpiresWithTheRun(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 32, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "review this change\r")
	waitForVisibleTerminalText(t, s, "Inspecting", "writing", "ctrl+c stop")
	writeTerminalInput(t, s, "keep this draft\x1b[27u")
	waitForVisibleTerminalText(t, s, "keep this draft", "ctrl+c clears", "[stop]")
	writeTerminalInput(t, s, "\x03")
	waitForVisibleTerminalText(t, s, "draft cleared", "writing", "ctrl+c stop")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "repeat ctrl+c to stop", "Ask flame")
	close(resume)
	finished := waitForVisibleTerminalText(t, s, "Inspecting the changes", "completed")
	if strings.Contains(strings.Join(finished.Rows(), "\n"), "to stop") {
		t.Fatal("the composer still offered to cancel a completed Run")
	}
	writeTerminalInput(t, s, "\x1b[A")
	waitForVisibleTerminalText(t, s, "keep this draft", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveQueueClickAndStopKeepTheDraft(t *testing.T) {
	requirePTY(t)
	provider, dispatched := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect this\r")
	select {
	case <-dispatched:
	case <-time.After(30 * time.Second):
		t.Fatal("the initial request did not reach the provider")
	}
	waitForVisibleTerminalText(t, session, "ctrl+c stop")
	writeTerminalInput(t, session, "review later\r")
	waitForVisibleTerminalText(t, session, "1 queued", "Ask flame")
	writeTerminalInput(t, session, "unfinished text")
	screen := waitForVisibleTerminalText(t, session, "review later", "unfinished text")
	clickTerminalLabel(t, session, screen, "review later")
	waitForVisibleTerminalText(t, session, "Editing queued prompt", "review later")
	writeTerminalInput(t, session, " today\r")
	waitForVisibleTerminalText(t, session, "Queue · 1", "review later today")
	writeTerminalInput(t, session, "x")
	screen = waitForVisibleTerminalText(t, session, "[stop]", "❯ unfinished text", "enter queue")
	clickTerminalLabel(t, session, screen, "[stop]")
	canceled := waitForVisibleTerminalText(t, session, "Canceled", "❯ unfinished text")
	if strings.Contains(strings.Join(canceled.Rows(), "\n"), "[stop]") {
		t.Fatal("canceled run still offered a stop button")
	}
	waitForVisibleTerminalText(t, session, "Canceled", "❯ unfinished text", "enter send")
	snapshot := readPTYSession(t, connection)
	requireSingleCanceledRun(t, snapshot.Items.Runs)
	quitInteractiveSession(t, session)
}

func requireSingleCanceledRun(t *testing.T, runs []protocol.Run) {
	t.Helper()
	if len(runs) != 1 || runs[0].Status != protocol.RunStatusFinished ||
		runs[0].Outcome.Kind != runoutcome.Canceled || runs[0].Outcome.LossReason != "" {
		t.Fatalf("runs = %+v, want only the canceled one", runs)
	}
}

func TestInteractiveQueueEditsAreIsolatedFromOtherPromptsAndTheActiveRun(t *testing.T) {
	requirePTY(t)
	provider, dispatched := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	connection := observePTYRuntime(t, hosted.remote)
	config := filepath.Join(t.TempDir(), "queue.yaml")
	if err := os.WriteFile(config, []byte("keys:\n  newline: ['f4']\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 26}, nil, "--cwd", t.TempDir(), "--notifications=false", "--config", config)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "start a long run\r")
	select {
	case <-dispatched:
	case <-time.After(30 * time.Second):
		t.Fatal("the initial request did not reach the provider")
	}
	writeTerminalInput(t, session, "first draft\r")
	waitForVisibleTerminalText(t, session, "1 queued")
	writeTerminalInput(t, session, "second draft\r")
	waitForVisibleTerminalText(t, session, "2 queued")
	if err := session.Resize(ptytest.Size{Cols: 96, Rows: 2}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\x1b[A")
	hidden := waitForVisibleTerminalText(t, session, "Queue · 2")
	if strings.Contains(strings.Join(hidden.Rows(), "\n"), "second draft") {
		t.Fatal("queue row still visible")
	}
	writeTerminalInput(t, session, "xqretained")
	waitForVisibleTerminalText(t, session, "retained")
	if err := session.Resize(ptytest.Size{Cols: 110, Rows: 26}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "retained", "2 queued")
	writeTerminalInput(t, session, "\x15\x1b[A")
	list := waitForVisibleTerminalText(t, session, "enter edit", "first draft", "❯ 2. second draft")
	hoverTerminalLabel(t, session, list, "second draft")
	list = waitForVisibleTerminalText(t, session, "send now  edit  remove")
	clickTerminalLabel(t, session, list, "edit  remove")
	waitForVisibleTerminalText(t, session, "enter save", "Editing queued prompt", "second draft")
	writeTerminalInput(t, session, " discarded")
	waitForVisibleTerminalText(t, session, "second draft discarded")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Queue · 2", "first draft", "second draft")
	writeTerminalInput(t, session, "\x1b[120;1:2uk")
	waitForVisibleTerminalText(t, session, "Queue · 2", "❯ 1. first draft", "second draft")
	writeTerminalInput(t, session, "e")
	waitForVisibleTerminalText(t, session, "enter save", "Editing queued prompt", "first draft")
	writeTerminalInput(t, session, "\x1f\x1f checked")
	waitForVisibleTerminalText(t, session, "first draft checked", "enter save")
	writeTerminalInput(t, session, "\x1ba\x7f")
	waitForVisibleTerminalText(t, session, "Edit queued prompt", "enter save")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Queue · 2", "first draft", "second draft")
	if _, ok := readPTYSession(t, connection).ActiveRun(); !ok {
		t.Fatal("discarding a queue edit canceled the active run")
	}
	writeTerminalInput(t, session, "e")
	waitForVisibleTerminalText(t, session, "first draft", "enter save")
	writeTerminalInput(t, session, " saved\x1bOSextra line")
	edit := waitForVisibleTerminalText(t, session, "first draft saved", "extra line", "f4 newline")
	if strings.Contains(strings.Join(edit.Rows(), "\n"), "savedextra line") {
		t.Fatal("configured newline did not split the queued draft")
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Queue · 2", "first draft saved", "second draft")
	quitInteractiveSession(t, session)
}

func TestInteractiveAttachmentLabelDoesNotReopenCompletion(t *testing.T) {
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "brief.md"), []byte("document"), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 24}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "see @br")
	waitForVisibleTerminalText(t, session, "see @br", "tab attach", "❯ brief.md")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "attached brief.md", "see @brief.md")
	writeTerminalInput(t, session, "\x7f\r")
	waitForVisibleTerminalText(t, session, "input received", "brief.md")
	quitInteractiveSession(t, session)
}

func TestInteractiveDraftSurvivesStashHistoryAndTurnNavigation(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 84, Rows: 20}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "first request\r")
	waitForVisibleTerminalText(t, session, "input received", "tab read")
	writeTerminalInput(t, session, "draft 你好\x1b\rnext line\x13")
	waitForVisibleTerminalText(t, session, "stashed prompt", "Ask flame")
	writeTerminalInput(t, session, "\x1b[A")
	waitForVisibleTerminalText(t, session, "History 1/1", "first request")
	writeTerminalInput(t, session, "\x1b[B")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "restored stashed prompt", "draft 你好", "next line")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "draft 你好", "next line", "Ask flame", "completed", "tab read")
	writeTerminalInput(t, session, "unsent edit\x1b\r保留!\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "保留!", "esc deselect")
	writeTerminalInput(t, session, "\t\x1b[1;2D\x1b[1;2D\r")
	waitForVisibleTerminalText(t, session, "esc close", "first request")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "unsent edit", "tab prompt")
	writeTerminalInput(t, session, "\x1b[1;2C\r")
	waitForVisibleTerminalText(t, session, "esc close", "draft 你好", "next line")
	writeTerminalInput(t, session, "\x1b")
	reading := waitForVisibleTerminalText(t, session, "unsent edit", "tab prompt", "ctrl+x shortcuts")
	clickTerminalLabel(t, session, reading, "ctrl+x shortcuts")
	waitForVisibleTerminalText(t, session, "Shortcuts", "search keys or actions")
	writeTerminalInput(t, session, "\x1b[27u")
	reading = waitForVisibleTerminalText(t, session, "unsent edit", "保留!", "tab prompt")
	clickTerminalLabel(t, session, reading, "保留!")
	waitForVisibleTerminalText(t, session, "unsent edit", "保留!", "esc deselect")
	writeTerminalInput(t, session, "选区\r")
	waitForVisibleTerminalText(t, session, "unsent edit", "Ask flame", "completed", "tab read")
	connection := observePTYRuntime(t, hosted.remote)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), readPTYSession(t, connection).Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []string
	for _, block := range snapshot.Transcript() {
		if block.Kind == conversation.BlockUser {
			prompts = append(prompts, block.Text)
		}
	}
	if !slices.Equal(prompts, []string{"first request", "draft 你好\nnext line", "unsent edit\n保留选区"}) {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, session)
}

func startPausedInteractiveModel(t *testing.T) (hostedTestRuntime, func()) {
	t.Helper()
	requirePTY(t)
	provider, respond := runtimefixture.PausedInteractiveModel(t)
	return startTestRuntime(t, provider), respond
}

func TestInteractiveToolSelectionAndSearchFollowTheVisibleCommand(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 36, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, s, "working", "ctrl+c stop")
	writeTerminalInput(t, s, "follow up")
	waitForVisibleTerminalText(t, s, "follow up", "enter queue")
	respond()
	row := waitForVisibleTerminalText(t, s, "awaiting approval", "tab approval", "follow up")
	x, y := terminalLabelCell(t, row, "awaiting approval")
	x += text.Width("awaiting ")
	end := x + text.Width("approval") - 1
	writeTerminalInput(t, s, fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<32;%d;%dM\x1b[<0;%d;%dm", x, y, end, y, end, y))
	after := waitForVisibleTerminalText(t, s, "copied", "alt+c copy", "alt+q quote", "tab approval", "[stop]")
	stopX, stopY := terminalLabelCell(t, row, "[stop]")
	afterX, afterY := terminalLabelCell(t, after, "[stop]")
	if stopX != afterX || stopY != afterY || !strings.Contains(after.Rows()[afterY-1], "waiting") {
		t.Fatalf("copy displaced the waiting state or stop control: %v", after.Rows())
	}
	waitForTerminalCopy(t, s, "approval")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "$ printf original  awaiting approval", "alt+q quote")
	writeTerminalInput(t, s, "\x1bq")
	waitForVisibleTerminalText(t, s, "> approval", "follow up", "tab approval")
	if err := s.Resize(ptytest.Size{Cols: 36, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "> approval", "follow up", "tab approval")
	writeTerminalInput(t, s, "\x06original")
	waitForVisibleTerminalText(t, s, "1/1", "$ printf original", "tab approval")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "1/1", "$ printf original", "awaiting approval")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "follow up", "> approval", "tab approval")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Reading", "tab approval", "printf original")
	writeTerminalInput(t, s, "v")
	waitForVisibleTerminalText(t, s, "esc close", "tab approval", "Run contract checks")
	writeTerminalInput(t, s, "v")
	waitForVisibleTerminalText(t, s, "esc clear", "1 row", "tab approval")
	if err := s.Resize(ptytest.Size{Cols: 48, Rows: 20}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "y copy", "tab approval", "1 row")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	reader := waitForVisibleTerminalText(t, s, "enter quote", "y copy", "tab approval")
	clickTerminalLabel(t, s, reader, "enter quote")
	waitForVisibleTerminalText(t, s, "> Command", "> approval", "follow up", "tab approval")
	writeTerminalInput(t, s, "\x1f\t")
	waitForVisibleTerminalText(t, s, "printf original", "Allow once", "enter submit")
	writeTerminalInput(t, s, "\x1b[27u")
	parked := waitForVisibleTerminalText(t, s, "> approval", "follow up", "tab approval", "[stop]")
	if strings.Contains(strings.Join(parked.Rows(), "\n"), "> Command") {
		t.Fatalf("undo kept the reader quote in the draft: %v", parked.Rows())
	}
	clickTerminalLabel(t, s, parked, "[stop]")
	waitForVisibleTerminalText(t, s, "Canceled", "follow up")
	requireSingleCanceledRun(t, readPTYSession(t, observePTYRuntime(t, hosted.remote)).Items.Runs)
	quitInteractiveSession(t, s)
}

func TestInteractiveApprovalDuringReaderSearch(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, session, "working", "ctrl+c stop")
	writeTerminalInput(t, session, "\x1b[200~follow up\nkeep draft!\x1b[201~\x1b[D\t")
	waitForVisibleTerminalText(t, session, "tab prompt", "keep draft!")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "exercise the shell branch", "esc close")
	writeTerminalInput(t, session, "/shell")
	waitForVisibleTerminalText(t, session, "Find in the reader", "❯ shell", "1/1", "esc cancel")
	respond()
	waitForVisibleTerminalText(t, session, "Find in the reader", "tab approval", "1/1")
	writeTerminalInput(t, session, " branch")
	waitForVisibleTerminalText(t, session, "❯ shell branch", "1/1", "tab approval")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Run contract checks", "1. Allow once", "esc back")
	writeTerminalInput(t, session, "3\tread only")
	waitForVisibleTerminalText(t, session, "Deny once", "read only")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Find in the reader", "❯ shell branch", "1/1", "tab approval")
	if err := session.Resize(ptytest.Size{Cols: 24, Rows: 20}); err != nil {
		t.Fatal(err)
	}
	reviewKey := waitForVisibleTerminalText(t, session, "❯ shell branch", "1/1", "esc", "tab approval")
	clickTerminalLabel(t, session, reviewKey, "tab approval")
	form := waitForVisibleTerminalText(t, session, "Deny once", "read only", "enter submit", "esc back")
	clickTerminalLabel(t, session, form, "esc back")
	waitForVisibleTerminalText(t, session, "❯ shell branch", "1/1", "esc", "tab approval")
	writeTerminalInput(t, session, "\r")
	compact := waitForVisibleTerminalText(t, session, "/ 1/1", "tab approval")
	clickTerminalLabel(t, session, compact, "/ 1/1")
	bar := waitForVisibleTerminalText(t, session, "❯ shell branch", "1/1", "esc", "tab approval")
	clickTerminalLabel(t, session, bar, "esc")
	waitForVisibleTerminalText(t, session, "/ 1/1", "tab approval")
	if err := session.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	screen := waitForVisibleTerminalText(t, session, "esc close", "/ shell branch  1/1", "tab approval")
	clickTerminalLabel(t, session, screen, "tab approval")
	waitForVisibleTerminalText(t, session, "Deny once", "read only")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Pending · Deny once", "printf original", "esc close")
	writeTerminalInput(t, session, "/")
	waitForVisibleTerminalText(t, session, "Find in the reader", "Search text")
	writeTerminalInput(t, session, "original")
	waitForVisibleTerminalText(t, session, "❯ original", "1/2")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Pending · Deny once", "esc close")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Deny once", "read only")
	if len(readPTYSession(t, connection).Interrupts) != 1 {
		t.Fatal("navigating the readers answered the request")
	}
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "/ shell branch  1/1", "esc close")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "branch completed", "keep draft!", "tab prompt")
	writeTerminalInput(t, session, "\t here")
	waitForVisibleTerminalText(t, session, "keep draft here!", "enter send")
	for _, block := range readPTYSession(t, connection).Transcript() {
		if tool := block.Tool; tool != nil && tool.Name == "shell" && tool.Status == conversation.ToolCanceled && strings.Contains(tool.Feedback, "read only") {
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("the submitted denial did not reach the original shell")
}

func TestInteractiveQuestionReturnsToTheDraftAndFollowsTheReply(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	full := ptytest.Size{Cols: 94, Rows: 24}
	compact := ptytest.Size{Cols: 16, Rows: 8}
	session := startTerminalPTY(t, hosted, full, nil)
	resize := func(size ptytest.Size) {
		t.Helper()
		if err := session.Resize(size); err != nil {
			t.Fatal(err)
		}
	}
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the question branch\r")
	waitForVisibleTerminalText(t, session, "working", "ctrl+c stop")
	writeTerminalInput(t, session, "keep draft!\x1b[D\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation", "esc cancel")
	writeTerminalInput(t, session, "exercise")
	waitForVisibleTerminalText(t, session, "❯ exercise", "1/1")
	respond()
	screen := waitForVisibleTerminalText(t, session, "Find in the conversation", "tab question", "❯ exercise")
	clickTerminalLabel(t, session, screen, "tab question")
	waitForVisibleTerminalText(t, session, "Describe intent", "esc back")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "❯ exercise", "tab question", "esc cancel")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "tab question", "Describe intent", "keep draft!", "enter queue")
	writeTerminalInput(t, session, " 2")
	waitForVisibleTerminalText(t, session, "keep draft 2!", "tab question")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Describe intent", "esc back")
	writeTerminalInput(t, session, "Review the proposal\x1b")
	waitForVisibleTerminalText(t, session, "tab question", "Describe intent", "keep draft 2!")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "branch\r")
	waitForVisibleTerminalText(t, session, "Find branch  1/", "esc clear", "tab question")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "search cleared", "tab question")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "exercise the question branch", "Question · 1/3", "Review the proposal")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Choose platform", "● 1. Linux", "Your own answer")
	writeTerminalInput(t, session, "\tFreeBS")
	answer := waitForVisibleTerminalText(t, session, "● 3. Other", "FreeBS", "enter submit")
	writeTerminalInput(t, session, "D"+terminalClickSequence(t, answer, "enter submit"))
	waitForVisibleTerminalText(t, session, "● 3. Other", "FreeBSD")
	resize(compact)
	waitForVisibleTerminalText(t, session, "Q 2/3", "● 3. Other", "❯ FreeBSD", "enter submit")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Q 3/3", "Unit")
	resize(ptytest.Size{Cols: 16, Rows: 5})
	waitForVisibleTerminalText(t, session, "[ ] 1. Unit", "1/2 pgdn")
	writeTerminalInput(t, session, "1")
	waitForVisibleTerminalText(t, session, "[x] 1. Unit")
	writeTerminalInput(t, session, "\x1b[<65;8;4M")
	waitForVisibleTerminalText(t, session, "[ ] 3. Other")
	writeTerminalInput(t, session, " ")
	waitForVisibleTerminalText(t, session, "[ ] 1. Unit")
	resize(full)
	waitForVisibleTerminalText(t, session, "Choose checks", "Unit", "Integration", "Your own answer")
	writeTerminalInput(t, session, "\tLoad")
	waitForVisibleTerminalText(t, session, "[x] 3. Other", "Load")
	resize(compact)
	waitForVisibleTerminalText(t, session, "Choose", "1/2 pgdn", "[ ] 1. Unit", "[x] 3. Other", "❯ Load")
	writeTerminalInput(t, session, "\x1b[6~")
	waitForVisibleTerminalText(t, session, "checks", "2/2 pgup", "[ ] 1. Unit", "[x] 3. Other", "❯ Load")
	resize(ptytest.Size{Cols: 24, Rows: 16})
	checks := waitForVisibleTerminalText(t, session, "❯ Load", "esc back")
	clickTerminalLabel(t, session, checks, "esc back")
	waitForVisibleTerminalText(t, session, "FreeBSD", "Other")
	writeTerminalInput(t, session, "\r")
	restored := waitForVisibleTerminalText(t, session, "[x] 3. Other", "Load", "esc back")
	clickTerminalLabel(t, session, restored, "Load")
	writeTerminalInput(t, session, "\x1b[200~offline\nintegration \x1b[201~\x01")
	wrapped := waitForVisibleTerminalText(t, session, "❯ offline", "integration Load", "[x] 3. Other")
	clickTerminalLabel(t, session, wrapped, "Load")
	writeTerminalInput(t, session, "A")
	waitForVisibleTerminalText(t, session, "integration ALoad")
	resize(compact)
	waitForVisibleTerminalText(t, session, "[x] 3. Other", "[ ] 2. Inte", "ALoad")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "esc close", "Choose")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "[x] 3. Other", "ALoad")
	writeTerminalInput(t, session, "\x1f\x1f")
	waitForVisibleTerminalText(t, session, "[x] 3. Other", "❯ Load")
	resize(full)
	waitForVisibleTerminalText(t, session, "Choose checks", "[x] 3. Other", "Load")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "❯ FreeBSD", "❯ Load", "branch completed", "enter send", "keep draft 2!")
	writeTerminalInput(t, session, " here")
	waitForVisibleTerminalText(t, session, "keep draft 2 here!")
	writeTerminalInput(t, session, "\t\x1bm")
	waitForVisibleTerminalText(t, session, "esc close", "branch completed")
	quitInteractiveSession(t, session)
}

func TestInteractiveRepeatFindKeepsRunStatusAndDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "check the notes\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "tab read")
	writeTerminalInput(t, s, "next!\x1b[D\x1bOR")
	waitForVisibleTerminalText(t, s, "Find in the conversation", "Search text", "esc cancel")
	writeTerminalInput(t, s, "missing-42\r")
	waitForVisibleTerminalText(t, s, "No matches", "esc clear", "next!", "completed")
	writeTerminalInput(t, s, "\x1bOR\x1b[27u")
	waitForVisibleTerminalText(t, s, "search cleared", "next!", "completed")

	writeTerminalInput(t, s, "\tv")
	waitForVisibleTerminalText(t, s, "esc close", "input received")
	writeTerminalInput(t, s, "n")
	waitForVisibleTerminalText(t, s, "Find in the reader", "Search text")
	writeTerminalInput(t, s, "input\r")
	waitForVisibleTerminalText(t, s, "/ input  1/1", "esc close")
	writeTerminalInput(t, s, "xN")
	waitForVisibleTerminalText(t, s, "Find in the reader", "Search text")
	writeTerminalInput(t, s, "\x1b[27u\x1b[27u")
	waitForVisibleTerminalText(t, s, "tab prompt", "next!")
	writeTerminalInput(t, s, "\t step")
	waitForVisibleTerminalText(t, s, "next step!", "completed", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveSearchRevealsFinishedReplyAndPromptReusePreservesDraft(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "review this change\r")
	waitForVisibleTerminalText(t, session, "Inspecting", "ctrl+c stop")
	close(resume)
	waitForVisibleTerminalText(t, session, "All clear", "Inspecting the changes", "tab read")
	if bytes.Contains(session.Transcript().Bytes(), []byte("not-public-model-evidence")) {
		t.Fatal("private model reasoning was displayed")
	}
	writeTerminalInput(t, session, "再试 !\x1b[D")
	reply := waitForVisibleTerminalText(t, session, "再试 !", "pass", "completed", "$0.")
	_, last := terminalLabelCell(t, reply, "pass")
	_, cost := terminalLabelCell(t, reply, "$0.")
	if cost <= last || cost > last+2 {
		t.Fatalf("turn cost is on row %d, away from the reply ending on row %d", cost, last)
	}
	clickTerminalLabel(t, session, reply, "$0.")
	waitForVisibleTerminalText(t, session, "Runtime usage", "Current session", "Runtime total")
	writeTerminalInput(t, session, "\x1b[27u\x06Inspecting")
	waitForVisibleTerminalText(t, session, "Find in the conversation", "❯ Inspecting", "1/1")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Find Inspecting  1/1", "Inspecting the changes", "review this change", "completed")
	writeTerminalInput(t, session, "\x06changes\r")
	match := waitForVisibleTerminalText(t, session, "Find changes  1/1", "Inspecting the changes", "review this change", "completed")
	clickTerminalLabel(t, session, match, "review this change")
	screen := waitForVisibleTerminalText(t, session, "alt+u reuse", "再试 !")
	clickTerminalLabel(t, session, screen, "alt+u reuse")
	waitForVisibleTerminalText(t, session, "再试 review this change!", "enter send")
	writeTerminalInput(t, session, "\x1f")
	waitForVisibleTerminalText(t, session, "再试 !", "enter send", "esc clear")
	writeTerminalInput(t, session, "\x1b[27u")
	usage := waitForVisibleTerminalText(t, session, "再试 !", "search cleared", "All clear", "context")
	clickTerminalLabel(t, session, usage, "context")
	waitForVisibleTerminalText(t, session, "Runtime usage", "Current session", "Runtime total")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "再试 !", "enter send")
	quitInteractiveSession(t, session)
}

func TestInteractiveReplyKeepsItsFoldAcrossTurnNavigation(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 120, Rows: 32}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "review my changes\r")
	waitForVisibleTerminalText(t, session, "completed", "input received")
	writeTerminalInput(t, session, "draft\t")
	waitForVisibleTerminalText(t, session, "tab prompt", "input received")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "enter send", "input received", "draft")
	writeTerminalInput(t, session, "\t\x1b[D")
	waitForVisibleTerminalText(t, session, "▸ input received")
	writeTerminalInput(t, session, "\x14")
	waitForVisibleTerminalText(t, session, "Jump to turn", "input received")
	writeTerminalInput(t, session, "\x1b[27u\t!")
	waitForVisibleTerminalText(t, session, "draft!", "▸ input received")
	quitInteractiveSession(t, session)
}

func TestInteractiveAnswerKeepsBlockSourceInReader(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "compare the delivery choices\r")
	screen := waitForVisibleTerminalText(t, session, "completed", "Before the choices", "Interactive block", "After the choices", "ordinary sample", "nested sample")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "private-widget-body") {
		t.Fatal("the terminal expanded an interactive block as source")
	}
	writeTerminalInput(t, session, "\tv")
	waitForVisibleTerminalText(t, session, "esc close", "r source", "Interactive block")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Markdown", "```widget render", "private-widget-body", "ordinary sample", "nested sample")
	quitInteractiveSession(t, session)
}

func TestInteractiveCopyKeepsTheSelectedRowInView(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	var lines []string
	for i := 1; i <= 50; i++ {
		lines = append(lines, fmt.Sprintf("Log %02d  已核对", i))
	}
	writeTerminalInput(t, s, "\x1b[200~"+strings.Join(lines, "\n")+"\x1b[201~")
	waitForVisibleTerminalText(t, s, "Pasted 50 lines")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "input received", "completed")
	writeTerminalInput(t, s, "draft!\x1b[D\t\x1b[A")
	waitForVisibleTerminalText(t, s, "alt+u reuse", "draft!")
	writeTerminalInput(t, s, "v")
	waitForVisibleTerminalText(t, s, "esc close", lines[0])
	if err := s.Resize(ptytest.Size{Cols: 20, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "esc close", lines[0])
	writeTerminalInput(t, s, "G")
	bottom := waitForVisibleTerminalText(t, s, lines[len(lines)-1])
	first := ""
	for _, row := range bottom.Rows() {
		if line := strings.TrimSpace(row); strings.HasPrefix(line, "Log ") {
			first = line
			break
		}
	}
	if first == "" {
		t.Fatal("no visible log row")
	}
	writeTerminalInput(t, s, "v")
	waitForVisibleTerminalText(t, s, "esc clear", first)
	writeTerminalInput(t, s, "y")
	after := waitForVisibleTerminalText(t, s, "copied", "esc clear")
	if rows := strings.Join(after.Rows(), "\n"); !strings.Contains(rows, first) || strings.Contains(rows, "v show") {
		t.Fatalf("copy hid the selected row %q:\n%s", first, rows)
	}
	waitForTerminalCopy(t, s, first)
	writeTerminalInput(t, s, "v")
	waitForVisibleTerminalText(t, s, "esc close", first)
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "tab prompt", "draft!")
	writeTerminalInput(t, s, "\t ok")
	waitForVisibleTerminalText(t, s, "draft ok!", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveReaderQuotesSelectedRowsAtTheCaret(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "show the release checklist\r")
	waitForVisibleTerminalText(t, session, "working", "ctrl+c stop")
	writeTerminalInput(t, session, "draft!\x1b[D\t")
	waitForVisibleTerminalText(t, session, "alt+u reuse", "tab prompt", "draft!")
	respond()
	reading := waitForVisibleTerminalText(t, session, "completed", "tab prompt", "draft!")
	if shown := strings.Join(reading.Rows(), "\n"); !strings.Contains(shown, "❯ show the release checklist") || !strings.Contains(shown, "below") {
		t.Fatalf("a new reply displaced the prompt selected for quoting:\n%s", shown)
	}
	writeTerminalInput(t, session, "\x1b[1;5F\t")
	waitForVisibleTerminalText(t, session, "skip last", "completed", "enter send")
	writeTerminalInput(t, session, "\tv")
	reader := waitForVisibleTerminalText(t, session, "esc close", "r source", "Checklist")
	clickTerminalLabel(t, session, reader, "Checklist")
	waitForVisibleTerminalText(t, session, "enter quote", "esc clear")
	writeTerminalInput(t, session, "\x1b[27u")
	reader = waitForVisibleTerminalText(t, session, "esc close", "v select", "/ find")
	clickTerminalLabel(t, session, reader, "/ find")
	waitForVisibleTerminalText(t, session, "Find in the reader")
	writeTerminalInput(t, session, "Check the release\r")
	reader = waitForVisibleTerminalText(t, session, "/ Check the release  1/8", "N prev", "n next")
	clickTerminalLabel(t, session, reader, "n next")
	reader = waitForVisibleTerminalText(t, session, "/ Check the release  2/8")
	clickTerminalLabel(t, session, reader, "N prev")
	reader = waitForVisibleTerminalText(t, session, "/ Check the release  1/8")
	clickTerminalLabel(t, session, reader, "/ Check the release")
	waitForVisibleTerminalText(t, session, "Find in the reader", "1/8")
	writeTerminalInput(t, session, "item\rn")
	waitForVisibleTerminalText(t, session, "/ item  2/2", "item two")
	writeTerminalInput(t, session, "/")
	waitForVisibleTerminalText(t, session, "Find in the reader", "2/2")
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "Find in the reader", "1/2", "item 你好")
	writeTerminalInput(t, session, "Checklist")
	single := waitForVisibleTerminalText(t, session, "1/1", "Checklist", "esc cancel")
	if strings.Contains(strings.Join(single.Rows(), "\n"), "↓ next") {
		t.Fatal("the search offered to jump to another match with only one result")
	}
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "/ item  2/2", "item two")
	writeTerminalInput(t, session, "/")
	reader = waitForVisibleTerminalText(t, session, "Find in the reader", "2/2", "enter keep")
	clickTerminalLabel(t, session, reader, "enter keep")
	waitForVisibleTerminalText(t, session, "/ item  2/2", "item two")
	writeTerminalInput(t, session, "r")
	reader = waitForVisibleTerminalText(t, session, "Markdown", "/ item  2/2", "item two")
	clickTerminalLabel(t, session, reader, "v select")
	waitForVisibleTerminalText(t, session, "enter quote")
	writeTerminalInput(t, session, "kkj")
	waitForVisibleTerminalText(t, session, "enter quote", "2 rows")
	if err := session.Resize(ptytest.Size{Cols: 76, Rows: 21}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "draft", "> item 你好", "> item two", "enter send")
	if err := session.Resize(ptytest.Size{Cols: 38, Rows: 8}); err != nil {
		t.Fatal(err)
	}
	// The caret is on the line after the quote, just before the original suffix.
	waitForVisibleTerminalText(t, session, "> item two", "!", "Balanced")
	writeTerminalInput(t, session, "再验")
	waitForVisibleTerminalText(t, session, "> item two", "再验!")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, session, connection, 2)
	waitForVisibleTerminalText(t, session, "Ask flame", "completed")
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	prompts := submittedUserTexts(snapshot)
	if len(prompts) != 2 || prompts[1] != "draft\n> item 你好\n> item two\n再验!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveQuotingChineseProseKeepsClosingPunctuation(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 46, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "请比较三个阶段的日志，标出哪一项值得重试。\r")
	waitForVisibleTerminalText(t, s, "completed", "校验服务", "重试")
	writeTerminalInput(t, s, "draft!\x1b[D\x06一步")
	waitForVisibleTerminalText(t, s, "1/1", "esc cancel")
	writeTerminalInput(t, s, "\r\tv")
	waitForVisibleTerminalText(t, s, "esc close", "1/1", "一步")
	writeTerminalInput(t, s, "v")
	waitForVisibleTerminalText(t, s, "enter quote", "1 row")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "enter quote", "y copy")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "draft", "> ", "enter send")
	writeTerminalInput(t, s, "继续")
	waitForVisibleTerminalText(t, s, "继续!")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != "draft\n> 一步。\n继续!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveNestedListStaysReadableAtMinimalWidth(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	wide := ptytest.Size{Cols: 46, Rows: 22}
	s := startTerminalPTY(t, hosted, wide, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "逐组核对。\r")
	waitForVisibleTerminalText(t, s, "甲组记录。", "乙组归档。", "completed")
	if err := s.Resize(ptytest.Size{Cols: 12, Rows: 34}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "• 甲", "录", "• 乙", "档", "completed")
	writeTerminalInput(t, s, "\x06甲组")
	waitForVisibleTerminalText(t, s, "1/1", "• 甲", "• 乙")
	if err := s.Resize(wide); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "1/1", "甲组记录。", "乙组归档。")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Ask flame", "completed")
	quitInteractiveSession(t, s)
}

func TestInteractiveWideQuotationWrapsOnlyTheProse(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 120, Rows: 36}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "引用核对步骤\r")
	reply := waitForVisibleTerminalText(t, s, "│ 1. 请按", "结果完全一致。", "completed")
	x, y := terminalLabelCell(t, reply, "请按")
	next, line := terminalLabelCell(t, reply, "一致。")
	row := reply.Rows()[line-1]
	if line != y+1 || next != x || !strings.HasPrefix(strings.TrimSpace(row), "│ ") || strings.Contains(row, "1.") {
		t.Fatalf("continuation %q at %d,%d, want it beside the quotation bar at %d,%d", row, next, line, x, y+1)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveWideReplyKeepsWordBoundariesInSearchAndQuotes(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 132, Rows: 30}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "explain the final check\r")
	reply := waitForVisibleTerminalText(t, s, "1. Compare", "every record.", strings.Repeat("0123456789", 10), "completed")
	x, y := terminalLabelCell(t, reply, "Compare")
	next, line := terminalLabelCell(t, reply, "every record.")
	if line != y+1 || next != x {
		t.Fatalf("continuation at %d,%d, want %d,%d", next, line, x, y+1)
	}
	writeTerminalInput(t, s, "draft!\x1b[D\x06confirms every")
	waitForVisibleTerminalText(t, s, "1/1", "esc cancel")
	writeTerminalInput(t, s, "\r\tv")
	waitForVisibleTerminalText(t, s, "esc close", "1/1", "every record.")
	writeTerminalInput(t, s, "vj")
	waitForVisibleTerminalText(t, s, "enter quote", "2 rows")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "> Compare", "every record.", "enter send")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	const item = "Compare the counts for each phase and keep the original copy until the final check confirms every record."
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != "draft\n> "+item+"\n!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveNarrowCodeQuoteIncludesTheIndentation(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 40, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "print a stage label\r")
	waitForVisibleTerminalText(t, s, "fmt.Println", "completed")
	writeTerminalInput(t, s, "draft!\x1b[D\tv")
	screen := waitForVisibleTerminalText(t, s, "esc close", "fmt.Println", "校对第 33 行")
	clickTerminalLabel(t, s, screen, "fmt.Println")
	waitForVisibleTerminalText(t, s, "enter quote", "1 row")
	writeTerminalInput(t, s, "j")
	waitForVisibleTerminalText(t, s, "enter quote", "2 rows")
	if err := s.Resize(ptytest.Size{Cols: 100, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	const call = `fmt.Println("draft-stage-2", "校对第 33 行")`
	waitForVisibleTerminalText(t, s, "enter quote", "1 row", call)
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "draft", call, "enter send")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := "draft\n> " + strings.Repeat(" ", text.TabStop) + call + "\n!"
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != want {
		t.Fatalf("submitted prompts = %q, want quote %q", prompts, want)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveWrappedListKeepsItsMarkersOutOfTheQuote(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 52, Rows: 32}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "请说明如何避免重复写入记录。\r")
	reply := waitForVisibleTerminalText(t, s, "（第二版）", "│ 核对时", "性。", "│ 保存校验记录。", "completed")
	_, end := terminalLabelCell(t, reply, "性。")
	if row := reply.Rows()[end-1]; !strings.HasPrefix(strings.TrimSpace(row), "│ ") {
		t.Fatalf("the end of the quotation lost its margin: %q", row)
	}
	if err := s.Resize(ptytest.Size{Cols: 32, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	list := waitForVisibleTerminalText(t, s, "❯ 请说明", "1. 缓存", "编号。", "• 只保留", "2. 检查", "3. 对比", "│ 保存校验记录。", "write(", "completed")
	_, prompt := terminalLabelCell(t, list, "❯ 请说明")
	if got := strings.TrimSpace(list.Rows()[prompt]); got != "记录。" {
		t.Fatalf("the submitted question continued with %q", got)
	}
	x, y := terminalLabelCell(t, list, "缓存")
	next, line := terminalLabelCell(t, list, "编号。")
	if next != x || line != y+1 {
		t.Fatalf("the list continuation at %d,%d does not line up with the text at %d,%d", next, line, x, y)
	}
	writeTerminalInput(t, s, "draft!\x1b[D\x06记录编号")
	waitForVisibleTerminalText(t, s, "1/1", "esc cancel")
	writeTerminalInput(t, s, "\r\tv")
	waitForVisibleTerminalText(t, s, "esc close", "1/1", "1. 缓存")
	if err := s.Resize(ptytest.Size{Cols: 26, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "1. 缓存", "1/1", "• 只保留", "3. 对比")
	writeTerminalInput(t, s, "vj")
	waitForVisibleTerminalText(t, s, "2 rows")
	writeTerminalInput(t, s, "y")
	waitForVisibleTerminalText(t, s, "copied to the clipboard")
	const item = "缓存已经写入的记录编号。"
	waitForTerminalCopy(t, s, item)
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "enter quote", "1 row", item)
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "> "+item, "enter send")
	writeTerminalInput(t, s, "继续")
	waitForVisibleTerminalText(t, s, "继续!")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != "draft\n> "+item+"\n继续!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveWrappedTableKeepsSearchCopyAndQuoteTogether(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "compare the archive targets\r")
	waitForVisibleTerminalText(t, s, "grep cn-east-2", "completed")
	writeTerminalInput(t, s, "draft!\x1b[D\x06last-valid.jsonl")
	waitForVisibleTerminalText(t, s, "last-valid.jsonl", "1/1", "esc cancel")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "draft!", "enter send")
	writeTerminalInput(t, s, "\x06cn-east-2")
	waitForVisibleTerminalText(t, s, "1/2", "esc cancel")
	if err := s.Resize(ptytest.Size{Cols: 28, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "目标: cn-east-2", "1/2", "esc cancel")
	writeTerminalInput(t, s, "\x1b[B")
	waitForVisibleTerminalText(t, s, "grep cn-east-2", "2/2")
	writeTerminalInput(t, s, "\x1b[A\r")
	waitForVisibleTerminalText(t, s, "1/2", "draft!")
	writeTerminalInput(t, s, "\tv")
	waitForVisibleTerminalText(t, s, "目标: cn-east-2", "esc close", "1/2")
	writeTerminalInput(t, s, "r")
	waitForVisibleTerminalText(t, s, "Markdown", "`cn-east-2`", "1/2")
	if err := s.Resize(ptytest.Size{Cols: 92, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	const target = "/volumes/backup/2026-12-27/上海节点/snapshots/logs/requests/last-valid.jsonl"
	waitForVisibleTerminalText(t, s, "Markdown", "`"+target+"`")
	writeTerminalInput(t, s, "r")
	const field = "目标: " + target
	waitForVisibleTerminalText(t, s, field, "1/2", "r source")
	if err := s.Resize(ptytest.Size{Cols: 44, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	screen := waitForVisibleTerminalText(t, s, "目标: /volumes/", "上海节点/snapshots/logs/requests/", "last-valid.jsonl", "esc close")
	clickTerminalLabel(t, s, screen, "目标: /volumes/")
	waitForVisibleTerminalText(t, s, "enter quote", "1 row")
	writeTerminalInput(t, s, "jj")
	waitForVisibleTerminalText(t, s, "enter quote", "3 rows")
	writeTerminalInput(t, s, "y")
	waitForVisibleTerminalText(t, s, "copied to the clipboard")
	waitForTerminalCopy(t, s, field)
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "draft", "> 目标:", "enter send")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != "draft\n> "+field+"\n!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveWideTableKeepsItsColumnsInAList(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 76, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "weigh the two caches\r")
	screen := waitForVisibleTerminalText(t, s, "completed", "src/cache/adapters/local-store.ts")
	shown := strings.Join(screen.Rows(), "\n")
	if !regexp.MustCompile(`本地 +│ 第二次打开.* │ src/cache/adapters/local-store\.ts`).MatchString(shown) ||
		!regexp.MustCompile(`远端 +│ 结果总是最新。 +│ src/cache/remote\.ts`).MatchString(shown) {
		t.Fatalf("a table with a long cell lost its columns:\n%s", shown)
	}
	if err := s.Resize(ptytest.Size{Cols: 54, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "方案: 本地", "位置: src/cache/adapters/local-store.ts", "方案: 远端")
	quitInteractiveSession(t, s)
}

func TestInteractiveReaderStepsThroughTheSectionsOfAReply(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 16}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "explain the rollout\r")
	waitForVisibleTerminalText(t, s, "completed", "Prepare")
	writeTerminalInput(t, s, "\tv")
	waitForVisibleTerminalText(t, s, "Three parts.", "[/] section")
	writeTerminalInput(t, s, "]]")
	waitForVisibleTerminalText(t, s, "Switch over", "switch 09")
	writeTerminalInput(t, s, "\x1b[6~")
	screen := waitForVisibleTerminalText(t, s, "↑ Switch over", "clean 05")
	clickTerminalLabel(t, s, screen, "↑ Switch over")
	waitForVisibleTerminalText(t, s, "Switch over", "switch 01", "switch 09")
	writeTerminalInput(t, s, "[")
	waitForVisibleTerminalText(t, s, "Prepare", "prepare 09")

	writeTerminalInput(t, s, "\x1b")
	waitForVisibleTerminalText(t, s, "tab prompt", "Reading 2/2")
	writeTerminalInput(t, s, "\x1b[6~\x1b[6~")
	waitForVisibleTerminalText(t, s, "Clean up", "switch 09")
	// A closed reply leaves room for the prompt above it.
	writeTerminalInput(t, s, "\x1b[D")
	waitForVisibleTerminalText(t, s, "❯ explain the rollout", "▸ Three parts.", "completed")
	quitInteractiveSession(t, s)
}

func TestInteractiveReaderKeepsAQuoteWhenAnEarlierTableReflows(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 26}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "show the archive log\r")
	waitForVisibleTerminalText(t, s, "last record", "completed")
	writeTerminalInput(t, s, "draft!\x1b[D\tv")
	screen := waitForVisibleTerminalText(t, s, "esc close", "retry 上海", "r source")
	clickTerminalLabel(t, s, screen, "Upload")
	waitForVisibleTerminalText(t, s, "enter quote", "1 row")
	if err := s.Resize(ptytest.Size{Cols: 52, Rows: 20}); err != nil {
		t.Fatal(err)
	}
	// The table row itself has changed. It must not be offered for quoting.
	screen = waitForVisibleTerminalText(t, s, "Stage: Upload", "Path: /archive/reports", "text changed")
	if footer := strings.Join(screen.Rows(), "\n"); strings.Contains(footer, "enter quote") || strings.Contains(footer, "y copy") {
		t.Fatal("reader still offered actions on the changed selection")
	}
	if err := s.Resize(ptytest.Size{Cols: 32, Rows: 16}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "esc clear", "text changed")
	writeTerminalInput(t, s, "j\r\x1b[27u")
	waitForVisibleTerminalText(t, s, "esc close", "r source")
	if err := s.Resize(ptytest.Size{Cols: 100, Rows: 26}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, s, "esc close", "retry 上海", "r source")
	clickTerminalLabel(t, s, screen, "retry 上海")
	waitForVisibleTerminalText(t, s, "enter quote", "1 row")
	if err := s.Resize(ptytest.Size{Cols: 52, Rows: 7}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, s, "v show", "1 row below")
	clickTerminalLabel(t, s, screen, "v show")
	waitForVisibleTerminalText(t, s, "retry 上海", "enter quote", "1 row")
	if err := s.Resize(ptytest.Size{Cols: 100, Rows: 26}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "/archive/reports/2026/region/snapshots/last-valid.jsonl", "enter quote")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "draft", "> retry 上海", "enter send")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != "draft\n> retry 上海\n!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveQuotingLiveCodeLeavesOutThePartialFence(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "show the log command\r")
	const command = "grep -n 'timeout' inbox.log"
	waitForVisibleTerminalText(t, s, command, "f9 live")
	writeTerminalInput(t, s, "draft!\x1b[D\x1b[20~")
	waitForVisibleTerminalText(t, s, "live", "r source", command)
	writeTerminalInput(t, s, "r")
	waitForVisibleTerminalText(t, s, "Markdown", "```sh", command)
	writeTerminalInput(t, s, "r")
	screen := waitForVisibleTerminalText(t, s, "r source", command)
	clickTerminalLabel(t, s, screen, "grep -n")
	waitForVisibleTerminalText(t, s, "enter quote", "1 row")
	// Extending past the command must stop at the end of the visible code.
	writeTerminalInput(t, s, "j\r")
	waitForVisibleTerminalText(t, s, "draft", "> "+command, "enter queue")
	close(resume)
	waitForVisibleTerminalText(t, s, "All clear", "enter send")
	writeTerminalInput(t, s, "继续")
	waitForVisibleTerminalText(t, s, "继续!")
	connection := observePTYRuntime(t, hosted.remote)
	view := submitPTYTurn(t, s, connection, 2)
	snapshot, err := connection.ReadSessionTranscript(t.Context(), view.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompts := submittedUserTexts(snapshot); len(prompts) != 2 || prompts[1] != "draft\n> "+command+"\n继续!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveReplyShowsFormulasAndDiagramsWithoutTheirMarkup(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 40}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "derive the mean\r")
	live := waitForVisibleTerminalText(t, session, "注意：误差 εᵢ 来自 N₀ 次采样，每次 $5。", "│ 采样 │", "m = ───", "下一步是 加", "writing")
	shown := strings.Join(live.Rows(), "\n")
	for _, markup := range []string{"**", "$\\", "\\(", "\\[", "frac", "flowchart", "```"} {
		if strings.Contains(shown, markup) {
			t.Fatalf("a live reply showed the markup %q:\n%s", markup, shown)
		}
	}
	close(resume)
	waitForVisibleTerminalText(t, session, "completed", "下一步是 加权。")
	writeTerminalInput(t, session, "\tv")
	waitForVisibleTerminalText(t, session, "r source", "│ 采样 │")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Markdown", `$\varepsilon_i$`, "flowchart LR", `\[ m = \frac{s}{n} \]`)
	quitInteractiveSession(t, session)
}

func TestInteractiveStreamingReplyKeepsEarlierEvidenceAccessible(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 52, Rows: 20}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	const prompt = "trace a long investigation"
	writeTerminalInput(t, session, prompt+"\r")
	live := waitForVisibleTerminalText(t, session, "❯ "+prompt, "Initial evidence", "below", "writing", "ctrl+c stop")
	if strings.Contains(strings.Join(live.Rows(), "\n"), "Inspecting") {
		t.Fatal("a long reply ran past its start before the reader followed it")
	}
	clickTerminalLabel(t, session, live, "below")
	live = waitForVisibleTerminalText(t, session, "↑ "+prompt, "Inspecting")
	if strings.Count(strings.Join(live.Rows(), "\n"), "Reviewing") < 3 {
		t.Fatal("the streaming reply hid earlier steps that fit above the newest one")
	}
	writeTerminalInput(t, session, "draft\x1b\r第二行\x1b\r保留!\x1b[D")
	screen := waitForVisibleTerminalText(t, session, "第二行", "保留!", "f9 live")
	clickTerminalLabel(t, session, screen, "f9 live")
	waitForVisibleTerminalText(t, session, "esc close", "Inspecting", "live")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "esc close", "Initial evidence")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "↑ "+prompt, "Inspecting", "draft", "enter queue")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "evidence")
	waitForVisibleTerminalText(t, session, "Initial evidence", "1/1")
	writeTerminalInput(t, session, "\x1b[27u")
	live = waitForVisibleTerminalText(t, session, "↑ "+prompt, "Inspecting", "draft")
	clickTerminalLabel(t, session, live, "↑ "+prompt)
	earlier := waitForVisibleTerminalText(t, session, "Initial evidence", "alt+u reuse", "draft", "below")
	clickTerminalLabel(t, session, earlier, "below")
	waitForVisibleTerminalText(t, session, "Inspecting", "v read full")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "esc close", "Inspecting", "live")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "Inspecting", "tab prompt", "draft")
	writeTerminalInput(t, session, "\t继续")
	back := waitForVisibleTerminalText(t, session, "draft", "第二行", "保留继续!", "enter queue")
	if shown := strings.Join(back.Rows(), "\n"); !strings.Contains(shown, "Inspecting") || strings.Contains(shown, "below") {
		t.Fatalf("restoring the draft moved the transcript away from the latest output:\n%s", shown)
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Inspecting", "tab prompt")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "evidence\r")
	waitForVisibleTerminalText(t, session, "Initial evidence", "Find evidence  1/1", "esc clear", "writing")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Initial evidence", "v read full")
	writeTerminalInput(t, session, "\x1b[D")
	waitForVisibleTerminalText(t, session, "▸ Initial evidence", "right expand")
	// The same folded reply opens at the live tail while streaming and at
	// the beginning once the Run has completed.
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "esc close", "Inspecting", "live")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "▸ Initial evidence", "writing", "draft")
	close(resume)
	waitForVisibleTerminalText(t, session, "completed", "▸ Initial evidence", "draft")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "esc close", "Initial evidence")
	writeTerminalInput(t, session, "\x1b[F")
	waitForVisibleTerminalText(t, session, "Inspecting the changes")
	quitInteractiveSession(t, session)
}

func TestInteractiveWideMarginsScrollTheCurrentDocument(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 188, Rows: 18}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "trace a long investigation\r")
	waitForVisibleTerminalText(t, session, "Initial evidence", "below", "writing", "f9 live")
	writeTerminalInput(t, session, "\x1b[1;5F")
	waitForVisibleTerminalText(t, session, "Inspecting", "writing", "f9 live")
	writeTerminalInput(t, session, "\x1b[<64;4;8M")
	reading := waitForVisibleTerminalText(t, session, "below", "ctrl+end")
	clickTerminalLabel(t, session, reading, "f9 live")
	waitForVisibleTerminalText(t, session, "esc close", "Inspecting", "live")
	writeTerminalInput(t, session, "\x1b[H")
	top := waitForVisibleTerminalText(t, session, "esc close", "Initial evidence", "below")
	writeTerminalInput(t, session, "\x1b[<65;184;8M")
	waitForVisibleTerminalText(t, session, "esc close", fmt.Sprintf(" %d below", terminalRowsBelow(t, top)-1))
	writeTerminalInput(t, session, "q")
	reading = waitForVisibleTerminalText(t, session, "below", "ctrl+end", "ctrl+c stop")
	clickTerminalLabel(t, session, reading, "below")
	waitForVisibleTerminalText(t, session, "Inspecting", "ctrl+c stop")
	close(resume)
	end := waitForVisibleTerminalText(t, session, "Inspecting the changes", "completed", "$0.")
	writeTerminalInput(t, session, "\x1b[<64;4;8M")
	history := waitForVisibleTerminalText(t, session, "below", "ctrl+end", "Latest run completed")
	if strings.Contains(strings.Join(history.Rows(), "\n"), "$0.") {
		t.Fatal("the latest cost appeared against earlier text")
	}
	clickTerminalLabel(t, session, end, "$0.")
	writeTerminalInput(t, session, "check later")
	reading = waitForVisibleTerminalText(t, session, "check later", "below", "Latest run completed")
	clickTerminalLabel(t, session, reading, "below")
	end = waitForVisibleTerminalText(t, session, "check later", "Inspecting the changes", "completed", "$0.")
	clickTerminalLabel(t, session, end, "$0.")
	waitForVisibleTerminalText(t, session, "Runtime usage", "Current session")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "check later", "Inspecting the changes", "$0.")
	quitInteractiveSession(t, session)
}

func TestInteractiveReadingSurvivesRunSettlement(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 92, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "review this change\r")
	waitForVisibleTerminalText(t, session, "Inspecting")
	writeTerminalInput(t, session, "\t\x1b[D")
	waitForVisibleTerminalText(t, session, "▸ Inspecting", "right expand")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "esc close", "r source", "Inspecting")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Markdown", "Inspecting")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "enter quote", "1 row")
	close(resume)
	paused := waitForVisibleTerminalText(t, session, "enter quote", "paused", "Inspecting")
	if strings.Contains(strings.Join(paused.Rows(), "\n"), "Inspecting the changes") {
		t.Fatal("the selected text changed before it could be quoted")
	}
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "esc close", "Markdown", "Inspecting the changes")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "completed", "▸ Inspecting", "tab prompt")
	writeTerminalInput(t, session, "\x1b[C")
	screen := waitForVisibleTerminalText(t, session, "Inspecting the changes", "v read full")
	clickTerminalLabel(t, session, screen, "Inspecting the changes")
	waitForVisibleTerminalText(t, session, "Inspecting the changes", "All clear", "v read full")
	writeTerminalInput(t, session, "\x1b[D")
	waitForVisibleTerminalText(t, session, "▸ Inspecting the changes", "right expand")
	writeTerminalInput(t, session, "\x1b[C")
	waitForVisibleTerminalText(t, session, "Inspecting the changes")
	waitForVisibleTerminalText(t, session, "Inspecting the changes", "All clear", "v read full")
	writeTerminalInput(t, session, "\x0b\x1bm")
	waitForVisibleTerminalText(t, session, "esc close", "**All clear**", "    pass")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the reader")
	writeTerminalInput(t, session, "clear\r")
	waitForVisibleTerminalText(t, session, "/ clear  1/1", "**All clear**")
	writeTerminalInput(t, session, "r")
	rendered := waitForVisibleTerminalText(t, session, "/ clear  1/1", "All clear", "r source")
	if strings.Contains(strings.Join(rendered.Rows(), "\n"), "**All clear**") {
		t.Fatal("reader still shows Markdown source")
	}
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "/ clear  1/1", "**All clear**")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "tab prompt")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "clear\r")
	waitForVisibleTerminalText(t, session, "Find clear  1/1", "All clear", "esc clear")
	quitInteractiveSession(t, session)
}

func TestInteractiveVimNavigationProtectsTheDraft(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--vim-mode")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect first\r")
	waitForVisibleTerminalText(t, session, "Inspecting")
	writeTerminalInput(t, session, "draftold\x1b[1;2D\x1b[1;2D\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "draftold", "esc deselect")
	writeTerminalInput(t, session, "\th")
	waitForVisibleTerminalText(t, session, "VIM", "▸ Inspecting", "l expand")
	close(resume)
	waitForVisibleTerminalText(t, session, "completed", "▸ Inspecting", "i prompt")
	writeTerminalInput(t, session, "ElGr")
	waitForVisibleTerminalText(t, session, "esc close", "**All clear**")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Inspecting the changes", "i prompt")
	writeTerminalInput(t, session, "H\r")
	waitForVisibleTerminalText(t, session, "esc close", "inspect first")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "i prompt")
	writeTerminalInput(t, session, "gjkzxqi")
	waitForVisibleTerminalText(t, session, "draftold", "esc deselect")
	writeTerminalInput(t, session, " intact")
	waitForVisibleTerminalText(t, session, "❯ draft intact", "enter send")
	writeTerminalInput(t, session, "\x13/vim-mode\r")
	waitForVisibleTerminalText(t, session, "Vim mode off")
	writeTerminalInput(t, session, "\x13\tj")
	waitForVisibleTerminalText(t, session, "❯ draft intactj")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardKeepsRunsAndDraftsInTheirSessions(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 25}, nil, "--vim-mode")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/rename Code review\r")
	waitForVisibleTerminalText(t, session, "Flame  Code review")
	source := readPTYSession(t, connection).Session()
	other, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	title := "Documentation"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: other.ID, Title: &title, Version: other.Version}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "examine patch\r")
	waitForVisibleTerminalText(t, session, "Inspecting")
	reads := link.sessionReads.Load()
	writeTerminalInput(t, session, "review draft\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 running", "1 idle", "❯ examine patch")
	writeTerminalInput(t, session, "\x18")
	waitForVisibleTerminalText(t, session, "Stop this run?", "Cancel")
	if extra := link.sessionReads.Load() - reads; extra != 0 {
		t.Fatalf("previewing the attached Run made %d extra session reads", extra)
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "ctrl+x stop")
	writeTerminalInput(t, session, "j")
	waitForVisibleTerminalText(t, session, "No runs yet", "Documentation")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Flame  Documentation", "Ask flame")
	active, err := connection.GetSession(t.Context(), source.ID)
	if err != nil || active.Info.Activity != protocol.SessionStatusRunning {
		t.Fatalf("left session = %+v, %v", active.Session(), err)
	}
	writeTerminalInput(t, session, "notes draft\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 running")
	if err := session.Resize(ptytest.Size{Cols: 75, Rows: 22}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\x07/review")
	waitForVisibleTerminalText(t, session, "❯ review", "❯ examine patch")
	close(resume)
	waitForVisibleTerminalText(t, session, "2 idle", "All clear")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Code review", "❯ review draft", "All clear")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	writeTerminalInput(t, session, "documentation")
	waitForVisibleTerminalText(t, session, "❯ documentation")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Documentation", "❯ notes draft")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardDispatchesInParallelAndQueuesRepliesBySession(t *testing.T) {
	resume := make(chan struct{})
	model := runtimefixture.StreamReply(t, resume)
	entered := make(chan struct{}, 2)
	hosted := startPTYRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		model(w, r)
	})
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 26}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	connection := observePTYRuntime(t, hosted.remote)
	source := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "original draft\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "ctrl+n new")
	writeTerminalInput(t, session, "\x0e")
	waitForVisibleTerminalText(t, session, "New agent in ")
	writeTerminalInput(t, session, "inspect parser\rinspect tests\r")
	waitForVisibleTerminalText(t, session, "2 running", "1 idle", "New agent in ")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for range 2 {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("two simultaneous model requests did not reach the provider")
		}
	}
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("parallel sessions = %+v, %v", page, err)
	}
	agents := make(map[string]string)
	for _, item := range page.Items {
		if item.ID == source.ID {
			continue
		}
		snapshot, err := connection.GetSession(t.Context(), item.ID)
		if err != nil || snapshot.Info.Activity != protocol.SessionStatusRunning || len(snapshot.Items.Runs) != 1 {
			t.Fatalf("dispatched agent = %+v, %v", snapshot, err)
		}
		for _, block := range snapshot.Transcript() {
			if block.Kind == conversation.BlockUser {
				agents[block.Text] = item.ID
			}
		}
	}
	if agents["inspect parser"] == "" || agents["inspect tests"] == "" {
		t.Fatalf("agents = %v, want one for each of the two prompts", agents)
	}
	writeTerminalInput(t, session, "\ts:running")
	waitForVisibleTerminalText(t, session, "❯ s:running", "inspect parser", "inspect tests")
	writeTerminalInput(t, session, "\x06a:Parser")
	waitForVisibleTerminalText(t, session, "❯ a:Parser", "❯ ● inspect parser")
	const target, other = "inspect parser", "inspect tests"
	writeTerminalInput(t, session, "\tcheck edge cases\x1b\rinclude 中文\rreport back\r")
	waitForVisibleTerminalText(t, session, "2 queued", "2 running")
	writeTerminalInput(t, session, "\t\x06a:tests")
	waitForVisibleTerminalText(t, session, "❯ a:tests", "❯ ● "+other, "ctrl+x stop")
	writeTerminalInput(t, session, "\x18")
	waitForVisibleTerminalText(t, session, "Stop this run?", "Cancel")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "1 running", "canceled", "❯ "+other)
	stopped, err := connection.GetSession(t.Context(), agents[other])
	if err != nil {
		t.Fatal(err)
	}
	requireSingleCanceledRun(t, stopped.Items.Runs)
	writeTerminalInput(t, session, "\x06\x1b[H")
	waitForVisibleTerminalText(t, session, "❯ "+target, other, "2 queued")
	close(resume)
	waitForVisibleTerminalText(t, session, "❯ report back", "3 idle", "All clear")
	writeTerminalInput(t, session, "s:canceled")
	waitForVisibleTerminalText(t, session, "❯ s:canceled", "canceled", "❯ "+other)
	writeTerminalInput(t, session, "\x06s:completed")
	waitForVisibleTerminalText(t, session, "❯ s:completed", "❯ report back")
	for id, want := range map[string][]string{
		source.ID: nil, agents[target]: {target, "check edge cases\ninclude 中文", "report back"}, agents[other]: {other},
	} {
		snapshot, err := connection.ReadSessionTranscript(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, block := range snapshot.Transcript() {
			if block.Kind == conversation.BlockUser {
				got = append(got, block.Text)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("session %s got prompts %q, want %q", id, got, want)
		}
	}
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "❯ original draft")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardRepliesWithoutReplacingEitherDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 85, Rows: 23}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/rename Design\r")
	waitForVisibleTerminalText(t, session, "Flame  Design")
	connection := observePTYRuntime(t, hosted.remote)
	design := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "design draft\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	writeTerminalInput(t, session, "\x0echeck docs\x13")
	waitForVisibleTerminalText(t, session, "input received", "tab read")
	writeTerminalInput(t, session, "docs draft\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	writeTerminalInput(t, session, "Design")
	waitForVisibleTerminalText(t, session, "❯ Design")
	writeTerminalInput(t, session, "\treview colors")
	waitForVisibleTerminalText(t, session, "❯ review colors", "enter send")
	writeTerminalInput(t, session, "\x0eunfinished task\x1c")
	waitForVisibleTerminalText(t, session, "❯ docs draft")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	writeTerminalInput(t, session, "\x0e")
	waitForVisibleTerminalText(t, session, "❯ unfinished task")
	writeTerminalInput(t, session, "\tDesign-absent?")
	empty := waitForVisibleTerminalText(t, session, "❯ Design-absent?", "No matches", "tab new")
	clickTerminalLabel(t, session, empty, "tab new")
	waitForVisibleTerminalText(t, session, "New agent in ", "❯ unfinished task", "tab list")
	writeTerminalInput(t, session, "\x1b[27u")
	filtered := waitForVisibleTerminalText(t, session, "❯ Design-absent?", "No matches", "esc clear")
	clickTerminalLabel(t, session, filtered, "esc clear")
	waitForVisibleTerminalText(t, session, "search sessions", "Design", "tab reply")
	writeTerminalInput(t, session, "Design")
	waitForVisibleTerminalText(t, session, "❯ Design")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "❯ review colors", "enter send")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "❯ design draft", "input received")
	snapshot, err := connection.ReadSessionTranscript(t.Context(), design.ID)
	if err != nil || len(snapshot.Items.Runs) != 1 || !slices.ContainsFunc(snapshot.Transcript(), func(block conversation.Block) bool {
		return block.Kind == conversation.BlockUser && block.Text == "review colors"
	}) {
		t.Fatalf("target after reply = %+v, %v", snapshot, err)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardKeepsTheReplyWhileAnotherSessionChanges(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 26}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/rename Design\r")
	waitForVisibleTerminalText(t, session, "Flame  Design")
	connection := observePTYRuntime(t, hosted.remote)
	design := readPTYSession(t, connection).Session()
	other, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	rename := func(title string) {
		t.Helper()
		if other, err = connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: other.ID, Title: &title, Version: other.Version}); err != nil {
			t.Fatal(err)
		}
	}
	rename("Documentation")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "❯ ○ Documentation", "Design", "current")
	writeTerminalInput(t, session, "\x1b[B")
	waitForVisibleTerminalText(t, session, "❯ ○ Design")
	writeTerminalInput(t, session, "\treview")
	waitForVisibleTerminalText(t, session, "❯ review", "enter send")
	rename("Release notes")
	waitForVisibleTerminalText(t, session, "Release notes", "❯ ○ Design", "❯ review")
	writeTerminalInput(t, session, " colors\x13")
	waitForVisibleTerminalText(t, session, "Ask flame", "input received")
	snapshot, err := connection.ReadSessionTranscript(t.Context(), design.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompts := submittedUserTexts(snapshot); !slices.Equal(prompts, []string{"review colors"}) {
		t.Fatalf("Design received %q", prompts)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardKeepsAttachmentsWithTheirTargets(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	local := t.TempDir()
	for file, content := range map[string]string{
		filepath.Join(local, "brief.txt"):            "LOCAL_BRIEF",
		filepath.Join(local, "reply notes.txt"):      "QUEUED_NOTES",
		filepath.Join(hosted.workspace, "brief.txt"): "REMOTE_BRIEF",
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 105, Rows: 27}, nil, "--cwd", local, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle")
	source := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "\x0e/att")
	// The command can already be offered for "/a". Tab accepts only the
	// selection presented for the editor's current query.
	waitForVisibleTerminalText(t, session, "/att ", "/attach", "enter run")
	writeTerminalInput(t, session, "\tbrief.txz\r")
	waitForVisibleTerminalText(t, session, "/attach brief.txz", "no such file or directory")
	if err := session.Resize(ptytest.Size{Cols: 24, Rows: 5}); err != nil {
		t.Fatal(err)
	}
	target := "in …/" + filepath.Base(source.Workspace.Path)
	waitForVisibleTerminalText(t, session, "New ", target, "/attach brief.txz", "no such file")
	writeTerminalInput(t, session, "\x7ft\r")
	waitForVisibleTerminalText(t, session, "New ", target, "@brief.txt", "1 attachment")
	if err := session.Resize(ptytest.Size{Cols: 105, Rows: 27}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "attached brief.txt", "@brief.txt")
	writeTerminalInput(t, session, "/attach brief.txt\r")
	waitForVisibleTerminalText(t, session, "already attached", "@brief.txt", "/attach brief.txt")
	// Undo the rejected command without removing the original attachment.
	writeTerminalInput(t, session, "\x1f")
	restored := waitForVisibleTerminalText(t, session, "@brief.txt", "enter send")
	if strings.Contains(strings.Join(restored.Rows(), "\n"), "already attached") {
		t.Fatal("the rejected command still covers the restored draft")
	}
	writeTerminalInput(t, session, "/files\r")
	waitForVisibleTerminalText(t, session, "Attachments", "1. brief.txt")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "@brief.txt")
	writeTerminalInput(t, session, "\t\t/attach reply notes.txt\r")
	waitForVisibleTerminalText(t, session, "attached reply notes.txt", "@reply notes.txt")
	writeTerminalInput(t, session, "\x0e")
	waitForVisibleTerminalText(t, session, "New agent in ", "@brief.txt")
	writeTerminalInput(t, session, "Check brief\r")
	waitForVisibleTerminalText(t, session, "1 running", "agent dispatched")
	writeTerminalInput(t, session, "\ta:Check brief")
	waitForVisibleTerminalText(t, session, "❯ a:Check brief")
	writeTerminalInput(t, session, "\t/attach reply notes.txt\r")
	waitForVisibleTerminalText(t, session, "Queue a reply to", "@reply notes.txt")
	writeTerminalInput(t, session, "Confirm scope")
	waitForVisibleTerminalText(t, session, "Confirm scope", "enter queue", "ctrl+s queue and open")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "1 queued", runtimefixture.MaintenanceReply)
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("sessions = %+v, %v", page, err)
	}
	for _, item := range page.Items {
		if item.ID != source.ID {
			title := "Project review"
			if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{
				SessionID: item.ID, Version: item.Version, Title: &title,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	waitForVisibleTerminalText(t, session, "a:Check brief", "Project review", "1 queued")
	writeTerminalInput(t, session, "/queue\r")
	waitForVisibleTerminalText(t, session, "Queued replies", "Confirm scope", "reply notes.txt")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Project review", "1 queued")
	close(resume)
	waitForVisibleTerminalText(t, session, "❯ Confirm scope", "All clear", "2 idle")
	for _, item := range page.Items {
		snapshot, err := connection.ReadSessionTranscript(t.Context(), item.ID)
		if err != nil {
			t.Fatal(err)
		}
		var prompts []string
		for _, block := range snapshot.Transcript() {
			if block.Kind == conversation.BlockUser {
				prompts = append(prompts, block.Text)
			}
		}
		if item.ID == source.ID {
			if len(prompts) != 0 {
				t.Fatalf("source received %q", prompts)
			}
			continue
		}
		requireStoredAttachments(t, hosted.remote, item.ID, "LOCAL_BRIEF", "QUEUED_NOTES")
		if len(prompts) != 2 || !strings.Contains(prompts[0], "Check brief") || !strings.Contains(prompts[1], "Confirm scope") || strings.Contains(strings.Join(prompts, ""), "REMOTE_BRIEF") {
			t.Fatalf("unexpected attachment delivery: %q", prompts)
		}
	}
	writeTerminalInput(t, session, "\t\x06id:"+source.ID[:12])
	waitForVisibleTerminalText(t, session, "❯ id:"+source.ID[:12], "current")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "@reply notes.txt", "Reply to ")
	writeTerminalInput(t, session, "/det")
	waitForVisibleTerminalText(t, session, "/det ", "/detach", "add arguments")
	writeTerminalInput(t, session, "\t1\r")
	waitForVisibleTerminalText(t, session, "detached reply notes.txt")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardCompletesFilesInTheTargetWorkspace(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	local := t.TempDir()
	project := filepath.Join(hosted.workspace, "mobile")
	if err := os.MkdirAll(filepath.Join(project, "文档"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{
		filepath.Join(project, "Release notes.md"), filepath.Join(project, "文档", "设计.md"),
		filepath.Join(local, "Release notes.md"), filepath.Join(local, "Local.md"),
	} {
		if err := os.WriteFile(file, []byte("private contents"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connection := observePTYRuntime(t, hosted.remote)
	other, err := connection.CreateSession(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	title := "Mobile QA"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{
		SessionID: other.ID, Version: other.Version, Title: &title,
	}); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 27}, nil, "--cwd", local, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "Mobile QA")
	writeTerminalInput(t, session, "\x0c")
	waitForVisibleTerminalText(t, session, "Workspaces", "mobile")
	writeTerminalInput(t, session, "mobile")
	waitForVisibleTerminalText(t, session, "❯ mobile", "❯   mobile", "1 session")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Dispatch in mobile", "New agent in ")
	writeTerminalInput(t, session, "Check @Rel")
	waitForVisibleTerminalText(t, session, "❯ Release notes.md", "tab reference")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Check @\"Release notes.md\"")
	writeTerminalInput(t, session, "\ta:Mobile QA")
	waitForVisibleTerminalText(t, session, "❯ a:Mobile QA")
	writeTerminalInput(t, session, "\tReview @设")
	waitForVisibleTerminalText(t, session, "Reply to Mobile QA", "❯ 文档/设计.md", "tab reference")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Review @设", "enter send")
	writeTerminalInput(t, session, "计")
	waitForVisibleTerminalText(t, session, "❯ 文档/设计.md", "tab reference")
	writeTerminalInput(t, session, "\tplease\r")
	waitForVisibleTerminalText(t, session, "❯ Review @文档/设计.md please", "input received")
	writeTerminalInput(t, session, "\x0e")
	waitForVisibleTerminalText(t, session, "Check @\"Release notes.md\"")
	writeTerminalInput(t, session, "now\r")
	waitForVisibleTerminalText(t, session, "3 idle", "agent dispatched")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("sessions = %+v, %v", page, err)
	}
	for _, item := range page.Items {
		if item.WorkspaceID != other.WorkspaceID {
			continue
		}
		snapshot, err := connection.ReadSessionTranscript(t.Context(), item.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := "Check @\"Release notes.md\" now"
		if item.ID == other.ID {
			want = "Review @文档/设计.md please"
		}
		if !slices.ContainsFunc(snapshot.Transcript(), func(block conversation.Block) bool {
			return block.Kind == conversation.BlockUser && block.Text == want
		}) {
			t.Fatalf("missing workspace reference %q in %v", want, snapshot.Transcript())
		}
	}
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveFilesOpenFromTheirLists(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	lines := slices.Repeat([]string{"filler"}, 300)
	lines[249] = "the needle"
	for name, contents := range map[string]string{"docs/guide.md": "GUIDE_TEXT", "long.txt": strings.Join(lines, "\n")} {
		path := filepath.Join(hosted.workspace, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A title arriving through the Session watch must not dismiss
	// a file list that is still on its way.
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 29}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	files := link.pause("files.list")
	writeTerminalInput(t, session, "/browse\r")
	waitForHeldRequest(t, files)
	current := readPTYSession(t, connection).Session()
	title := "Check the files"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: current.ID, Title: &title, Version: current.Version}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, title)
	close(files.resume)
	waitForVisibleTerminalText(t, session, "search files", "docs/", "long.txt")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Files in docs", "guide.md")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "GUIDE_TEXT", "b list")
	writeTerminalInput(t, session, "b")
	waitForVisibleTerminalText(t, session, "Files in docs", "guide.md")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Quick actions")
	writeTerminalInput(t, session, "/grep NEEDLE\r")
	waitForVisibleTerminalText(t, session, `1 match for "NEEDLE"`, "long.txt:250")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "250│ the needle")
	writeTerminalInput(t, session, "b")
	waitForVisibleTerminalText(t, session, `1 match for "NEEDLE"`)
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardCommandsFollowTheSelectedAgent(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	project := filepath.Join(hosted.workspace, "mobile")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	for directory, contents := range map[string]string{hosted.workspace: "ROOT_VERSION", project: "MOBILE_VERSION"} {
		if err := os.WriteFile(filepath.Join(directory, "plan.md"), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 29}, nil, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle")
	source := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "\x0e/cd missing\r")
	waitForVisibleTerminalText(t, session, "/missing:", "does not exist", "New agent in ")
	writeTerminalInput(t, session, "/cd mobile\r")
	waitForVisibleTerminalText(t, session, "Dispatch in mobile", "New agent in ")
	writeTerminalInput(t, session, "/rea")
	waitForVisibleTerminalText(t, session, "❯ /rea ", "❯ /read", "enter add arguments")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "❯ /read <path>[:line]", "tab list")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "enter run") {
		t.Fatal("the dashboard offered to run /read before it had a path")
	}
	writeTerminalInput(t, session, "@pl")
	waitForVisibleTerminalText(t, session, "/read @pl", "❯ plan.md", "tab path")
	writeTerminalInput(t, session, "\t\r")
	waitForVisibleTerminalText(t, session, "plan.md", "1 line", "MOBILE_VERSION")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Dispatch in mobile")
	writeTerminalInput(t, session, "/rename Wrong target\r")
	waitForVisibleTerminalText(t, session, "/rename is not available", "/rename Wrong target")
	writeTerminalInput(t, session, "\x15/usage\r")
	waitForVisibleTerminalText(t, session, "Runtime usage", "Runtime total")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Dispatch in mobile")
	writeTerminalInput(t, session, "Mobile run\r")
	waitForVisibleTerminalText(t, session, "2 idle", "agent dispatched")
	writeTerminalInput(t, session, "\ta:Mobile run")
	waitForVisibleTerminalText(t, session, "❯ a:Mobile run")
	writeTerminalInput(t, session, "\t/read plan.md\r")
	waitForVisibleTerminalText(t, session, "plan.md", "1 line", "MOBILE_VERSION")
	writeTerminalInput(t, session, "\x1b")
	// Automatic naming can finish after the Run. The editor submits
	// the Session version it saw when it opened.
	waitForVisibleTerminalText(t, session, "Reply to "+runtimefixture.MaintenanceReply)
	writeTerminalInput(t, session, "/help\r")
	waitForVisibleTerminalText(t, session, "Agent commands", "search commands")
	writeTerminalInput(t, session, "rename")
	waitForVisibleTerminalText(t, session, "❯ rename")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Rename session", "Mobile run", runtimefixture.MaintenanceReply, "enter rename")
	writeTerminalInput(t, session, "Phone QA\r")
	waitForVisibleTerminalText(t, session, "Reply to Phone QA")
	writeTerminalInput(t, session, "/pin\r")
	waitForVisibleTerminalText(t, session, "* Phone QA")
	writeTerminalInput(t, session, "retain this draft\x10")
	waitForVisibleTerminalText(t, session, "Agent commands", "search commands")
	writeTerminalInput(t, session, "detach")
	waitForVisibleTerminalText(t, session, "❯ detach")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "finish the current draft", "retain this draft")
	writeTerminalInput(t, session, "\x15/unknown-dispatch\r")
	waitForVisibleTerminalText(t, session, "unknown command", "❯ /unknown-dispatch")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("sessions = %+v, %v", page, err)
	}
	for _, item := range page.Items {
		snapshot, err := connection.GetSession(t.Context(), item.ID)
		if err != nil {
			t.Fatal(err)
		}
		if item.ID == source.ID {
			if item.Title != source.Title || item.Preferences.Favorite || len(snapshot.Items.Runs) != 0 {
				t.Fatalf("dashboard command changed foreground session: %+v", snapshot)
			}
		} else if item.Title != "Phone QA" || !item.Preferences.Favorite || len(snapshot.Items.Runs) != 1 {
			t.Fatalf("agent command missed its target: %+v", snapshot)
		}
	}
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardActionsDoNotWaitForEachOther(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 29}, nil, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle")
	current := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "\x0eCheck the phone\r")
	waitForVisibleTerminalText(t, session, "2 idle", "agent dispatched")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil {
		t.Fatal(err)
	}
	agent := slices.IndexFunc(page.Items, func(item conversation.Card) bool { return item.ID != current.ID })
	writeTerminalInput(t, session, "\ta:Check the phone")
	waitForVisibleTerminalText(t, session, "❯ a:Check the phone", runtimefixture.MaintenanceReply)
	rename := &heldRequest{method: "sessions.update", arrived: make(chan struct{})}
	link.holding.Store(rename)
	writeTerminalInput(t, session, "\t/rename Phone QA\r")
	waitForHeldRequest(t, rename)
	writeTerminalInput(t, session, "/pin\r")
	waitForVisibleTerminalText(t, session, "● * "+runtimefixture.MaintenanceReply)
	writeTerminalInput(t, session, "then the tablet\r")
	finished := waitForFinishedRuns(t, connection, page.Items[agent].ID, 2)
	if prompts := submittedUserTexts(finished); !finished.Info.Preferences.Favorite || !slices.Equal(prompts, []string{"Check the phone", "then the tablet"}) {
		t.Fatalf("agent after a pin and a reply = %+v, prompts %q", finished.Session(), prompts)
	}
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardRecoversAMissingImageBeforeDispatch(t *testing.T) {
	requirePTY(t)
	provider := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(provider.Close)
	dir := t.TempDir()
	hosted := hostedTestRuntime{workspace: dir, remote: runtimefixture.StartService(t, dir, terminalTestEnvironment(t, map[string]string{
		"FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": provider.URL,
	})).RemoteConfig}
	pixel, err := base64.StdEncoding.DecodeString(transparentPixel)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "diagram.png")
	if err := os.WriteFile(path, pixel, 0o600); err != nil {
		t.Fatal(err)
	}
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 27}, nil, "--cwd", dir, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	source := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "\x0e/attach diagram.png\r")
	waitForVisibleTerminalText(t, session, "attached diagram.png", "image/png")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "Review diagram\r")
	waitForVisibleTerminalText(t, session, "could not start the agent, ctrl+y to review it", "could not attach diagram.png")
	if current := readPTYSession(t, connection); current.Info.ID != source.ID || len(current.Items.Runs) != 0 {
		t.Fatal("dispatched partial input without the required image")
	}
	if err := os.WriteFile(path, pixel, 0o600); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\t\x19")
	waitForVisibleTerminalText(t, session, "Pending new agents", "Review diagram")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Send the original prompt again?", "diagram.png")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "agent dispatched", "2 idle")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("sessions after retry = %+v, %v", page, err)
	}
	for _, item := range page.Items {
		if item.ID == source.ID {
			continue
		}
		snapshot, err := connection.ReadSessionTranscript(t.Context(), item.ID)
		if err != nil || len(snapshot.Items.Runs) != 1 || !slices.ContainsFunc(snapshot.Transcript(), func(block conversation.Block) bool {
			return block.Kind == conversation.BlockUser && block.Text == "Review diagram" &&
				len(block.Images) == 1 && bytes.Equal(block.Images[0].Data, pixel)
		}) {
			t.Fatalf("missing or duplicated recovered image in %s: %v", item.ID, err)
		}
	}
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardStartsInAnotherWorkspaceAndKeepsTheCurrentDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	project := filepath.Join(hosted.workspace, "mobile")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	other, err := connection.CreateSession(t.Context(), project)
	if err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 27}, nil, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle")
	writeTerminalInput(t, session, "\x0c")
	waitForVisibleTerminalText(t, session, "Workspaces", "mobile")
	writeTerminalInput(t, session, "mobile")
	waitForVisibleTerminalText(t, session, "❯ mobile", "❯   mobile", "1 session")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "New agent in ", "Dispatch in mobile")
	writeTerminalInput(t, session, "review layout\r")
	waitForVisibleTerminalText(t, session, "2 idle", "agent dispatched")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 3 || !slices.ContainsFunc(page.Items, func(item conversation.Card) bool {
		return item.ID != other.ID && item.WorkspaceID == other.WorkspaceID
	}) {
		t.Fatalf("new workspace agent = %+v, %v", page, err)
	}
	current := page.Items[slices.IndexFunc(page.Items, func(item conversation.Card) bool { return item.WorkspaceID != other.WorkspaceID })]
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	writeTerminalInput(t, session, "preserve me\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	writeTerminalInput(t, session, "id:"+current.ID[:12])
	waitForVisibleTerminalText(t, session, "❯ id:"+current.ID[:12], "Reply to ", "current")
	writeTerminalInput(t, session, "\treview desktop\r")
	waitForVisibleTerminalText(t, session, "❯ review desktop", "input received")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "❯ preserve me", "review desktop")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardDispatchesIntoAnIsolatedGitWorktree(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	for _, args := range [][]string{
		{"init", "--quiet", "--template=", "--initial-branch=main"},
		{"commit", "--quiet", "--allow-empty", "-m", "initial"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{
			"-c", "user.name=Worktree Fixture", "-c", "user.email=fixture@example.test",
			"-c", "core.hooksPath=" + os.DevNull, "-c", "commit.gpgSign=false",
		}, args...)...)
		cmd.Dir = hosted.workspace
		cmd.Env = terminalTestEnvironment(t, map[string]string{"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.DevNull})
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("prepare test repository: %v, %s", err, output)
		}
	}
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 26}, nil, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle")
	writeTerminalInput(t, session, "\x17")
	waitForVisibleTerminalText(t, session, "Task worktrees", "New worktree from HEAD")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Create a worktree from HEAD?")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "worktree ready", "New agent in ")
	writeTerminalInput(t, session, "review isolated\r")
	waitForVisibleTerminalText(t, session, "agent dispatched", "2 idle")
	catalog, err := connection.ListTaskWorktrees(t.Context(), hosted.workspace)
	if err != nil || len(catalog.Tasks) != 1 {
		t.Fatalf("task worktrees = %+v, %v", catalog, err)
	}
	task := catalog.Tasks[0]
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 2 || task.Workspace.ID == catalog.Source.ID ||
		!slices.ContainsFunc(page.Items, func(item conversation.Card) bool {
			return item.Workspace.Path == task.Workspace.Path && item.Activity == protocol.SessionStatusIdle
		}) {
		t.Fatalf("isolated agent = %+v, task = %+v, %v", page, task, err)
	}
	writeTerminalInput(t, session, "\x17")
	waitForVisibleTerminalText(t, session, "Task worktrees", "Worktree ·", "Source ·")
	writeTerminalInput(t, session, "Source")
	waitForVisibleTerminalText(t, session, "❯ Source  ", "Source ·")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Dispatch in "+filepath.Base(catalog.Source.Path))
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardReviewsWaitingChildrenWithoutAttaching(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 108, Rows: 29}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	source := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "untouched draft\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard")
	writeTerminalInput(t, session, "\x07\x0eexercise interrupt review\r")
	waitForVisibleTerminalText(t, session, "1 waiting")
	writeTerminalInput(t, session, "\t\x1b[1;5H")
	waitForVisibleTerminalText(t, session, "tab review", "Approve shell for Review command", "$ printf original", "Question from Review questions")
	if err := session.Resize(ptytest.Size{Cols: 46, Rows: 17}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "tab review", "$ printf original", "Question from Review questions")
	if err := session.Resize(ptytest.Size{Cols: 16, Rows: 8}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "tab review", "Question", "High risk")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "enter submit")
	if err := session.Resize(ptytest.Size{Cols: 108, Rows: 29}); err != nil {
		t.Fatal(err)
	}
	form := waitForVisibleTerminalText(t, session, "enter submit", "esc dashboard")
	if strings.Contains(strings.Join(form.Rows(), "\n"), "tab review") {
		t.Fatal("the dashboard still offers Tab to open a review while the form owns the keyboard")
	}
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "1 waiting", "tab review")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("agent list = %+v, %v", page, err)
	}
	var target conversation.View
	for _, item := range page.Items {
		if item.ID == source.ID {
			continue
		}
		target, err = connection.GetSession(t.Context(), item.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	root, ok := target.ActiveRun()
	if !ok || len(target.Interrupts) != 2 {
		t.Fatalf("leaving the form changed pending decisions: %+v", target)
	}
	writeTerminalInput(t, session, "\t")
	answerPTYReview(t, session, target.Interrupts, false)
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "review completed", "2 idle")
	finished, err := connection.GetRun(t.Context(), protocol.GetRunRequest{SessionKey: target.Info.Key(), RunID: root.ID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("reviewed root = %+v, %v", finished, err)
	}
	for _, item := range target.Interrupts {
		target := item.Target()
		blocks, err := connection.ReadRunTranscript(t.Context(), target.SessionKey, target.RunID)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(blocks, func(block conversation.Block) bool {
			if _, approval := item.(conversation.Approval); approval {
				return block.Tool != nil && block.Tool.Name == "shell" && strings.Contains(block.Tool.Output, "original")
			}
			return block.ID == target.ItemID && reviewedChoices(block, "Unit")
		}) {
			t.Fatalf("missing reviewed decision for %T: %+v", item, blocks)
		}
	}
	writeTerminalInput(t, session, "\x0eexercise the question branch\r")
	waitForVisibleTerminalText(t, session, "1 waiting", "2 idle")
	writeTerminalInput(t, session, "\t\x1b[1;5H")
	waitForVisibleTerminalText(t, session, "❯ exercise the question branch", "awaiting your answer", "ctrl+x stop")
	reads := link.runReads.Load()
	writeTerminalInput(t, session, "\x18")
	waitForVisibleTerminalText(t, session, "Stop this run?", "● Cancel")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "3 idle", "canceled", "Not answered")
	if extra := link.runReads.Load() - reads; extra != 0 {
		t.Fatalf("stopping the previewed Run made %d extra Run reads", extra)
	}
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "❯ untouched draft")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardPreservesPendingFollowUps(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 97, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "check the release\r")
	waitForVisibleTerminalText(t, session, "Inspecting")
	connection := observePTYRuntime(t, hosted.remote)
	source := readPTYSession(t, connection).Session()
	other, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	title := "Release notes"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: other.ID, Title: &title, Version: other.Version}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "then document it\r")
	waitForVisibleTerminalText(t, session, "1 queued")
	writeTerminalInput(t, session, "/dashboard\r")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 running", "1 idle")
	writeTerminalInput(t, session, "\x1b[B")
	waitForVisibleTerminalText(t, session, "No runs yet", "1 running", "1 idle")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, title, "Ask flame")
	close(resume)
	waitForFinishedRuns(t, connection, source.ID, 2)
	writeTerminalInput(t, session, "/dashboard\r")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "2 idle")
	writeTerminalInput(t, session, "\x1b[A")
	waitForVisibleTerminalText(t, session, "❯ then document it", "2 idle")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "❯ then document it", "completed", "tab read")
	for id, count := range map[string]int{source.ID: 2, other.ID: 0} {
		snapshot, err := connection.GetSession(t.Context(), id)
		if err != nil || len(snapshot.Items.Runs) != count {
			t.Fatalf("runs for %s = %v, %v", id, snapshot.Items.Runs, err)
		}
		for _, run := range snapshot.Items.Runs {
			if run.Status != protocol.RunStatusFinished || run.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("prompt advertised readiness before follow-up settled: %+v", run)
			}
		}
	}
	quitInteractiveSession(t, session)
}

func dictationEnvironment(t *testing.T) map[string]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "speech to text")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nwhile read -r line; do :; done\nprintf '你好 world\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_VOICE_COMMAND": path,
	}
}

func clickTerminalLabel(t *testing.T, session *ptytest.Session, screen *ptytest.Screen, label string) {
	t.Helper()
	writeTerminalInput(t, session, terminalClickSequence(t, screen, label))
}

func terminalClickSequence(t *testing.T, screen *ptytest.Screen, label string) string {
	t.Helper()
	x, y := terminalLabelCell(t, screen, label)
	return fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y)
}

func hoverTerminalLabel(t *testing.T, session *ptytest.Session, screen *ptytest.Screen, label string) {
	t.Helper()
	x, y := terminalLabelCell(t, screen, label)
	writeTerminalInput(t, session, fmt.Sprintf("\x1b[<35;%d;%dM", x, y))
}

func terminalRowsBelow(t *testing.T, screen *ptytest.Screen) int {
	t.Helper()
	for _, row := range screen.Rows() {
		fields := strings.Fields(row)
		if i := slices.Index(fields, "below"); i > 0 {
			rows, err := strconv.Atoi(fields[i-1])
			if err != nil {
				t.Fatal(err)
			}
			return rows
		}
	}
	t.Fatalf("no count of rows below the window:\n%s", strings.Join(screen.Rows(), "\n"))
	return 0
}

func terminalLabelCell(t *testing.T, screen *ptytest.Screen, label string) (x, y int) {
	t.Helper()
	for y, row := range screen.Rows() {
		if before, _, found := strings.Cut(row, label); found {
			return text.Width(before) + 1, y + 1
		}
	}
	t.Fatalf("no visible cell for %q", label)
	return 0, 0
}

func TestInteractiveAttachmentRetryKeepsThePathInReach(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	local := t.TempDir()
	folder := strings.Repeat("archive-current-directory/", 14)
	if err := os.MkdirAll(filepath.Join(local, folder), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, folder, "核对日志-末尾.md"), []byte("LOCAL_LOG"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 65, Rows: 13}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "\x1b[200~/attach "+folder+"核对日志-末尾.mz\x1b[201~")
	waitForVisibleTerminalText(t, s, "/核对日志-末尾.mz", "enter run")
	writeTerminalInput(t, s, "\r")
	// The warning takes another row. The path must stay visible in the editor.
	waitForVisibleTerminalText(t, s, "no such file or directory", "/核对日志-末尾.mz", "enter run")
	writeTerminalInput(t, s, "\x7fd\r")
	waitForVisibleTerminalText(t, s, "@…/archive-current-directory/核对日志-末尾.md", "1 attachment", "enter send")
	writeTerminalInput(t, s, "Verify filed\x1b[1;2D\x13")
	waitForVisibleTerminalText(t, s, "1 stashed", "Ask flame")
	writeTerminalInput(t, s, "\x13s")
	waitForVisibleTerminalText(t, s, "核对日志-末尾.md Verify files", "1 attachment")
	view := submitPTYTurn(t, s, observePTYRuntime(t, hosted.remote), 1)
	requireStoredAttachments(t, hosted.remote, view.Info.ID, "LOCAL_LOG")
	quitInteractiveSession(t, s)
}

func TestInteractiveAttachmentCompletionUndoesToTheOriginalQuery(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "brief.md"), []byte("document"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 24}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "see @br")
	candidates := waitForVisibleTerminalText(t, session, "see @br", "tab attach", "❯ brief.md")
	clickTerminalLabel(t, session, candidates, "brief.md")
	waitForVisibleTerminalText(t, session, "attached brief.md", "see @brief.md")
	writeTerminalInput(t, session, "\x1f!")
	waitForVisibleTerminalText(t, session, "see @br!")
	writeTerminalInput(t, session, "\x7f")
	waitForVisibleTerminalText(t, session, "see @br", "tab attach", "❯ brief.md")
	writeTerminalInput(t, session, "\x1b[13;5u")
	waitForVisibleTerminalText(t, session, "see @brief.md", "1 attachment", "enter send")
	writeTerminalInput(t, session, "原文\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "原文", "esc deselect")
	writeTerminalInput(t, session, "\x1b[13;5u改写")
	waitForVisibleTerminalText(t, session, "改写", "1 attachment", "enter send")
	view := submitPTYTurn(t, session, observePTYRuntime(t, hosted.remote), 1)
	if prompts := submittedUserTexts(view); !slices.Equal(prompts, []string{"see 原\n改写"}) {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	requireStoredAttachments(t, hosted.remote, view.Info.ID, "document")
	quitInteractiveSession(t, session)
}

func TestInteractiveReadCompletesAWorkspacePathBesideAnAttachment(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	local := t.TempDir()
	for file, content := range map[string]string{
		filepath.Join(local, "brief.md"):           "LOCAL_BRIEF",
		filepath.Join(local, "plan.md"):            "LOCAL_PLAN",
		filepath.Join(hosted.workspace, "plan.md"): "WORKSPACE_PLAN",
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 24}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "@br")
	waitForVisibleTerminalText(t, s, "❯ brief.md", "tab attach")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "attached brief.md", "@brief.md")

	// A full-width space separates the command from its path.
	writeTerminalInput(t, s, "/read\u3000@pl")
	screen := waitForVisibleTerminalText(t, s, "@pl", "❯ plan.md")
	if !strings.Contains(strings.Join(screen.Rows(), "\n"), "tab path") {
		t.Fatalf("the composer does not offer to complete a path:\n%s", strings.Join(screen.Rows(), "\n"))
	}
	writeTerminalInput(t, s, "\t\r")
	waitForVisibleTerminalText(t, s, "plan.md", "WORKSPACE_PLAN")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "@brief.md", "enter send")
	writeTerminalInput(t, s, "Review the brief\r")
	waitForVisibleTerminalText(t, s, "input received", "completed")
	view := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	requireStoredAttachments(t, hosted.remote, view.Info.ID, "LOCAL_BRIEF")
	quitInteractiveSession(t, s)
}

func TestInteractiveAttachmentsComeFromTheProjectOfTheSession(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	project := t.TempDir()
	for name, content := range map[string]string{
		filepath.Join(hosted.workspace, "plan.md"): "FIRST_PLAN",
		filepath.Join(project, "docs", "plan.md"):  "PROJECT_PLAN",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 28}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "@plan")
	waitForVisibleTerminalText(t, session, "❯ plan.md", "tab attach")
	opening, release := link.holdReply(t, "sessions.create")
	writeTerminalInput(t, session, "\x15/workspace "+project+"\r")
	waitForHeldRequest(t, opening)
	writeTerminalInput(t, session, "Check @plan")
	waitForVisibleTerminalText(t, session, "❯ Check @plan", "❯ plan.md", "tab attach")
	release()
	waitForVisibleTerminalText(t, session, "❯ Check @plan", "❯ docs/plan.md", "tab attach")
	writeTerminalInput(t, session, "\t\r")
	waitForVisibleTerminalText(t, session, "input received", "completed")
	page, err := observePTYRuntime(t, hosted.remote).ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil {
		t.Fatal(err)
	}
	current := slices.IndexFunc(page.Items, func(session conversation.Card) bool {
		return filepath.Base(session.Workspace.Path) == filepath.Base(project)
	})
	if current < 0 {
		t.Fatalf("no session of the other project: %+v", page.Items)
	}
	requireStoredAttachments(t, hosted.remote, page.Items[current].ID, "PROJECT_PLAN")
	quitInteractiveSession(t, session)
}

func TestInteractiveAgentDashboardEditsLocalFilesAndDictationWithoutSending(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	local := t.TempDir()
	for _, filename := range []string{"brief notes.md", "extra.txt"} {
		if err := os.WriteFile(filepath.Join(local, filename), []byte("attachment contents"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connection := observePTYRuntime(t, hosted.remote)
	config := filepath.Join(t.TempDir(), "cli.yaml")
	if err := os.WriteFile(config, []byte("keys:\n  new-session: ['f2 f3', 'ctrl+n']\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 101, Rows: 25}, dictationEnvironment(t), "--config", config, "--cwd", local, "dashboard")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle")
	writeTerminalInput(t, session, "/att")
	waitForVisibleTerminalText(t, session, "/att ", "/attach", "enter run")
	writeTerminalInput(t, session, "\t@extra")
	waitForVisibleTerminalText(t, session, "@extra", "Files in "+filepath.Base(local), "❯ extra.txt", "tab path")
	writeTerminalInput(t, session, "\t")
	completed := waitForVisibleTerminalText(t, session, "/attach extra.txt", "enter run")
	if strings.Contains(strings.Join(completed.Rows(), "\n"), "send and open") {
		t.Fatal("the dashboard offered to send a local command as a message")
	}
	writeTerminalInput(t, session, "\x15\x0e/attach\r")
	waitForVisibleTerminalText(t, session, "Attach local file", "brief notes.md", "extra.txt")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "New agent in ", "tab list")
	writeTerminalInput(t, session, "Review \x0f")
	waitForVisibleTerminalText(t, session, "Attach local file", "search the files in "+filepath.Base(local))
	writeTerminalInput(t, session, "brf")
	waitForVisibleTerminalText(t, session, "❯ brf", "❯ brief notes.md")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "attached brief notes.md", "Review @brief notes.md")
	const f8 = "\x1b[19~"
	writeTerminalInput(t, session, f8)
	waitForVisibleTerminalText(t, session, "Listening", "esc discard")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Review @brief notes.md 你好 world")
	writeTerminalInput(t, session, "\t\t/voice\r")
	waitForVisibleTerminalText(t, session, "Listening")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Reply to ", "enter open")
	if snapshot := readPTYSession(t, connection); len(snapshot.Items.Runs) != 0 {
		t.Fatalf("draft editing sent a prompt: %+v", snapshot)
	}
	const newAgent = "\x1bOQ\x1bOR"
	writeTerminalInput(t, session, newAgent)
	waitForVisibleTerminalText(t, session, "New agent in ", "Review @brief notes.md 你好 world")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "f2 f3 new")
	writeTerminalInput(t, session, newAgent+"\x1f")
	waitForVisibleTerminalText(t, session, "New agent in ", "Review @brief notes.md 你好 world")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "2 idle", "agent dispatched")
	writeTerminalInput(t, session, "/history\r")
	waitForVisibleTerminalText(t, session, "Prompt history", "Review 你好 world", "@brief notes.md")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "New agent in ", "enter send", "@brief notes.md", "Review 你好 world")
	writeTerminalInput(t, session, "\x1c")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	quitInteractiveSession(t, session)
}

func TestInteractiveVoiceEditsTheDraftOnlyAfterRecognition(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 99, Rows: 22}, dictationEnvironment(t))
	waitForVisibleTerminalText(t, session, "Ask flame")
	const f8 = "\x1b[19~"
	writeTerminalInput(t, session, "before !\x1b[D"+f8)
	waitForVisibleTerminalText(t, session, "Listening", "esc discard")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "❯ before !", "enter send")
	writeTerminalInput(t, session, f8)
	waitForVisibleTerminalText(t, session, "Listening")
	writeTerminalInput(t, session, f8)
	waitForVisibleTerminalText(t, session, "❯ before 你好 world!")
	writeTerminalInput(t, session, "\x1f")
	waitForVisibleTerminalText(t, session, "❯ before !")
	writeTerminalInput(t, session, "\x00")
	waitForVisibleTerminalText(t, session, "Listening")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "❯ before !", "enter send")
	writeTerminalInput(t, session, "\x13/voice\r")
	waitForVisibleTerminalText(t, session, "Listening")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "❯ 你好 world")
	if snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote)); len(snapshot.Items.Runs) != 0 {
		t.Fatal("dictation submitted a Run without the user's send gesture")
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "completed")
	quitInteractiveSession(t, session)
}

func TestInteractiveVoiceFailurePreservesDraftDuringRun(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	path := filepath.Join(t.TempDir(), "speech")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'partial answer'\nexit 7\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 93, Rows: 22}, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_VOICE_COMMAND": path,
	})
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect\r")
	waitForVisibleTerminalText(t, session, "Inspecting")
	writeTerminalInput(t, session, "original\x1b[19~")
	waitForVisibleTerminalText(t, session, "dictation failed", "❯ original")
	close(resume)
	waitForVisibleTerminalText(t, session, "All clear", "❯ original", "enter send")
	// The dictation error has the status line. Read the Run outcome from Runtime.
	snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if root, ok := snapshot.LatestRun(); !ok || root.Outcome == nil || root.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run during failed dictation = %+v", root)
	}
	writeTerminalInput(t, session, " draft")
	waitForVisibleTerminalText(t, session, "❯ original draft")
	quitInteractiveSession(t, session)
}

func TestInteractiveModelFailureKeepsTheDiagnosticAndDraftSeparate(t *testing.T) {
	hosted := startPTYRuntime(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"Request declined","code":"invalid_request_error"}}`)
	})
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 40, Rows: 12}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "review the changes\r")
	waitForVisibleTerminalText(t, session, "did not accept", "up reuse prompt")
	writeTerminalInput(t, session, "\x1b[A")
	waitForVisibleTerminalText(t, session, "❯ review the changes", "enter send")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Ask flame", "up reuse prompt")
	if err := session.Resize(ptytest.Size{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "Follow up!\x1b[D\x10")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "status")
	waitForVisibleTerminalText(t, session, "❯ status", "❯ /status", "See errors, model and approvals")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Status", "Last run · failed", protocol.ProblemProviderRejected, "Approval mode", "esc close")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Follow up!", "did not accept", "enter send")
	writeTerminalInput(t, session, " here")
	resumed := waitForVisibleTerminalText(t, session, "Follow up here!", "review the changes")
	if strings.Contains(strings.Join(resumed.Rows(), "\n"), protocol.ProblemProviderRejected) {
		t.Fatal("the status report leaked into the conversation")
	}
	snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if len(snapshot.Items.Runs) != 1 || snapshot.Items.Runs[0].Outcome.Kind != runoutcome.Failed {
		t.Fatalf("reading the error changed the run: %+v", snapshot.Items.Runs)
	}
	quitInteractiveSession(t, session)
}

// breakableConnection stands between a terminal and its Runtime.
type breakableConnection struct {
	server       *httptest.Server
	away         atomic.Bool
	losing       atomic.Pointer[lostRequest]
	holding      atomic.Pointer[heldRequest]
	commandReads atomic.Int32
	sessionReads atomic.Int32
	runReads     atomic.Int32
}

// Pause either dispatch or the reply. Without either gate, wait for cancellation.
type heldRequest struct {
	method  string
	arrived chan struct{}
	resume  chan struct{}
	release <-chan struct{}
}

func (b *breakableConnection) holdReply(t *testing.T, method string) (*heldRequest, func()) {
	t.Helper()
	release := make(chan struct{})
	held := &heldRequest{method: method, arrived: make(chan struct{}), release: release}
	b.holding.Store(held)
	resume := sync.OnceFunc(func() { close(release) })
	t.Cleanup(resume)
	return held, resume
}

func (b *breakableConnection) pause(method string) *heldRequest {
	held := &heldRequest{method: method, arrived: make(chan struct{}), resume: make(chan struct{})}
	b.holding.Store(held)
	return held
}

func waitForHeldRequest(t *testing.T, held *heldRequest) {
	t.Helper()
	select {
	case <-held.arrived:
	case <-time.After(30 * time.Second):
		t.Fatalf("the terminal never called %s", held.method)
	}
}

type lostRequest struct {
	method string
	// delivered loses only the answer.
	delivered bool
}

func breakConnection(t *testing.T, hosted *hostedTestRuntime) *breakableConnection {
	t.Helper()
	target, err := url.Parse(hosted.remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) }}
	connection := &breakableConnection{}
	connection.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.Header.Get("X-Method")
		if r.Method == http.MethodPost && r.URL.Path == "/content" {
			method = "content.stage"
		}
		switch method {
		case "commands.get":
			connection.commandReads.Add(1)
		case "sessions.get", "sessions.snapshot":
			connection.sessionReads.Add(1)
		case "runs.get":
			connection.runReads.Add(1)
		}
		if held := connection.holding.Load(); held != nil && held.method == method && connection.holding.CompareAndSwap(held, nil) {
			if held.resume != nil {
				close(held.arrived)
				select {
				case <-held.resume:
					proxy.ServeHTTP(w, r)
				case <-r.Context().Done():
				case <-t.Context().Done():
				}
				return
			}
			if held.release == nil {
				// The server notices a client that leaves only once the body is read.
				_, _ = io.Copy(io.Discard, r.Body)
				close(held.arrived)
				<-r.Context().Done()
				return
			}
			// The watch can close the request before the reply reaches this proxy.
			close(held.arrived)
			delayed := proxy
			delayed.ModifyResponse = func(reply *http.Response) error {
				select {
				case <-held.release:
					return nil
				case <-reply.Request.Context().Done():
					return reply.Request.Context().Err()
				}
			}
			delayed.ServeHTTP(w, r)
			return
		}
		lost := connection.losing.Load()
		if lost != nil && lost.method == method && connection.losing.CompareAndSwap(lost, nil) {
			if lost.delivered {
				proxy.ServeHTTP(httptest.NewRecorder(), r)
			}
			connection.away.Store(true)
			go connection.server.CloseClientConnections()
		}
		if connection.away.Load() {
			panic(http.ErrAbortHandler)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(connection.server.Close)
	hosted.remote.Endpoint = connection.server.URL
	return connection
}

func (b *breakableConnection) sever() {
	b.away.Store(true)
	b.server.CloseClientConnections()
}

func attachBrief(t *testing.T, hosted hostedTestRuntime, session *ptytest.Session) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(hosted.workspace, "brief.txt"), []byte("Release brief"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "/attach brief.txt\r")
	waitForVisibleTerminalText(t, session, "attached brief.txt", "@brief.txt")
}

func replaceBrief(t *testing.T, hosted hostedTestRuntime) {
	t.Helper()
	revised := filepath.Join(hosted.workspace, "revised.txt")
	if err := os.WriteFile(revised, []byte("Changed brief"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(revised, filepath.Join(hosted.workspace, "brief.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestInteractiveApprovalAndCompletionPrecedeTheStartReceipt(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeDelegatedApproval)
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 28}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	id := readPTYSession(t, observer).Info.ID
	held, release := link.holdReply(t, "runs.start")
	writeTerminalInput(t, session, runtimefixture.ChildApprovalProbe+"\r")
	waitForHeldRequest(t, held)
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "● 1. Allow once")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "child complete", "completed", "tab read")
	if shown := strings.Join(screen.Rows(), "\n"); strings.Count(shown, "❯ "+runtimefixture.ChildApprovalProbe) != 1 {
		t.Fatalf("the committed opening did not replace its echo exactly once:\n%s", shown)
	}
	const followUp = "record the decision"
	writeTerminalInput(t, session, followUp+"\r")
	waitForVisibleTerminalText(t, session, "1 queued", followUp)
	release()
	finished := waitForFinishedRuns(t, observer, id, 2)
	waitForVisibleTerminalText(t, session, "❯ "+followUp, "completed", "tab read")
	if got := submittedUserTexts(finished); !slices.Equal(got, []string{runtimefixture.ChildApprovalProbe, followUp}) {
		t.Fatalf("messages after the late Start receipt = %q", got)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveTimelineCanForkAfterTheStartReceipt(t *testing.T) {
	finish := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, finish))
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 28}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	id := readPTYSession(t, observer).Info.ID
	held, release := link.holdReply(t, "runs.start")
	const prompt = "check the release"
	writeTerminalInput(t, session, prompt+"\r")
	waitForHeldRequest(t, held)
	waitForVisibleTerminalText(t, session, "Inspecting", "f9 live")
	writeTerminalInput(t, session, "\x07")
	waitForVisibleTerminalText(t, session, "Timeline", prompt, "enter open")
	writeTerminalInput(t, session, "release")
	waitForVisibleTerminalText(t, session, "Timeline", "❯ release")
	close(finish)
	waitForFinishedRuns(t, observer, id, 1)
	screen := waitForVisibleTerminalText(t, session, "All clear", "Timeline", "❯ release")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "alt+f fork") {
		t.Fatal("timeline offered a fork before the start was acknowledged")
	}
	release()
	waitForVisibleTerminalText(t, session, "Timeline", "❯ release", "alt+f fork")
	writeTerminalInput(t, session, "\x1b[102;3:1u")
	waitForVisibleTerminalText(t, session, "forked the session")
	page, err := observer.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("sessions after fork = %d, %v", len(page.Items), err)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveStopPrecedesTheStartReceipt(t *testing.T) {
	finish := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, finish))
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	id := readPTYSession(t, observer).Info.ID
	held, release := link.holdReply(t, "runs.start")
	writeTerminalInput(t, session, "inspect the release\r")
	waitForHeldRequest(t, held)
	waitForVisibleTerminalText(t, session, "Inspecting", "ctrl+c stop")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Canceled", "tab read")
	stopped := waitForFinishedRuns(t, observer, id, 1)
	if latest, ok := stopped.LatestRun(); !ok || latest.Outcome == nil || latest.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("the visible Run was not canceled: %+v", latest)
	}
	close(finish)
	writeTerminalInput(t, session, "read the notes\r")
	waitForVisibleTerminalText(t, session, "1 queued", "read the notes")
	release()
	finished := waitForFinishedRuns(t, observer, id, 2)
	waitForVisibleTerminalText(t, session, "❯ read the notes", "All clear", "completed")
	if got := submittedUserTexts(finished); !slices.Equal(got, []string{"inspect the release", "read the notes"}) {
		t.Fatalf("messages after cancellation with a late Start receipt = %q", got)
	}
	quitInteractiveSession(t, session)
}

func TestInteractivePromptWaitsUntilTheRuntimeIsBack(t *testing.T) {
	for _, tt := range []struct {
		name string
		lost *lostRequest
	}{
		{name: "written_while_it_is_away"},
		{name: "lost_during_attachment_upload", lost: &lostRequest{method: "content.stage"}},
		{name: "uploaded_without_an_answer", lost: &lostRequest{method: "content.stage", delivered: true}},
		{name: "lost_on_its_way", lost: &lostRequest{method: "runs.start"}},
		{name: "sent_without_an_answer", lost: &lostRequest{method: "runs.start", delivered: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
			connection := observePTYRuntime(t, hosted.remote)
			link := breakConnection(t, &hosted)
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
			waitForVisibleTerminalText(t, session, "Ask flame")
			uploading := tt.lost != nil && tt.lost.method == "content.stage"
			if tt.lost == nil {
				link.sever()
				waitForVisibleTerminalText(t, session, "can't reach the Runtime, trying again")
			} else {
				if uploading {
					attachBrief(t, hosted, session)
				}
				link.losing.Store(tt.lost)
			}
			writeTerminalInput(t, session, "review the changes\r")
			waitForVisibleTerminalText(t, session, "review the changes", "can't reach the Runtime, trying again", "Ask flame")
			writeTerminalInput(t, session, "then update the notes\r")
			writeTerminalInput(t, session, "then tag the release\r")
			waitForVisibleTerminalText(t, session, "2 queued  then update the notes", "Ask flame")
			if uploading {
				replaceBrief(t, hosted)
			}
			link.away.Store(false)
			answered := waitForVisibleTerminalText(t, session, "❯ then tag the release", "completed", "tab read")
			if screen := strings.Join(answered.Rows(), "\n"); strings.Contains(screen, "can't reach the Runtime") {
				t.Fatalf("the terminal still reports the Runtime as lost:\n%s", screen)
			}
			want := []string{"review the changes", "then update the notes", "then tag the release"}
			finished := readPTYSession(t, connection)
			if uploading {
				requireStoredAttachments(t, hosted.remote, finished.Info.ID, "Release brief")
			}
			if prompts := submittedUserTexts(finished); !slices.Equal(prompts, want) {
				t.Fatalf("prompts sent after the connection returned = %q, want %q", prompts, want)
			}
			quitInteractiveSession(t, session)
		})
	}
}

func TestInteractiveClosedRequestsReleaseTheNextReview(t *testing.T) {
	for _, outcome := range []runoutcome.Kind{runoutcome.Completed, runoutcome.Canceled} {
		t.Run(string(outcome), func(t *testing.T) {
			hosted := startPTYRuntime(t, runtimefixture.ServeDelegatedApproval)
			observer := observePTYRuntime(t, hosted.remote)
			link := breakConnection(t, &hosted)
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 28}, nil, "--notifications=false")
			waitForVisibleTerminalText(t, session, "Ask flame")
			id := readPTYSession(t, observer).Info.ID
			writeTerminalInput(t, session, runtimefixture.ChildApprovalProbe+"\r")
			waitForVisibleTerminalText(t, session, "╭─ Approve ", "● 1. Allow once")
			var held *heldRequest
			var release func()
			if outcome == runoutcome.Completed {
				held, release = link.holdReply(t, "runs.respond")
			} else {
				held = &heldRequest{method: "runs.respond", arrived: make(chan struct{})}
				link.holding.Store(held)
			}
			writeTerminalInput(t, session, "\r")
			waitForHeldRequest(t, held)
			if outcome == runoutcome.Completed {
				waitForVisibleTerminalText(t, session, "child complete", "completed", "tab read")
			} else {
				writeTerminalInput(t, session, "\x03")
				waitForVisibleTerminalText(t, session, "Canceled", "tab read")
			}
			first := readPTYSession(t, observer)
			if root, ok := first.LatestRun(); !ok || root.Outcome == nil || root.Outcome.Kind != outcome {
				t.Fatalf("first Run with a delayed response = %+v", root)
			}
			const second = "another " + runtimefixture.ChildApprovalProbe
			writeTerminalInput(t, session, second+"\r")
			waitForVisibleTerminalText(t, session, "╭─ Approve ", "● 1. Allow once")
			if release != nil {
				release()
			}
			writeTerminalInput(t, session, "\r")
			finished := waitForFinishedRuns(t, observer, id, 2)
			if root, ok := finished.LatestRun(); !ok || root.Outcome == nil || root.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("next Run after the delayed response = %+v", root)
			}
			if got := submittedUserTexts(finished); !slices.Equal(got, []string{runtimefixture.ChildApprovalProbe, second}) {
				t.Fatalf("messages after the delayed response = %q", got)
			}
			waitForVisibleTerminalText(t, session, "❯ "+second, "completed", "tab read")
			quitInteractiveSession(t, session)
		})
	}
}

func TestInteractiveAnswerReachesItsRunAfterALostConnection(t *testing.T) {
	for _, tt := range []struct {
		name string
		lost lostRequest
	}{
		{"lost_on_its_way", lostRequest{method: "runs.respond"}},
		{"sent_without_an_answer", lostRequest{method: "runs.respond", delivered: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hosted := startPTYRuntime(t, runtimefixture.ServeDelegatedApproval)
			link := breakConnection(t, &hosted)
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
			waitForVisibleTerminalText(t, session, "Ask flame")
			writeTerminalInput(t, session, runtimefixture.ChildApprovalProbe+"\r")
			waitForVisibleTerminalText(t, session, "╭─ Approve ", "● 1. Allow once")
			link.losing.Store(&tt.lost)
			writeTerminalInput(t, session, "\r")
			waitForVisibleTerminalText(t, session, "can't reach the Runtime, trying again", "Ask flame")
			link.away.Store(false)
			waitForVisibleTerminalText(t, session, "child complete", "completed", "tab read")
			quitInteractiveSession(t, session)
		})
	}
}

func TestInteractiveAttachmentUploadKeepsTheSessionAndDraftLive(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	info := readPTYSession(t, observer).Info
	attachBrief(t, hosted, session)
	upload, release := link.holdReply(t, "content.stage")
	writeTerminalInput(t, session, "review the changes\r")
	waitForHeldRequest(t, upload)
	writeTerminalInput(t, session, "keep writing")
	waitForVisibleTerminalText(t, session, "❯ review the changes", "❯ keep writing")

	title := "Updated elsewhere"
	if _, err := observer.UpdateSession(t.Context(), conversation.UpdateSession{
		SessionID: info.ID, Version: info.Version, Title: &title,
	}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "Flame  "+title, "❯ review the changes", "❯ keep writing")
	replaceBrief(t, hosted)
	release()
	screen := waitForVisibleTerminalText(t, session, "input received", "completed", "❯ keep writing")
	if shown := strings.Join(screen.Rows(), "\n"); strings.Count(shown, "❯ review the changes") != 1 {
		t.Fatalf("the uploaded prompt did not replace its echo once:\n%s", shown)
	}
	requireStoredAttachments(t, hosted.remote, info.ID, "Release brief")
	if got := submittedUserTexts(readPTYSession(t, observer)); !slices.Equal(got, []string{"review the changes"}) {
		t.Fatalf("messages after the upload = %q", got)
	}
	quitInteractiveSession(t, session)
}

func TestDeletedSessionReturnsOnlyUnacceptedInputToTheEditor(t *testing.T) {
	for _, tc := range []struct {
		name, method      string
		accepted, writing bool
	}{
		{name: "upload", method: "content.stage"},
		{name: "start", method: "runs.start"},
		{name: "editing", method: "runs.start", writing: true},
		{name: "accepted", method: "runs.start", accepted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
			observer := observePTYRuntime(t, hosted.remote)
			link := breakConnection(t, &hosted)
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 26}, nil, "--notifications=false")
			waitForVisibleTerminalText(t, session, "Ask flame")
			source := readPTYSession(t, observer).Session()
			attachBrief(t, hosted, session)
			var held *heldRequest
			if tc.accepted {
				held, _ = link.holdReply(t, tc.method)
			} else {
				held = &heldRequest{method: tc.method, arrived: make(chan struct{})}
				link.holding.Store(held)
			}
			writeTerminalInput(t, session, "review the changes\r")
			waitForHeldRequest(t, held)
			want := []string{"❯ @brief.txt review the changes", "enter send"}
			if tc.accepted {
				waitForVisibleTerminalText(t, session, "input received", "completed", runtimefixture.MaintenanceReply)
				source = waitForFinishedRuns(t, observer, source.ID, 1).Session()
				want = []string{"Ask flame"}
			} else if tc.writing {
				writeTerminalInput(t, session, "keep this draft")
				waitForVisibleTerminalText(t, session, "❯ keep this draft", "enter queue")
				want = []string{"❯ keep this draft", "enter send"}
			}
			if err := observer.DeleteSession(t.Context(), source.Deletion()); err != nil {
				t.Fatal(err)
			}
			waitForVisibleTerminalText(t, session, append(want, "created another session")...)
			if tc.writing {
				writeTerminalInput(t, session, "\x1b[1;3A")
				waitForVisibleTerminalText(t, session, "History 1/1", "❯ @brief.txt review the changes")
			}
			replacement := readPTYSession(t, observer)
			if replacement.Info.ID == source.ID || len(replacement.Items.Runs) != 0 {
				t.Fatalf("replacement session = %s with %d runs", replacement.Info.ID, len(replacement.Items.Runs))
			}
			quitInteractiveSession(t, session)
		})
	}
}

func TestTakingBackAnUploadDoesNotReleaseTheFollowingPrompt(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "finish the first turn\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
	attachBrief(t, hosted, session)
	upload := &heldRequest{method: "content.stage", arrived: make(chan struct{})}
	link.holding.Store(upload)
	writeTerminalInput(t, session, "review the changes\r")
	waitForHeldRequest(t, upload)
	writeTerminalInput(t, session, "write release notes\r")
	waitForVisibleTerminalText(t, session, "1 queued", "write release notes", "Ask flame")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "❯ @brief.txt review the changes", "1 queued", "write release notes")
	quitInteractiveSession(t, session)
	if got := submittedUserTexts(readPTYSession(t, observer)); !slices.Equal(got, []string{"finish the first turn"}) {
		t.Fatalf("messages after taking back an upload = %q", got)
	}
}

func TestInteractiveOvertakenPromptKeepsTheUploadedFile(t *testing.T) {
	finish := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, finish))
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	source := readPTYSession(t, observer).Session()
	target, err := source.StartTarget()
	if err != nil {
		t.Fatal(err)
	}
	attachBrief(t, hosted, session)
	upload, release := link.holdReply(t, "content.stage")
	writeTerminalInput(t, session, "review the changes\r")
	waitForHeldRequest(t, upload)
	replaceBrief(t, hosted)
	_, err = observer.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "from another window"}},
	}).Begin(t.Context(), observer.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	release()
	waitForVisibleTerminalText(t, session, "❯ from another window", "1 queued", "review the changes")
	close(finish)
	finished := waitForFinishedRuns(t, observer, source.ID, 2)
	waitForVisibleTerminalText(t, session, "❯ review the changes", "All clear", "tab read")
	if got := submittedUserTexts(finished); !slices.Equal(got, []string{"from another window", "review the changes"}) {
		t.Fatalf("messages after the competing Run = %q", got)
	}
	requireStoredAttachments(t, hosted.remote, source.ID, "Release brief")
	quitInteractiveSession(t, session)
}

func TestInteractiveStopTakesBackAPromptTheRuntimeNeverSaw(t *testing.T) {
	for _, method := range []string{"content.stage", "runs.start"} {
		t.Run(method, func(t *testing.T) {
			hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
			connection := observePTYRuntime(t, hosted.remote)
			link := breakConnection(t, &hosted)
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
			waitForVisibleTerminalText(t, session, "Ask flame")
			draft := "❯ review the changes"
			if method == "content.stage" {
				attachBrief(t, hosted, session)
				draft = "❯ @brief.txt review the changes"
			}
			link.losing.Store(&lostRequest{method: method})
			writeTerminalInput(t, session, "review the changes\r")
			waitForVisibleTerminalText(t, session, "❯ review the changes", "can't reach the Runtime", "Ask flame")
			writeTerminalInput(t, session, "\x03")
			link.away.Store(false)
			waitForVisibleTerminalText(t, session, draft, "enter send")
			if method == "content.stage" {
				replaceBrief(t, hosted)
			}
			writeTerminalInput(t, session, " again\r")
			waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
			finished := readPTYSession(t, connection)
			if method == "content.stage" {
				requireStoredAttachments(t, hosted.remote, finished.Info.ID, "Changed brief")
			}
			if prompts := submittedUserTexts(finished); !slices.Equal(prompts, []string{"review the changes again"}) {
				t.Fatalf("prompts after the stop = %q", prompts)
			}
			quitInteractiveSession(t, session)
		})
	}
}

func TestInteractiveQueueWaitsForTheUserAfterAFailedRun(t *testing.T) {
	hosted, fail := startFailingPTYRuntime(t)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "check the release\r")
	waitForVisibleTerminalText(t, session, "❯ check the release", "ctrl+c stop")
	writeTerminalInput(t, session, "then document it\r")
	waitForVisibleTerminalText(t, session, "1 queued", "then document it")
	fail()
	waitForVisibleTerminalText(t, session, "The API key was rejected", "1 queued", "enter send now")
	writeTerminalInput(t, session, "check it again\r")
	finished := waitForFinishedRuns(t, connection, readPTYSession(t, connection).Info.ID, 3)
	waitForVisibleTerminalText(t, session, "❯ then document it", "completed", "tab read")
	want := []string{"check the release", "check it again", "then document it"}
	if prompts := submittedUserTexts(finished); !slices.Equal(prompts, want) {
		t.Fatalf("prompts = %q, want %q", prompts, want)
	}
	quitInteractiveSession(t, session)
}

func TestInteractivePromptWrittenWhileARunStopsGoesNext(t *testing.T) {
	hosted, _ := startFailingPTYRuntime(t)
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "check the release\r")
	waitForVisibleTerminalText(t, session, "❯ check the release", "working")
	writeTerminalInput(t, session, "then document it\r")
	waitForVisibleTerminalText(t, session, "1 queued", "then document it")
	link.losing.Store(&lostRequest{method: "runs.cancel"})
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "still trying to stop")
	writeTerminalInput(t, session, "read the notes instead\r")
	waitForVisibleTerminalText(t, session, "2 queued", "read the notes instead")
	link.away.Store(false)
	finished := waitForFinishedRuns(t, connection, readPTYSession(t, connection).Info.ID, 3)
	waitForVisibleTerminalText(t, session, "❯ then document it", "completed", "tab read")
	want := []string{"check the release", "read the notes instead", "then document it"}
	if prompts := submittedUserTexts(finished); !slices.Equal(prompts, want) {
		t.Fatalf("prompts = %q, want %q", prompts, want)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveQueueBehindAFailedRunWaitsInTheDashboard(t *testing.T) {
	hosted, fail := startFailingPTYRuntime(t)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "check the release\r")
	waitForVisibleTerminalText(t, session, "❯ check the release", "working")
	writeTerminalInput(t, session, "then document it\r")
	waitForVisibleTerminalText(t, session, "1 queued", "then document it")
	id := readPTYSession(t, connection).Info.ID
	writeTerminalInput(t, session, "/new\r")
	waitForVisibleTerminalText(t, session, "Quick actions")
	fail()
	waitForVisibleTerminalText(t, session, "1 session waiting")
	writeTerminalInput(t, session, "/dashboard\r")
	waitForVisibleTerminalText(t, session, "1 waiting", "failed  1 queued")
	writeTerminalInput(t, session, "\tcheck it again\r")
	finished := waitForFinishedRuns(t, connection, id, 3)
	waitForVisibleTerminalText(t, session, "2 idle", "❯ then document it")
	want := []string{"check the release", "check it again", "then document it"}
	if prompts := submittedUserTexts(finished); !slices.Equal(prompts, want) {
		t.Fatalf("prompts = %q, want %q", prompts, want)
	}
	quitInteractiveSession(t, session)
}

// startFailingPTYRuntime serves a model that refuses its first call when the
// test says so.
func startFailingPTYRuntime(t *testing.T) (hosted hostedTestRuntime, fail func()) {
	t.Helper()
	refused := make(chan struct{})
	var calls atomic.Int32
	hosted = startPTYRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			runtimefixture.ServeInteractiveModel(w, r)
			return
		}
		// The server notices a client that leaves only once the body is read.
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-refused:
			http.Error(w, `{"error":{"message":"invalid key"}}`, http.StatusUnauthorized)
		case <-r.Context().Done():
		}
	})
	return hosted, func() { close(refused) }
}

func TestInteractivePromptsShareTheSessionWatchAcrossRuns(t *testing.T) {
	hosted, fail := startFailingPTYRuntime(t)
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	reads := link.sessionReads.Load()
	writeTerminalInput(t, session, "check the release\r")
	waitForVisibleTerminalText(t, session, "❯ check the release", "ctrl+c stop")
	writeTerminalInput(t, session, "then document it\r")
	waitForVisibleTerminalText(t, session, "1 queued", "then document it")
	fail()
	// The generated title can advance the version after the failed Run.
	waitForVisibleTerminalText(t, session, "The API key was rejected", "enter send now", runtimefixture.MaintenanceReply)
	current := readPTYSession(t, connection).Session()
	title := "Release check"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: current.ID, Title: &title, Version: current.Version}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, title, "enter send now")
	writeTerminalInput(t, session, "\r")
	finished := waitForFinishedRuns(t, connection, current.ID, 2)
	waitForVisibleTerminalText(t, session, title, "❯ then document it", "completed", "tab read")
	if extra := link.sessionReads.Load() - reads; extra != 0 {
		t.Fatalf("a metadata change or Run triggered %d extra session reads", extra)
	}
	if prompts := submittedUserTexts(finished); !slices.Equal(prompts, []string{"check the release", "then document it"}) {
		t.Fatalf("prompts = %q", prompts)
	}
	quitInteractiveSession(t, session)
}

func holdRewrittenHistory(t *testing.T) (*runtimebinding.Connection, *breakableConnection, *ptytest.Session, protocol.SessionInfo) {
	t.Helper()
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "establish the original history\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
	previous := readPTYSession(t, connection).Info
	review, err := connection.ReviewRollback(t.Context(), previous.Key(), "", protocol.RollbackHistory)
	if err != nil {
		t.Fatal(err)
	}
	// The Runtime has replaced the history while its replacement is still in transit.
	replacement := &heldRequest{method: "sessions.watch", arrived: make(chan struct{})}
	link.holding.Store(replacement)
	if _, err := connection.RollbackSession(review).Begin(t.Context(), connection.NewCommand()); err != nil {
		t.Fatal(err)
	}
	waitForHeldRequest(t, replacement)
	return connection, link, session, previous
}

func TestInteractiveHistoryActionsStayWithTheDisplayedHistory(t *testing.T) {
	connection, link, session, previous := holdRewrittenHistory(t)
	reads := link.sessionReads.Load()
	for _, action := range []struct{ command, failure string }{
		{"/fork Unexpected copy", "could not fork the session"},
		{"/rollback all", "could not review the rollback"},
		{"/timeline", "could not read the timeline"},
	} {
		writeTerminalInput(t, session, action.command+"\r")
		waitForVisibleTerminalText(t, session, action.failure, "the conversation has changed in the meantime")
	}
	if extra := link.sessionReads.Load() - reads; extra != 0 {
		t.Fatalf("history actions issued %d additional session reads", extra)
	}
	current := readPTYSession(t, connection)
	if current.Info.ID != previous.ID || current.Info.HistoryID == previous.HistoryID || len(current.Items.Runs) != 0 {
		t.Fatalf("session = %+v with %d Runs, want only the empty replacement history", current.Info, len(current.Items.Runs))
	}
	quitInteractiveSession(t, session)
}

func TestInteractivePromptDoesNotCrossRewrittenHistory(t *testing.T) {
	connection, link, session, previous := holdRewrittenHistory(t)
	const prompt = "belongs to the history I saw"
	writeTerminalInput(t, session, prompt+"\r")
	waitForVisibleTerminalText(t, session, "Not sent", "❯ "+prompt, "enter send")
	updated, err := connection.GetSession(t.Context(), previous.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Info.HistoryID == previous.HistoryID || len(updated.Items.Runs) != 0 {
		t.Fatalf("history = %s with %d Runs, want a new empty one", updated.Info.HistoryID, len(updated.Items.Runs))
	}
	title := "Replacement history"
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{SessionID: previous.ID, Title: &title, Version: updated.Info.Version}); err != nil {
		t.Fatal(err)
	}
	link.server.CloseClientConnections()
	waitForVisibleTerminalText(t, session, title, "❯ "+prompt, "enter send")
	writeTerminalInput(t, session, "\r")
	finished := waitForFinishedRuns(t, connection, previous.ID, 1)
	waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
	if prompts := submittedUserTexts(finished); !slices.Equal(prompts, []string{prompt}) {
		t.Fatalf("prompts after confirming on the new history = %q", prompts)
	}
	quitInteractiveSession(t, session)
}

func terminalWithSharedWorkbench(t *testing.T, hosted hostedTestRuntime) func(flag, value string) *ptytest.Session {
	t.Helper()
	env := append(terminalTestEnvironment(t, map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8"}), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	return func(flag, value string) *ptytest.Session {
		t.Helper()
		return launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 24}, env, "--notifications=false", flag, value)
	}
}

func TestInteractiveReopenedRunCanFinishBeforeTheStartLookup(t *testing.T) {
	for _, visit := range []string{"stay", "leave", "return"} {
		t.Run(visit, func(t *testing.T) {
			resume := make(chan struct{})
			hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
			observer := observePTYRuntime(t, hosted.remote)
			link := breakConnection(t, &hosted)
			open := terminalWithSharedWorkbench(t, hosted)
			session := open("--workspace", hosted.workspace)
			waitForVisibleTerminalText(t, session, "Ask flame")
			id := readPTYSession(t, observer).Info.ID
			start, release := link.holdReply(t, "runs.start")
			writeTerminalInput(t, session, "inspect this change\r")
			waitForHeldRequest(t, start)
			waitForVisibleTerminalText(t, session, "Inspecting", "ctrl+c stop")
			quitInteractiveSession(t, session)
			release()

			lookup, answer := link.holdReply(t, "commands.get")
			session = open("--session", id)
			waitForHeldRequest(t, lookup)
			waitForVisibleTerminalText(t, session, "❯ inspect this change", "ctrl+c stop")
			if visit == "stay" {
				close(resume)
				waitForFinishedRuns(t, observer, id, 1)
				waitForVisibleTerminalText(t, session, "All clear", "completed", "tab read")
			}
			writeTerminalInput(t, session, "look again\r")
			waitForVisibleTerminalText(t, session, "1 queued", "look again")
			if visit != "stay" {
				writeTerminalInput(t, session, "/new\r")
				waitForVisibleTerminalText(t, session, "Quick actions", "Ask flame")
				if visit == "leave" {
					// Recovery in the source must not hold up a different Session.
					writeTerminalInput(t, session, "a separate request\r")
					waitForVisibleTerminalText(t, session, "❯ a separate request", "Inspecting", "ctrl+c stop")
				} else {
					writeTerminalInput(t, session, "\x12")
					waitForVisibleTerminalText(t, session, "Sessions", "search sessions")
					writeTerminalInput(t, session, "id:"+id)
					waitForVisibleTerminalText(t, session, "id:"+id, "running")
					writeTerminalInput(t, session, "\r")
					waitForVisibleTerminalText(t, session, "❯ inspect this change", "1 queued", "ctrl+c stop")
				}
				close(resume)
				waitForFinishedRuns(t, observer, id, 1)
			}

			answer()
			finished := waitForFinishedRuns(t, observer, id, 2)
			if got := submittedUserTexts(finished); !slices.Equal(got, []string{"inspect this change", "look again"}) {
				t.Fatalf("messages after recovering Start = %q", got)
			}
			if calls := link.commandReads.Load(); calls != 1 {
				t.Fatalf("command lookups across navigation = %d, want one", calls)
			}
			if visit == "leave" {
				screen := waitForVisibleTerminalText(t, session, "❯ a separate request", "All clear", "tab read")
				if strings.Contains(strings.Join(screen.Rows(), "\n"), "❯ look again") {
					t.Fatal("the source queue appeared in the new session")
				}
			} else {
				waitForVisibleTerminalText(t, session, "❯ look again", "completed", "tab read")
			}
			quitInteractiveSession(t, session)
		})
	}
}

func TestInteractiveNavigationKeepsTheSourceRunAndQueueLive(t *testing.T) {
	for _, action := range []string{"cancel", "open"} {
		t.Run(action, func(t *testing.T) {
			finish := make(chan struct{})
			hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, finish))
			observer := observePTYRuntime(t, hosted.remote)
			link := breakConnection(t, &hosted)
			session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 26}, nil, "--notifications=false")
			waitForVisibleTerminalText(t, session, "Ask flame")
			id := readPTYSession(t, observer).Info.ID
			writeTerminalInput(t, session, "review this change\r")
			waitForVisibleTerminalText(t, session, "Inspecting", "ctrl+c stop")
			writeTerminalInput(t, session, "record the result\r")
			waitForVisibleTerminalText(t, session, "1 queued", "record the result")
			opening, release := link.holdReply(t, "sessions.create")
			writeTerminalInput(t, session, "/new\r")
			waitForHeldRequest(t, opening)
			close(finish)
			waitForFinishedRuns(t, observer, id, 1)
			waitForVisibleTerminalText(t, session, "All clear", "1 queued", "record the result")
			if action == "cancel" {
				writeTerminalInput(t, session, "\x03")
				waitForVisibleTerminalText(t, session, "stopped waiting for the session change", "❯ record the result", "tab read")
			} else {
				release()
				waitForVisibleTerminalText(t, session, "Quick actions", "Ask flame")
			}
			finished := waitForFinishedRuns(t, observer, id, 2)
			if got := submittedUserTexts(finished); !slices.Equal(got, []string{"review this change", "record the result"}) {
				t.Fatalf("messages in the original session = %q", got)
			}
			quitInteractiveSession(t, session)
		})
	}
}

func TestInteractiveReopeningAnActiveReplyDoesNotRestartItsTimer(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	connection := observePTYRuntime(t, hosted.remote)
	open := terminalWithSharedWorkbench(t, hosted)
	session := open("--workspace", hosted.workspace)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "check the release\r")
	status := func(screen *ptytest.Screen) string {
		t.Helper()
		_, row := terminalLabelCell(t, screen, "f9 live")
		label, _, _ := strings.Cut(screen.Rows()[row-1], "f9 live")
		return strings.TrimSpace(label)
	}
	first := status(waitForVisibleTerminalText(t, session, "Inspecting", "f9 live"))
	if !strings.ContainsAny(first, "0123456789") {
		t.Fatalf("no elapsed time on the Run started here: %q", first)
	}
	id := readPTYSession(t, connection).Info.ID
	quitInteractiveSession(t, session)
	session = open("--session", id)
	// Let the new terminal animate the reply before checking its clock.
	reopened := status(waitForVisibleTerminalText(t, session, "Inspecting", "⠸", "f9 live"))
	if strings.ContainsAny(reopened, "0123456789") {
		t.Fatalf("the new terminal measured an already running reply from attachment: %q", reopened)
	}
	close(resume)
	view := waitForFinishedRuns(t, connection, id, 1)
	run, _ := view.LatestRun()
	elapsed, err := conversation.ActiveDuration(run)
	if err != nil || elapsed <= 0 {
		t.Fatalf("final active duration = %v, error = %v", elapsed, err)
	}
	waitForVisibleTerminalText(t, session, "All clear", "completed", format.Duration(elapsed))
	quitInteractiveSession(t, session)
}

func TestInteractiveReopenedSessionDoesNotSendItsQueueByItself(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	connection := observePTYRuntime(t, hosted.remote)
	open := terminalWithSharedWorkbench(t, hosted)
	session := open("--workspace", hosted.workspace)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "check the release\r")
	waitForVisibleTerminalText(t, session, "Inspecting")
	writeTerminalInput(t, session, "then document it\r")
	waitForVisibleTerminalText(t, session, "1 queued", "then document it")
	quitInteractiveSession(t, session)
	close(resume)
	id := readPTYSession(t, connection).Info.ID
	waitForFinishedRuns(t, connection, id, 1)
	session = open("--session", id)
	waitForVisibleTerminalText(t, session, "All clear", "1 queued", "enter send now")
	if prompts := submittedUserTexts(readPTYSession(t, connection)); !slices.Equal(prompts, []string{"check the release"}) {
		t.Fatalf("prompts after reopening = %q", prompts)
	}
	writeTerminalInput(t, session, "\r")
	waitForFinishedRuns(t, connection, id, 2)
	waitForVisibleTerminalText(t, session, "❯ then document it", "completed", "tab read")
	quitInteractiveSession(t, session)
}

func waitForSessionUpdate(t *testing.T, watch conversation.Observation, ready func(conversation.View) bool) conversation.View {
	t.Helper()
	view := watch.Snapshot
	for event, err := range watch.Updates {
		if err != nil {
			t.Fatal(err)
		}
		update, err := event.Resolve(view)
		if err != nil {
			t.Fatal(err)
		}
		if update.Snapshot != nil {
			view = *update.Snapshot
			if ready(view) {
				return view
			}
		}
	}
	t.Fatal("session watch ended before the expected update")
	return conversation.View{}
}

func waitForFinishedRuns(t *testing.T, connection *runtimebinding.Connection, sessionID string, count int) conversation.View {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicRuns}}})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		snapshot, err := connection.GetSession(ctx, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		active := slices.ContainsFunc(snapshot.Items.Runs, func(run protocol.Run) bool { return run.Status != protocol.RunStatusFinished })
		if len(snapshot.Items.Runs) == count && !active {
			return snapshot
		}
		if _, err, open := next(); err != nil || !open {
			t.Fatalf("session never came to rest after %d runs: %d, %v", count, len(snapshot.Items.Runs), errors.Join(err, context.Cause(ctx)))
		}
	}
}

func TestInteractiveQueueOutlivesALostModelReply(t *testing.T) {
	called, fail := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	hosted := startPTYRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			runtimefixture.ServeInteractiveModel(w, r)
			return
		}
		close(called)
		select {
		case <-fail:
		case <-r.Context().Done():
		}
		// The connection ends without an answer.
		panic(http.ErrAbortHandler)
	})
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "review the changes\r")
	select {
	case <-called:
	case <-time.After(10 * time.Second):
		t.Fatal("the model provider did not receive the first turn")
	}
	writeTerminalInput(t, session, "then update the notes\r")
	waitForVisibleTerminalText(t, session, "1 queued", "then update the notes")
	close(fail)
	waitForVisibleTerminalText(t, session, "connection dropped", "1 queued", "enter send now")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "Ask flame")
	snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if len(snapshot.Items.Runs) != 2 || snapshot.Items.Runs[0].Outcome.Kind != runoutcome.Failed || snapshot.Items.Runs[1].Outcome.Kind != runoutcome.Completed || len(snapshot.Info.Current.Unresolved) != 0 {
		t.Fatalf("a lost model reply stopped the session: %+v, runs = %+v", snapshot.Session(), snapshot.Items.Runs)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveCommandCompletionProtectsFollowingText(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "/rename Original title\r")
	waitForVisibleTerminalText(t, s, "Flame  Original title", "Ask flame")

	// Returning to the name of a complete command must not apply its argument.
	writeTerminalInput(t, s, "/rename staged"+strings.Repeat("\x1b[D", len(" staged")))
	waitForVisibleTerminalText(t, s, "/rename staged", "Rename this session", "enter complete", "esc dismiss")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Flame  Original title", "/rename staged", "ctrl+x shortcuts")
	writeTerminalInput(t, s, "\x1ba\x7f")
	waitForVisibleTerminalText(t, s, "Ask flame")

	// A name at the end of the first line can still have text after it.
	writeTerminalInput(t, s, "\x1b[200~/ren\nRevised title\x1b[201~\x1b[A")
	waitForVisibleTerminalText(t, s, "❯ /ren ", "❯ /rename", "Revised title")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Flame  Original title", "/rename ", "Revised title", "ctrl+x shortcuts")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Flame  Revised title", "Ask flame")
	view := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if view.Info.Title != "Revised title" || len(view.Items.Runs) != 0 {
		t.Fatalf("unexpected title %q or run count %d", view.Info.Title, len(view.Items.Runs))
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveCommandsProtectTheDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "saved draft\x10")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "relocate")
	waitForVisibleTerminalText(t, session, "❯ relocate", "/relocate")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "/relocate needs arguments, stash or send the draft first", "saved draft")
	writeTerminalInput(t, session, "\x13/ren")
	// /r already offers /rename. Tab accepts only the offer shown for the
	// current input, so match the end of /ren in the composer as well.
	waitForVisibleTerminalText(t, session, "❯ /ren ", "❯ /rename", "Rename this session", "enter run", "tab complete")
	writeTerminalInput(t, session, "\tMorning review\r")
	waitForVisibleTerminalText(t, session, "Flame  Morning review", "Ask flame")
	writeTerminalInput(t, session, "\x13\r")
	waitForVisibleTerminalText(t, session, "saved draft", "input received", "completed")
	snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if snapshot.Info.Title != "Morning review" || len(snapshot.Items.Runs) != 1 {
		t.Fatalf("command or original prompt was lost: %+v", snapshot)
	}
	writeTerminalInput(t, session, "/history\r")
	waitForVisibleTerminalText(t, session, "Prompt history", "search prompts", "saved draft")
	writeTerminalInput(t, session, "saved")
	waitForVisibleTerminalText(t, session, "❯ saved  ", "saved draft")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "❯ saved draft", "enter send")
	quitInteractiveSession(t, session)
}

func TestInteractiveSearchWithADisplayLimitStillReportsTheCompleteCount(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	for _, file := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(hosted.workspace, file), []byte("example"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 32}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "show one matching path\r")
	waitForVisibleTerminalText(t, session, "branch completed")
	writeTerminalInput(t, session, "\x0f")
	screen := waitForVisibleTerminalText(t, session, "1 result of 2", "a.txt")
	visible := strings.Join(screen.Rows(), "\n")
	if strings.Contains(visible, "partial search") || strings.Contains(visible, "b.txt") {
		t.Fatalf("display limit changed search coverage:\n%s", visible)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveTerminalExpandsOnlyTheRequestedReadWindows(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.ReadWindows(t, resume))
	const source = "UNREQUESTED_START\nFIRST_WINDOW\nUNREQUESTED_GAP\nLAST_WINDOW\n"
	if err := os.WriteFile(filepath.Join(hosted.workspace, "notes.txt"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 108, Rows: 48}, nil, "--mouse=false", "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "read separate windows\r")
	waitForVisibleTerminalText(t, session, "Read notes.txt")
	writeTerminalInput(t, session, "\tv")
	waitForVisibleTerminalText(t, session, "esc close", "2 reads", "r details", "FIRST_WINDOW")
	close(resume)

	// The terminal title acknowledges the post-Run refresh behind the full-screen reader.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := session.Transcript().WaitFor(ctx, runtimefixture.MaintenanceReply); err != nil {
		t.Fatalf("waiting for the session title after the read: %v", err)
	}
	writeTerminalInput(t, session, "\x1b[F")
	waitForVisibleTerminalText(t, session, "esc close", "LAST_WINDOW")
	writeTerminalInput(t, session, "\x1b")
	collapsed := waitForVisibleTerminalText(t, session, "branch completed", "Read notes.txt", "right expand", "tab prompt")
	if strings.Contains(strings.Join(collapsed.Rows(), "\n"), "_WINDOW") {
		t.Fatal("collapsed reads exposed the file contents")
	}
	writeTerminalInput(t, session, "\x1b[C")
	listed := strings.Join(waitForVisibleTerminalText(t, session, "▾ 2 reads", "right expand").Rows(), "\n")
	if strings.Count(listed, "▸ Read notes.txt") != 2 || strings.Contains(listed, "_WINDOW") {
		t.Fatalf("an open group did not list its closed reads:\n%s", listed)
	}
	writeTerminalInput(t, session, "\x1b[C")
	waitForVisibleTerminalText(t, session, "FIRST_WINDOW", "LAST_WINDOW", "left collapse")
	writeTerminalInput(t, session, "\x1b[D")
	waitForVisibleTerminalText(t, session, "branch completed", "Read notes.txt", "right expand")
	writeTerminalInput(t, session, "\x0f")
	expanded := waitForVisibleTerminalText(t, session, "FIRST_WINDOW", "LAST_WINDOW")
	visible := strings.Join(expanded.Rows(), "\n")
	if strings.Count(visible, "FIRST_WINDOW") != 1 || strings.Count(visible, "LAST_WINDOW") != 1 || strings.Contains(visible, "UNREQUESTED_") {
		t.Fatalf("grouped reads lost their requested windows:\n%s", visible)
	}
	writeTerminalInput(t, session, "\x0f")
	waitForVisibleTerminalText(t, session, "tool details collapsed")
	quitInteractiveSession(t, session)
}

func TestInteractiveTerminalCompletesMixedInterruptReviewThroughPTY(t *testing.T) {
	size := ptytest.Size{Cols: 96, Rows: 28}
	binary := standaloneBinary(t)
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, size, nil)

	connection := observePTYRuntime(t, hosted.remote)
	pending := stagePTYReview(t, session, connection, "exercise interrupt review", true)
	env := terminalTestEnvironment(t, map[string]string{"FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token})
	id := readPTYSession(t, connection).Info.ID
	requireSaved := func(lines ...string) {
		t.Helper()
		saved := string(runTestBinary(t, binary, env, "sessions", "show", id))
		for _, line := range lines {
			if !strings.Contains(saved, line+"\n") {
				t.Fatalf("saved session has no %q:\n%s", line, saved)
			}
		}
	}
	requireSaved("  printf original", "  - Choose platform")

	minimal := ptytest.Size{Cols: 1, Rows: 1}
	if err := session.Resize(minimal); err != nil {
		t.Fatal(err)
	}
	restored := ptytest.Size{Cols: size.Cols + 4, Rows: size.Rows + 2}
	if err := session.Resize(restored); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "╭─ Review decisions", "Submit all decisions")
	writeTerminalInput(t, session, "\x1b[B\r")
	_, lastIsQuestion := pending[len(pending)-1].(conversation.Question)
	if !lastIsQuestion {
		waitForVisibleTerminalText(t, session, "╭─ Approve shell for Review command")
		writeTerminalInput(t, session, "\x1b")
	}
	waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 3/3", "Choose checks", "[x] 1. Unit", "[ ] 2. Integration")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 2/3", "Choose platform", "● 2. Darwin")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 1/3", "Describe intent", "ship safely")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 2/3", "● 2. Darwin")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 3/3", "[x] 1. Unit")
	writeTerminalInput(t, session, "\x1b[B \r")
	if !lastIsQuestion {
		waitForVisibleTerminalText(t, session, "╭─ Approve shell for Review command")
		writeTerminalInput(t, session, "\r")
		confirmEditedApproval(t, session)
	}
	waitForVisibleTerminalText(t, session, "╭─ Review decisions")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "review completed", "tab read")
	snapshot := readPTYSession(t, connection)
	root, ok := snapshot.LatestRun()
	if !ok || root.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("reviewed root = %+v", root)
	}
	edited, answered := false, false
	for _, interrupt := range pending {
		target := interrupt.Target()
		blocks, err := connection.ReadRunTranscript(t.Context(), target.SessionKey, target.RunID)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range blocks {
			if block.ID == target.ItemID && reviewedChoices(block, "Unit", "Integration") {
				answered = true
			}
			if tool := block.Tool; tool != nil && tool.Name == "shell" {
				edited = tool.Command == "printf edited" && strings.Contains(tool.Output, "edited")
			}
		}
	}
	if !edited || !answered {
		t.Fatalf("persisted edited shell = %v, reviewed question answers = %v", edited, answered)
	}
	requireSaved("? Choose platform\n  Darwin")
	rules := decodeCommandJSON[protocol.Page[protocol.Rule]](t, runTestBinary(t, binary, env, "approvals", "ls", "--session", id, "--json"), "approval rules")
	if len(rules.Data) != 1 || rules.Data[0].Scope != protocol.ApprovalRuleScopeWorkspace || rules.Data[0].Subject.Value != "printf edited" {
		t.Fatalf("remembered shell scope and subject = %+v", rules.Data)
	}
	rule := rules.Data[0]
	stale := exec.CommandContext(t.Context(), binary, "approvals", "delete", rule.ID, "--version", "outdated", "--yes")
	stale.Env = env
	if output, err := stale.CombinedOutput(); err == nil {
		t.Fatalf("stale rule deletion succeeded: %s", output)
	}
	remaining, err := connection.ListRules(t.Context(), snapshot.Info.ID)
	if err != nil || len(remaining) != 1 || remaining[0].ID != rule.ID {
		t.Fatalf("mismatched version removed a reviewed rule: %v, %v", remaining, err)
	}
	writeTerminalInput(t, session, "/rules\r")
	waitForVisibleTerminalText(t, session, "Remembered rules", "printf edited", "allow · this workspace")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Forget this rule?", "without asking again in this workspace", "printf edited")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "there are no remembered approval rules")
	remaining, err = connection.ListRules(t.Context(), snapshot.Info.ID)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("forgotten rules = %v, %v", remaining, err)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveTerminalCanStartANewRunAfterCancelingInterruptReview(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	title := "Reviewed elsewhere"
	size := ptytest.Size{Cols: len(hosted.workspace) + max(len(title), len(runtimefixture.MaintenanceReply)) + 48, Rows: 28}
	session := startTerminalPTY(t, hosted, size, nil)

	connection := observePTYRuntime(t, hosted.remote)
	pending := stagePTYReview(t, session, connection, "cancel interrupt review", false)
	writeTerminalInput(t, session, "\x1b[B\x1b[B\r")
	// The parked Run can finish naming the Session after cancellation is visible.
	waitForVisibleTerminalText(t, session, "Canceled", "tab read", runtimefixture.MaintenanceReply)

	ended := readPTYSession(t, connection).Session()
	if _, err := connection.UpdateSession(t.Context(), conversation.UpdateSession{
		SessionID: ended.ID, Version: ended.Version, Title: &title,
	}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, title, "Canceled", "tab read")

	writeTerminalInput(t, session, "run after cancellation\r")
	waitForVisibleTerminalText(t, session, "input received", "tab read")
	snapshot := readPTYSession(t, connection)
	runs, err := connection.ReadSessionRuns(t.Context(), snapshot.Info.Key())
	if err != nil {
		t.Fatal(err)
	}
	var outcomes []runoutcome.Kind
	for _, run := range runs {
		if run.ParentRunID == "" {
			outcomes = append(outcomes, run.Outcome.Kind)
		}
	}
	slices.Sort(outcomes)
	if !slices.Equal(outcomes, []runoutcome.Kind{runoutcome.Canceled, runoutcome.Completed}) {
		t.Fatalf("root outcomes after reentry = %v", outcomes)
	}
	for _, interrupt := range pending {
		target := interrupt.Target()
		blocks, err := connection.ReadRunTranscript(t.Context(), target.SessionKey, target.RunID)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range blocks {
			if block.Record != nil && block.Record.Decision != "" || block.Tool != nil && block.Tool.Name == "shell" && strings.Contains(block.Tool.Output, "original") {
				t.Fatalf("canceled review committed a decision: %+v", block)
			}
		}
	}
	quitInteractiveSession(t, session)
}

func stagePTYReview(t *testing.T, session *ptytest.Session, connection *runtimebinding.Connection, prompt string, edit bool) []conversation.Interrupt {
	t.Helper()
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, prompt+"\r")
	waitForVisibleTerminalText(t, session, "enter submit", "esc read chat")
	pending := readPTYSession(t, connection).Interrupts
	if len(pending) != 2 {
		t.Fatalf("root did not park on both review decisions: %+v", pending)
	}
	answerPTYReview(t, session, pending, edit)
	return pending
}

func reviewedChoices(block conversation.Block, checks ...string) bool {
	return block.Record != nil && slices.EqualFunc(block.Record.Fields, []string{"Describe intent", "Choose platform", "Choose checks"},
		func(field question.Field, prompt string) bool { return field.Prompt == prompt }) &&
		slices.EqualFunc(block.Record.Values, []question.Value{{Text: "ship safely"}, {Chosen: []string{"Darwin"}}, {Chosen: checks}}, question.Value.Equal)
}

func confirmEditedApproval(t *testing.T, session *ptytest.Session) {
	t.Helper()
	waitForVisibleTerminalText(t, session, "╭─ Remember this decision?", "this command without asking again in this workspace", "printf edited", "○ Always allow edited in this workspace")
	writeTerminalInput(t, session, "\x1b[B\r")
}

func answerPTYReview(t *testing.T, session *ptytest.Session, pending []conversation.Interrupt, edit bool) {
	t.Helper()
	for _, interrupt := range pending {
		switch interrupt.(type) {
		case conversation.Approval:
			waitForVisibleTerminalText(t, session, "╭─ Approve shell for Review command", "Allow once")
			if edit {
				writeTerminalInput(t, session, "5")
				waitForVisibleTerminalText(t, session, "5. Edit arguments first", "enter submit")
				writeTerminalInput(t, session, "\r")
				waitForVisibleTerminalText(t, session, "Edit tool arguments", `"command": "printf original"`)
				writeTerminalInput(t, session, "\x1ba"+`{"command":"printf edited","description":"Check edited arguments"}`+"\x13")
				waitForVisibleTerminalText(t, session, "Edited · Check edited arguments", "Allow edited once", "printf edited")
				writeTerminalInput(t, session, "\x06")
				waitForVisibleTerminalText(t, session, "esc close", "Edited arguments", "printf edited", "printf original")
				writeTerminalInput(t, session, "\x1b")
				waitForVisibleTerminalText(t, session, "╭─ Approve ", "1. Allow edited once")
				writeTerminalInput(t, session, "2\x1b[C\x1b[C\x1b[C\x1b[D")
			}
			writeTerminalInput(t, session, "\r")
			if edit {
				confirmEditedApproval(t, session)
			}
		case conversation.Question:
			waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 1/3", "Describe intent")
			writeTerminalInput(t, session, "ship safely\r")
			waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 2/3", "Choose platform", "Linux")
			writeTerminalInput(t, session, "2\x06")
			waitForVisibleTerminalText(t, session, "esc close", "Choose platform", "2. Darwin")
			writeTerminalInput(t, session, "\x1b")
			waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 2/3", "Choose platform", "enter submit")
			writeTerminalInput(t, session, "\r")
			waitForVisibleTerminalText(t, session, "╭─ Question from Review questions · 3/3", "Choose checks", "Unit", "Integration")
			writeTerminalInput(t, session, "1\r")
		default:
			t.Fatalf("unexpected interrupt %T", interrupt)
		}
	}
	waitForVisibleTerminalText(t, session, "╭─ Review decisions", "Submit all decisions")
}

func requirePTY(t *testing.T) {
	t.Helper()
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
}

func startPTYRuntime(t *testing.T, handler http.HandlerFunc) hostedTestRuntime {
	t.Helper()
	requirePTY(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return startTestRuntime(t, server.URL)
}

func startTerminalPTY(t *testing.T, hosted hostedTestRuntime, size ptytest.Size, environment map[string]string, flags ...string) *ptytest.Session {
	t.Helper()
	if environment == nil {
		environment = map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor", "LANG": "en_US.UTF-8"}
	}
	env := append(terminalTestEnvironment(t, environment), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	return launchTerminalPTY(t, size, env, append([]string{"--workspace", hosted.workspace}, flags...)...)
}

func launchTerminalPTY(t *testing.T, size ptytest.Size, env []string, flags ...string) *ptytest.Session {
	t.Helper()
	session, err := ptytest.Start(t.Context(), ptytest.Config{Size: size, Env: env}, standaloneBinary(t), flags...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close CLI terminal: %v", err)
		}
	})
	return session
}

func observePTYRuntime(t *testing.T, remote runtimeclient.RemoteConfig) *runtimebinding.Connection {
	t.Helper()
	owner := runtimebinding.NewOwner(runtimebinding.Config{RemoteToken: remote.Token, OpenJournal: localstate.Root(t.TempDir()).OpenJournal})
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()
	connection, err := owner.Connection(ctx, settings.Runtime{Endpoint: remote.Endpoint})
	if err != nil {
		t.Fatal(err)
	}
	return connection
}

func readPTYSession(t *testing.T, connection *runtimebinding.Connection) conversation.View {
	t.Helper()
	ctx := t.Context()
	page, err := connection.ListSessions(ctx, conversation.SessionQuery{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("session catalog = %+v, %v", page, err)
	}
	snapshot, err := connection.GetSession(ctx, page.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// A finished turn stays on screen, so its status cannot tell that the next one ended.
func submitPTYTurn(t *testing.T, session *ptytest.Session, connection *runtimebinding.Connection, turn int) conversation.View {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicRuns}}})
	if err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\r")
	for _, err := range changes {
		if err != nil {
			t.Fatalf("observing turn %d: %v", turn, err)
		}
		snapshot := readPTYSession(t, connection)
		if len(snapshot.Items.Runs) == turn && snapshot.Items.Runs[turn-1].Status == protocol.RunStatusFinished {
			return snapshot
		}
	}
	t.Fatalf("turn %d never finished: %v", turn, context.Cause(ctx))
	return conversation.View{}
}

func writeTerminalInput(t *testing.T, session *ptytest.Session, value string) {
	t.Helper()
	if written, err := io.WriteString(session, value); err != nil || written != len(value) {
		t.Fatalf("write terminal input = (%d, %v), want %d bytes", written, err, len(value))
	}
}

// Nothing of the composer shows through or below the sheet.
func requireDecisionSheet(t *testing.T, screen *ptytest.Screen, title string) {
	t.Helper()
	rows := screen.Rows()
	frame := func(row, left, right string) bool {
		row = strings.TrimSpace(row)
		return strings.HasPrefix(row, left) && strings.HasSuffix(row, right)
	}
	top := slices.IndexFunc(rows, func(row string) bool { return frame(row, "╭─ "+title, "╮") })
	if top < 0 {
		t.Fatalf("no decision sheet:\n%s", strings.Join(rows, "\n"))
	}
	body := slices.IndexFunc(rows[top+1:], func(row string) bool { return !frame(row, "│", "│") })
	if body < 0 || !frame(rows[top+1+body], "╰", "╯") {
		t.Fatalf("the sheet leaked the covered interface:\n%s", strings.Join(rows, "\n"))
	}
	below := strings.TrimSpace(strings.Join(rows[top+2+body:], "\n"))
	if !strings.HasPrefix(below, "enter submit") || strings.Contains(below, "\n") {
		t.Fatalf("the sheet has more than its key hints below it:\n%s", strings.Join(rows, "\n"))
	}
}

func waitForTerminalCopy(t *testing.T, session *ptytest.Session, want string) {
	t.Helper()
	var channel clipboard.Channel
	sequence, err := channel.Copy(clipboard.System, want)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := session.Transcript().WaitFor(ctx, sequence); err != nil {
		t.Fatalf("terminal never copied %q: %v", want, err)
	}
}

func waitForVisibleTerminalText(t *testing.T, session *ptytest.Session, tokens ...string) *ptytest.Screen {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	screen, err := session.Transcript().WaitForScreen(ctx, tokens...)
	if err != nil {
		t.Fatalf("terminal screen never showed %q: %v", tokens, err)
	}
	return screen
}

func quitInteractiveSession(t *testing.T, session *ptytest.Session) {
	t.Helper()
	writeTerminalInput(t, session, "\x11\x11")
	waitForInteractiveExit(t, session)
}

func waitForInteractiveExit(t *testing.T, session *ptytest.Session) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := session.Wait(ctx); err != nil {
		t.Fatalf("flame did not exit cleanly: %v", err)
	}
}

func assertOptionalTerminalMode(t *testing.T, transcript []byte, enabled bool, mode ptytest.Mode) {
	t.Helper()
	if enabled {
		ptytest.RequireSymmetricModes(t, transcript, mode)
		return
	}
	ptytest.RequireNotContains(t, transcript, mode.On)
	ptytest.RequireNotContains(t, transcript, mode.Off)
}
