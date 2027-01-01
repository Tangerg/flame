package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func expectApprovalCommandFailure(t *testing.T, env []string, reason string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), standaloneBinary(t), append([]string{"approvals"}, args...)...)
	cmd.Env = env
	output, err := cmd.Output()
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 1 || len(output) != 0 || !strings.Contains(string(exit.Stderr), reason) {
		t.Fatalf("approvals %v = %v, stdout = %q, want failure containing %q", args, err, output, reason)
	}
}

func TestInteractiveApprovalKeepsDraftInput(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, session, "working", "ctrl+c stop")
	writeTerminalInput(t, session, "\x1b[200~Follow up\n检查第几项\x1b[201~\x1b[D\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "检查第几项", "esc deselect")
	respond()
	waitForVisibleTerminalText(t, session, "tab approval", "printf original", "esc deselect")

	// The digit is draft text, even though it would broaden the approval scope in the form.
	writeTerminalInput(t, session, "2")
	waitForVisibleTerminalText(t, session, "检查第2项", "tab approval", "enter queue")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "● 1. Allow once", "esc back")
	if err := session.Resize(ptytest.Size{Cols: 60, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "3\tread only")
	compact := waitForVisibleTerminalText(t, session, "Deny once", "read only", "High risk", "ctrl+f details")
	if rows := strings.Join(compact.Rows(), "\n"); !strings.Contains(rows, "printf original") {
		t.Fatalf("the short approval hid the command behind its description:\n%s", rows)
	}
	if err := session.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "Run contract checks", "printf original", "read only")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "tab approval", "检查第2项")
	writeTerminalInput(t, session, "\x1f")
	waitForVisibleTerminalText(t, session, "检查第几项", "tab approval", "esc deselect")
	writeTerminalInput(t, session, "3")
	waitForVisibleTerminalText(t, session, "检查第3项", "tab approval")
	if pending := readPTYSession(t, connection).Interrupts; len(pending) != 1 {
		t.Fatalf("editing the draft answered the request: %v", pending)
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Deny once", "read only")
	writeTerminalInput(t, session, " please\r")
	waitForVisibleTerminalText(t, session, "branch completed", "Follow up", "检查第3项", "enter send")
	writeTerminalInput(t, session, "、4")
	waitForVisibleTerminalText(t, session, "检查第3、4项")
	for _, block := range readPTYSession(t, connection).Transcript() {
		if tool := block.Tool; tool != nil && tool.Name == "shell" && tool.Status == conversation.ToolCanceled && strings.Contains(tool.Feedback, "read only please") {
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("the pending command did not receive the reviewed denial")
}

func TestInteractiveApprovalLeavesTheQueuedPasteForTheNextTurn(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	const prompt = "exercise the shell branch"
	const paste = "review later\none\ntwo\nthree\nfour\n五\nshow the release checklist"
	writeTerminalInput(t, s, prompt+"\r")
	waitForVisibleTerminalText(t, s, "working")
	writeTerminalInput(t, s, "\x1b[200~"+paste+"\x1b[201~")
	waitForVisibleTerminalText(t, s, "Pasted 7 lines")
	respond()
	waitForVisibleTerminalText(t, s, "Pasted 7 lines", "tab approval")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "╭─ Approve ", "esc back")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Pasted 7 lines", "right expand", "tab approval")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "1 queued", "review later", "tab approval")
	writeTerminalInput(t, s, "\rnext!\x1b[D")
	waitForVisibleTerminalText(t, s, "1 queued", "next!", "tab approval")
	pending := readPTYSession(t, connection)
	if len(pending.Items.Runs) != 1 || len(pending.Interrupts) != 1 {
		t.Fatalf("queueing changed the waiting run: %d runs, %d interrupts", len(pending.Items.Runs), len(pending.Interrupts))
	}
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "╭─ Approve ", "printf original", "esc back")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Checklist", "completed", "enter send", "next!")
	writeTerminalInput(t, s, " turn")
	waitForVisibleTerminalText(t, s, "next turn!")
	snapshot := readPTYSession(t, connection)
	messages := submittedUserTexts(snapshot)
	if len(snapshot.Items.Runs) != 2 || len(snapshot.Interrupts) != 0 || len(messages) != 2 || messages[0] != prompt || messages[1] != paste {
		t.Fatalf("got %d runs, %d interrupts, prompts %q", len(snapshot.Items.Runs), len(snapshot.Interrupts), messages)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveApprovalDoesNotTakeTheNextMessage(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	const prompt, next = "exercise the shell branch", "show the release checklist"
	writeTerminalInput(t, s, prompt+"\r")
	waitForVisibleTerminalText(t, s, "╭─ Approve ", "● 1. Allow once")

	// The request came up while its user wrote on. The Enter ends a message.
	writeTerminalInput(t, s, next+"\r")
	waitForVisibleTerminalText(t, s, "1 queued", "tab approval")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "╭─ Approve ", "● 1. Allow once")
	writeTerminalInput(t, s, "\x1b[200~notes\nfor later\x1b[201~")
	waitForVisibleTerminalText(t, s, "notes", "for later", "tab approval")
	pending := readPTYSession(t, connection)
	if len(pending.Items.Runs) != 1 || len(pending.Interrupts) != 1 {
		t.Fatalf("writing answered the request: %d runs, %d interrupts", len(pending.Items.Runs), len(pending.Interrupts))
	}
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "╭─ Approve ", "● 1. Allow once")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Checklist", "completed", "for later", "enter send")
	snapshot := readPTYSession(t, connection)
	messages := submittedUserTexts(snapshot)
	if len(snapshot.Items.Runs) != 2 || len(snapshot.Interrupts) != 0 || !slices.Equal(messages, []string{prompt, next}) {
		t.Fatalf("got %d runs, %d interrupts, prompts %q", len(snapshot.Items.Runs), len(snapshot.Interrupts), messages)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveQuestionWaitsWhileAnotherSessionIsOpen(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 108, Rows: 29}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the question branch\r")
	waitForVisibleTerminalText(t, session, "╭─ Question ", "Describe intent", "enter submit")
	asked := readPTYSession(t, connection).Session()
	writeTerminalInput(t, session, "ship safely\r")
	waitForVisibleTerminalText(t, session, "Choose platform", "● 1. Linux")
	writeTerminalInput(t, session, "2\x1c")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 waiting")
	writeTerminalInput(t, session, "\x0echeck the notes\x13")
	waitForVisibleTerminalText(t, session, "❯ check the notes", "input received", "tab read", "ctrl+\\ 1 session waiting")
	writeTerminalInput(t, session, "keep this!\x1b[D")
	waiting := waitForVisibleTerminalText(t, session, "❯ keep this!", "1 session waiting")
	clickTerminalLabel(t, session, waiting, "1 session waiting")
	waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 waiting")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "❯ keep this!", "1 session waiting")
	writeTerminalInput(t, session, " draft")
	waitForVisibleTerminalText(t, session, "❯ keep this draft!")
	if waiting, err := connection.GetSession(t.Context(), asked.ID); err != nil || len(waiting.Interrupts) != 1 {
		t.Fatalf("leaving the session settled its question: %+v, %v", waiting.Interrupts, err)
	}

	writeTerminalInput(t, session, "\x12")
	waitForVisibleTerminalText(t, session, "╭─ Sessions ", "search sessions", "waiting")
	writeTerminalInput(t, session, "s:waiting")
	waitForVisibleTerminalText(t, session, "❯ s:waiting", "exercise the question branch")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "❯ exercise the question branch", "Choose platform", "● 2. Darwin")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Choose checks", "Unit", "Integration")
	writeTerminalInput(t, session, "1\r")
	waitForVisibleTerminalText(t, session, "❯ ship safely", "❯ Darwin", "❯ Unit", "branch completed", "tab read", "ctrl+x shortcuts")
	answered, err := connection.ReadSessionTranscript(t.Context(), asked.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(answered.Transcript(), func(block conversation.Block) bool { return reviewedChoices(block, "Unit") }) {
		t.Fatalf("answers given before and after the other session = %+v", answered.Transcript())
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveWaitingQuestionReadsAsItsChoices(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 108, Rows: 34}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the question branch\r")
	waitForVisibleTerminalText(t, session, "╭─ Question ", "Describe intent", "esc read chat")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "waiting for your input", "tab question")
	for _, view := range []struct{ open, shown string }{{"\x1b[C", "▾ Question"}, {"v", "esc close"}} {
		writeTerminalInput(t, session, view.open)
		screen := waitForVisibleTerminalText(t, session, view.shown, "Describe intent", "Choose platform", "2. Integration")
		rows := screen.Rows()
		first := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, "1. Linux") })
		if !strings.Contains(rows[first-1], "Choose platform") || !strings.Contains(rows[first+1], "2. Darwin") {
			t.Fatalf("the choices do not follow their question:\n%s", strings.Join(rows, "\n"))
		}
	}
	writeTerminalInput(t, session, "\x11")
	waitForVisibleTerminalText(t, session, "Question    awaiting your answer", "repeat ctrl+q or ctrl+d to quit")
	writeTerminalInput(t, session, "\x11")
	waitForInteractiveExit(t, session)
}

func TestInteractiveStopReachesAWaitingRunOnlyFromAnEmptyComposer(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 108, Rows: 29}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the question branch\r")
	waitForVisibleTerminalText(t, session, "╭─ Question ", "Describe intent", "esc read chat")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "waiting for your input", "ctrl+c stop", "tab question")
	writeTerminalInput(t, session, "a later note\x10")
	waitForVisibleTerminalText(t, session, "╭─ Commands ", "search commands")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "❯ a later note", "waiting for your input", "tab question")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "draft cleared · repeat ctrl+c to stop", "ctrl+c stop", "tab question")
	if waiting := readPTYSession(t, connection); len(waiting.Interrupts) != 1 {
		t.Fatalf("clearing the draft settled the question: %+v", waiting.Interrupts)
	}
	if err := session.Resize(ptytest.Size{Cols: 24, Rows: 16}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "waiting", "ctrl+c stop", "tab question")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Not answered", "Canceled", "tab read")
	requireSingleCanceledRun(t, readPTYSession(t, connection).Items.Runs)
	writeTerminalInput(t, session, "\x1b[A")
	waitForVisibleTerminalText(t, session, "❯ a later note")
	quitInteractiveSession(t, session)
}

func TestInteractiveApprovalWaitsForVimReading(t *testing.T) {
	hosted, respond := startPausedInteractiveModel(t)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--vim-mode", "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, s, "working")
	writeTerminalInput(t, s, "draft!\x1b[D\t")
	waitForVisibleTerminalText(t, s, "draft!", "VIM", "i prompt")
	respond()
	waitForVisibleTerminalText(t, s, "VIM", "i approval", "draft!")
	writeTerminalInput(t, s, "g2v")
	waitForVisibleTerminalText(t, s, "esc close", "exercise the shell branch", "tab approval")
	writeTerminalInput(t, s, "q")
	waitForVisibleTerminalText(t, s, "VIM", "i approval", "esc draft")
	writeTerminalInput(t, s, "\x1b[27u more")
	waitForVisibleTerminalText(t, s, "draft more!", "tab approval", "esc read")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "VIM", "i approval")
	writeTerminalInput(t, s, "i")
	waitForVisibleTerminalText(t, s, "╭─ Approve ", "● 1. Allow once", "esc read chat")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "branch completed", "draft more!", "enter send")
	if rules, err := connection.ListRules(t.Context(), readPTYSession(t, connection).Info.ID); err != nil || len(rules) != 0 {
		t.Fatalf("reading changed the approval scope: %v, %v", rules, err)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveCatastrophicApprovalStartsOnDenyOnce(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 27}, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_CLI_APPROVAL_REMEMBER": "global",
	}, "--notifications=false")
	connection := observePTYRuntime(t, hosted.remote)
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	writeTerminalInput(t, session, "print the filesystem tool name\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "likely to cause serious damage", "Deny once")
	pending := readPTYSession(t, connection)
	if len(pending.Interrupts) != 1 {
		t.Fatalf("unexpected pending requests = %+v", pending.Interrupts)
	}
	if approval, ok := pending.Interrupts[0].(conversation.Approval); !ok || approval.Risk != protocol.RiskCritical {
		t.Fatalf("unexpected approval = %+v", pending.Interrupts[0])
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "branch completed", "tab read")
	snapshot := readPTYSession(t, connection)
	if rules, err := connection.ListRules(t.Context(), snapshot.Info.ID); err != nil || len(rules) != 0 {
		t.Fatalf("default decision persisted a rule: %v, %v", rules, err)
	}
	for _, block := range snapshot.Transcript() {
		if tool := block.Tool; tool != nil && tool.Name == "shell" && tool.Status == conversation.ToolCanceled {
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("default approval did not reject the flagged request")
}

func TestInteractiveApprovalClicksStayWithTheDisplayedDecision(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 25, Rows: 12}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	shown := waitForVisibleTerminalText(t, session, "● 1. Allow once", "High risk", "printf original", "enter submit")
	writeTerminalInput(t, session, "3"+terminalClickSequence(t, shown, "enter submit"))
	waitForVisibleTerminalText(t, session, "● 3. Deny once", "enter submit")
	writeTerminalInput(t, session, "2")
	shown = waitForVisibleTerminalText(t, session, "● 2. Always allow", "in this session")
	writeTerminalInput(t, session, "\x1b[C"+terminalClickSequence(t, shown, "enter submit"))
	waitForVisibleTerminalText(t, session, "● 2. Always allow", "in this workspace")
	writeTerminalInput(t, session, "\x1b[C")
	waitForVisibleTerminalText(t, session, "● 2. Always allow", "in every workspace")
	if err := session.Resize(ptytest.Size{Cols: 16, Rows: 8}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "╭─ shell ", "High risk", "$ printf", "● Allow+save", "global")
	writeTerminalInput(t, session, strings.Repeat("\x1b[<65;7;6M", 3))
	waitForVisibleTerminalText(t, session, "enter allow+save", "global", "Deny once")
	writeTerminalInput(t, session, "4")
	shown = waitForVisibleTerminalText(t, session, "● Deny+save", "global", "enter submit")
	const feedback = "仅供本轮"
	writeTerminalInput(t, session, feedback+terminalClickSequence(t, shown, "enter submit"))
	waitForVisibleTerminalText(t, session, "● Deny+save", "global", feedback, "enter submit")
	writeTerminalInput(t, session, "\x1b[A")
	once := waitForVisibleTerminalText(t, session, "● Deny once", feedback, "enter submit")
	if strings.Contains(strings.Join(once.Rows(), "\n"), "global") {
		t.Fatal("a one-time refusal still shows a global rule")
	}
	if got := readPTYSession(t, connection).Interrupts; len(got) != 1 {
		t.Fatalf("a stale click answered the approval: %+v", got)
	}
	if err := session.Resize(ptytest.Size{Cols: 104, Rows: 27}); err != nil {
		t.Fatal(err)
	}
	current := waitForVisibleTerminalText(t, session, "● 3. Deny once", feedback, "enter submit")
	clickTerminalLabel(t, session, current, "enter submit")
	waitForVisibleTerminalText(t, session, "branch completed", "denied", "❯ "+feedback)
	quitInteractiveSession(t, session)
}

func TestInteractiveApprovalShortcutsKeepDecisionPending(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 27}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame", "Balanced")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "1. Allow once", "5. Edit arguments first")
	writeTerminalInput(t, session, "5\r")
	waitForVisibleTerminalText(t, session, "Edit tool arguments", "printf original")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "1. Allow once")
	writeTerminalInput(t, session, "\x0f")
	waitForVisibleTerminalText(t, session, "Make YOLO the default approval mode?", "Set default to YOLO", "Pending approvals")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "1. Allow once")
	writeTerminalInput(t, session, "5\r")
	waitForVisibleTerminalText(t, session, "Edit tool arguments", "printf original")
	writeTerminalInput(t, session, "\x1ba"+`{"command":"\n\t  \n    printf replacement\nprintf final","description":"Review replacement"}`+"\x13")
	waitForVisibleTerminalText(t, session, "Edited · Review replacement", "Allow edited once", "ctrl+r restore original", "printf replacement")
	if err := session.Resize(ptytest.Size{Cols: 60, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "Allow edited once", "Edited · Review replacement", "printf replacement", "ctrl+r restore original")
	if err := session.Resize(ptytest.Size{Cols: 60, Rows: 11}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "4")
	waitForVisibleTerminalText(t, session, "Always deny original in this session")
	writeTerminalInput(t, session, "3")
	waitForVisibleTerminalText(t, session, "Deny original once", "High risk", "Original · $ printf original")
	if err := session.Resize(ptytest.Size{Cols: 60, Rows: 14}); err != nil {
		t.Fatal(err)
	}
	// The last choice scrolls the first one out of view.
	writeTerminalInput(t, session, "5")
	waitForVisibleTerminalText(t, session, "● 5. Edit arguments again")
	writeTerminalInput(t, session, "3")
	denied := waitForVisibleTerminalText(t, session, "Deny original once", "Edited · Review replacement",
		"printf replacement", "printf final", "Original · Run contract checks", "printf original", "[1 allow edited once]")
	clickTerminalLabel(t, session, denied, "[1 allow edited once]")
	waitForVisibleTerminalText(t, session, "● 1. Allow edited once")
	writeTerminalInput(t, session, "4\x1b[C\x1b[C")
	waitForVisibleTerminalText(t, session, "Always deny original in every workspace")
	if err := session.Resize(ptytest.Size{Cols: 40, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "1")
	waitForVisibleTerminalText(t, session, "Allow edited once", "High risk", "Edited", "printf replacement", "enter submit")
	if err := session.Resize(ptytest.Size{Cols: 104, Rows: 27}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "Edited · Review replacement", "Original · Run contract checks")
	writeTerminalInput(t, session, "2")
	global := waitForVisibleTerminalText(t, session, "Always allow edited in every workspace", "Edited · Review replacement")
	clickTerminalLabel(t, session, global, "Edited · Review replacement")
	waitForVisibleTerminalText(t, session, "esc close", "Pending · Always allow edited in every workspace", "printf original", "printf replacement")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the reader")
	writeTerminalInput(t, session, "printf replacement")
	waitForVisibleTerminalText(t, session, "enter keep", "esc cancel", "1/2")
	writeTerminalInput(t, session, "\x1b[B")
	waitForVisibleTerminalText(t, session, "2/2", `"command": "\n\t  \n    printf replacement\nprintf final"`)
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Pending · Always allow edited in every workspace", "esc close")
	writeTerminalInput(t, session, "\x1b[27u")
	global = waitForVisibleTerminalText(t, session, "Always allow edited in every workspace", "3. Deny original once")
	clickTerminalLabel(t, session, global, "3. Deny original once")
	denied = waitForVisibleTerminalText(t, session, "● 3. Deny original once", "1. Allow edited once")
	clickTerminalLabel(t, session, denied, "1. Allow edited once")
	waitForVisibleTerminalText(t, session, "● 1. Allow edited once")
	writeTerminalInput(t, session, "\x12\x06")
	restored := waitForVisibleTerminalText(t, session, "esc close", "Command · Run contract checks", "printf original")
	if strings.Contains(strings.Join(restored.Rows(), "\n"), "printf replacement") {
		t.Fatal("restoring the request left the replacement in the approval")
	}
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "1. Allow once")
	writeTerminalInput(t, session, "3\x1b[D")
	waitForVisibleTerminalText(t, session, "3. Deny once")
	if err := session.Resize(ptytest.Size{Cols: 60, Rows: 9}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "● 3. Deny once", "High risk", "$ printf original")
	writeTerminalInput(t, session, strings.Repeat("\x1b[<64;12;5M", 4))
	waitForVisibleTerminalText(t, session, "Deny once", "○ 1. Allow once")
	writeTerminalInput(t, session, "3")
	waitForVisibleTerminalText(t, session, "● 3. Deny once", "$ printf original")
	const feedback = "preserve draft 123jke"
	writeTerminalInput(t, session, feedback)
	waitForVisibleTerminalText(t, session, feedback, "3. Deny once", "$ printf original")
	if err := session.Resize(ptytest.Size{Cols: 104, Rows: 27}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "Run contract checks", feedback)
	if got := readPTYSession(t, connection).Interrupts; len(got) != 1 {
		t.Fatalf("review already answered: %+v", got)
	}
	if mode, err := connection.GetApprovalMode(t.Context()); err != nil || mode.Mode != protocol.ApprovalModeBalanced {
		t.Fatalf("canceled default change = %+v, %v", mode, err)
	}
	writeTerminalInput(t, session, "\x03")
	completed := waitForVisibleTerminalText(t, session, "branch completed", "tab read", "denied", "❯ "+feedback)
	clickTerminalLabel(t, session, completed, "$ printf original")
	expanded := waitForVisibleTerminalText(t, session, "▾ Run contract checks", "printf original", "Feedback", feedback, "read full")
	if strings.Contains(strings.Join(expanded.Rows(), "\n"), "Output") {
		t.Fatal("approval feedback appeared as command output")
	}
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "esc close", "denied", "Feedback", feedback, "r details")
	writeTerminalInput(t, session, "r")
	details := waitForVisibleTerminalText(t, session, "esc close", "denied", protocol.ProblemToolRejected, feedback, "r result")
	if strings.Contains(strings.Join(details.Rows(), "\n"), "r output") {
		t.Fatal("a rejected command offered an output log")
	}
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "branch completed", "read full", feedback)
	snapshot := readPTYSession(t, connection)
	for _, block := range snapshot.Transcript() {
		if tool := block.Tool; tool != nil && tool.Name == "shell" {
			if tool.Status != conversation.ToolCanceled || !strings.Contains(tool.Feedback, feedback) {
				t.Fatalf("denied shell = %+v", tool)
			}
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("no shell decision in the session transcript")
}

func TestInteractiveReviewedCommandInToolDetails(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 30}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "1. Allow once", "5. Edit arguments")
	writeTerminalInput(t, session, "5\r")
	waitForVisibleTerminalText(t, session, "Edit tool arguments", "printf original")
	writeTerminalInput(t, session, "\x1ba"+`{"command":"printf rejected","description":"Preview","auto_background_after_seconds":120}`+"\x13")
	waitForVisibleTerminalText(t, session, "Allow edited once", "printf rejected")
	writeTerminalInput(t, session, "\r")
	const editProblem = "only the values in the editable fields can be changed"
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "printf rejected", "ctrl+r restore original", editProblem)
	if got := readPTYSession(t, connection).Interrupts; len(got) != 1 {
		t.Fatalf("a rejected preview resolved the approval: %+v", got)
	}
	if err := session.Resize(ptytest.Size{Cols: 60, Rows: 11}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "High risk", "Edited · $ printf rejected", "1. Allow edited once", editProblem)
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "esc close", "Pending · Allow edited once", editProblem, "Editable values · /command, /description")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "ctrl+r restore original", editProblem)
	if err := session.Resize(ptytest.Size{Cols: 104, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\x12\x06")
	original := waitForVisibleTerminalText(t, session, "esc close", "Pending · Allow once", "printf original")
	if rows := strings.Join(original.Rows(), "\n"); strings.Contains(rows, editProblem) || strings.Contains(rows, "printf rejected") {
		t.Fatalf("restoring the proposal kept the rejected edit:\n%s", rows)
	}
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "5. Edit arguments")
	writeTerminalInput(t, session, "5\r")
	waitForVisibleTerminalText(t, session, "Edit tool arguments", "printf original")
	writeTerminalInput(t, session, "\x1ba"+`{"command":"printf reviewed\nprintf result","description":"Print the result"}`+"\x13")
	waitForVisibleTerminalText(t, session, "Allow edited once", "printf reviewed")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "╭─ Run the edited request?", "printf reviewed")
	writeTerminalInput(t, session, "\x1b[B\r")
	done := waitForVisibleTerminalText(t, session, "reviewedresult", "branch completed", "tab read")
	clickTerminalLabel(t, session, done, "reviewedresult")
	log := waitForVisibleTerminalText(t, session, "esc close", "reviewedresult", "r details")
	if strings.Contains(strings.Join(log.Rows(), "\n"), "Run contract checks") {
		t.Fatal("the output reader still describes the original command")
	}
	writeTerminalInput(t, session, "r")
	details := waitForVisibleTerminalText(t, session, "Reviewed command", "printf result", "Proposed arguments", "printf original", "includes any approval wait", "r output")
	rows := strings.Join(details.Rows(), "\n")
	if strings.Count(rows, "printf original") != 1 || strings.Index(rows, "printf result") > strings.Index(rows, "Proposed arguments") {
		t.Fatalf("command and proposal are mixed together:\n%s", rows)
	}
	writeTerminalInput(t, session, "q")
	quitInteractiveSession(t, session)
}

func TestInteractiveReviewCommandBeforeExecution(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 20}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect a long command\r")
	approval := waitForVisibleTerminalText(t, session, "╭─ Approve ", "Check all stages", "pgdn", "1. Allow once")
	requireDecisionSheet(t, approval, "Approve ")
	writeTerminalInput(t, session, "2\x1b[C\x1b[C")
	waitForVisibleTerminalText(t, session, "● 2. Always allow in every workspace", "pgup/pgdn")
	writeTerminalInput(t, session, "1\x1b[6~")
	waitForVisibleTerminalText(t, session, "# review step", "1. Allow once")
	writeTerminalInput(t, session, "\x1b[1;5F")
	waitForVisibleTerminalText(t, session, "exit 7", "1. Allow once")
	writeTerminalInput(t, session, "\x1b[27u")
	parked := waitForVisibleTerminalText(t, session, "awaiting approval", "tab approval")
	if len(readPTYSession(t, connection).Interrupts) != 1 {
		t.Fatal("reading the command resolved the pending decision")
	}
	clickTerminalLabel(t, session, parked, "tab approval")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "exit 7", "1. Allow once")
	writeTerminalInput(t, session, "\r")
	result := waitForVisibleTerminalText(t, session, "exit 7", "earlier lines", "last result", "branch completed", "tab read")
	if strings.Contains(strings.Join(result.Rows(), "\n"), "done exit 7") {
		t.Fatal("nonzero exit appeared successful")
	}
	clickTerminalLabel(t, session, result, "last result")
	waitForVisibleTerminalText(t, session, "esc close", "first", "last result", "exit 7")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "Reading", "earlier lines")
	writeTerminalInput(t, session, "\x1bq")
	waitForVisibleTerminalText(t, session, "> first", "> last result", "enter send")
	for _, block := range readPTYSession(t, connection).Transcript() {
		if tool := block.Tool; tool != nil && tool.ExitCode != nil && *tool.ExitCode == 7 && strings.Contains(tool.Output, "last result") {
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("the approved command was not executed as reviewed")
}

func TestInteractiveReviewReplacementAgainstSearchResults(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	reviewedPolicy, policyErr := connection.GetApprovalMode(t.Context())
	if policyErr != nil {
		t.Fatal(policyErr)
	}
	if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: reviewedPolicy.Version}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(hosted.workspace, "sample.go")
	const source = "package sample\nconst OldValue = 17\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 88, Rows: 26}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame", "Safe")
	writeTerminalInput(t, session, "inspect proposed rename\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "sample.go · every match", "- OldValue", "+ NewValue")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "tab approval", "awaiting approval", "risk · Replace every match in sample.go")
	writeTerminalInput(t, session, "\x0f")
	waitForVisibleTerminalText(t, session, "sample.go:2", "const OldValue = 17", "awaiting approval")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "sample.go · every match")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "branch completed", "tab read")
	if got, err := os.ReadFile(path); err != nil || string(got) != source {
		t.Fatalf("rejecting the replacement changed the file: %q, %v", got, err)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveApprovalModeFollowsRuntimeAndPlan(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	binary := standaloneBinary(t)
	env := terminalTestEnvironment(t, map[string]string{"FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token})
	mode := func(args ...string) protocol.Policy {
		t.Helper()
		return decodeCommandJSON[protocol.Policy](t, runTestBinary(t, binary, env, append([]string{"approvals", "mode", "--json"}, args...)...), "approval mode")
	}
	if defaults := mode("safe", "--yes"); defaults.Mode != protocol.ApprovalModeSafe || len(defaults.Allowed) == 0 {
		t.Fatalf("set default = %+v", defaults)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 30}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame", "Safe")
	connection := observePTYRuntime(t, hosted.remote)
	id := readPTYSession(t, connection).Info.ID
	checkSession := func(want string) {
		t.Helper()
		result := decodeCommandJSON[protocol.EffectiveMode](t, runTestBinary(t, binary, env, "approvals", "mode", "--session", id, "--json"), "session approval mode")
		mode := string(result.Base)
		if result.PlanOnly {
			mode = "plan"
		}
		if mode != want {
			t.Fatalf("session mode=%s, want %s", mode, want)
		}
	}
	expectApprovalCommandFailure(t, env, "without --yes", "mode", "yolo")
	expectApprovalCommandFailure(t, env, "remove --session", "mode", "yolo", "--yes", "--session", id)
	checkSession("safe")

	writeTerminalInput(t, session, "draft stays here\x1bp")
	waitForVisibleTerminalText(t, session, "Approval mode", "● Safe", "Balanced", "Auto-review", "YOLO", "in this session only", "Ask before anything except reading")
	writeTerminalInput(t, session, "yolo")
	// "yol" already matches just one mode. Enter targets the fully presented query.
	waitForVisibleTerminalText(t, session, "❯ yolo", "❯   YOLO", "enter change")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Make YOLO the default approval mode?", "all sessions and clients", "Set default to YOLO")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "draft stays here", "Safe", "enter send")
	if current := mode(); current.Mode != protocol.ApprovalModeSafe {
		t.Fatalf("confirmation default changed mode: %s", current.Mode)
	}
	mode("balanced", "--yes")
	waitForVisibleTerminalText(t, session, "draft stays here", "Balanced")
	writeTerminalInput(t, session, "\x15/always-approve\r")
	waitForVisibleTerminalText(t, session, "Set default to YOLO")
	// The confirmation names the mode and leaves the composer visible, so only
	// the composer's own mode label proves the change.
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "─ YOLO · ")
	checkSession("yolo")
	writeTerminalInput(t, session, "/always-approve\r")
	waitForVisibleTerminalText(t, session, "Set default to Safe")
	// The composer stays visible behind the confirmation. Its shortcuts
	// return only after dismissal, before the same question opens again.
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "─ YOLO · ", "Ask flame", "ctrl+x shortcuts")
	writeTerminalInput(t, session, "/mode safe")
	waitForVisibleTerminalText(t, session, "─ YOLO · ", "❯ /mode safe", "enter run")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Make Safe the default approval mode?", "● Cancel", "○ Set default to Safe")
	writeTerminalInput(t, session, "\x1b[B")
	waitForVisibleTerminalText(t, session, "○ Cancel", "● Set default to Safe")
	checkSession("yolo")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "─ Safe · ")
	checkSession("safe")
	expectApprovalCommandFailure(t, env, "require --session", "mode", "plan", "--yes")
	expectApprovalCommandFailure(t, env, "without --yes", "mode", "default", "--session", id)
	writeTerminalInput(t, session, "/auto\r")
	waitForVisibleTerminalText(t, session, "Set default to Auto-review", "utility model")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "─ Auto-review · ")
	checkSession("auto")
	writeTerminalInput(t, session, "/plan\r")
	waitForVisibleTerminalText(t, session, "─ Plan · ", "Ask flame")
	checkSession("plan")
	writeTerminalInput(t, session, "/auto\r")
	waitForVisibleTerminalText(t, session, "Set default to Safe", "stays in read-only Plan")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "Safe is now the default approval mode", "─ Plan · ")
	writeTerminalInput(t, session, "/mode default\r")
	waitForVisibleTerminalText(t, session, "Leave Plan for this session only?", "starts no work")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "─ Safe · ")
	checkSession("safe")
	runTestBinary(t, binary, env, "approvals", "mode", "plan", "--session", id, "--yes")
	waitForVisibleTerminalText(t, session, "─ Plan · ")
	runTestBinary(t, binary, env, "approvals", "mode", "default", "--session", id, "--yes")
	waitForVisibleTerminalText(t, session, "─ Safe · ")
	writeTerminalInput(t, session, "/plan propose a read-only plan\r")
	waitForVisibleTerminalText(t, session, "╭─ Plan review", "Approve plan", "Request changes")
	checkSession("plan")
	writeTerminalInput(t, session, "\x1b")
	parked := waitForVisibleTerminalText(t, session, "─ Plan ─", "tab question")
	clickTerminalLabel(t, session, parked, "Plan ─")
	waitForVisibleTerminalText(t, session, "Approval mode", "● Plan", "Finish the active run")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "─ Plan ─", "tab question")
	mode("balanced", "--yes")
	checkSession("plan")
	if got := readPTYSession(t, connection).Interrupts; len(got) != 1 {
		t.Fatalf("pending Plan review=%+v", got)
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "╭─ Plan review", "Approve plan", "Request changes")
	writeTerminalInput(t, session, "2\r")
	waitForVisibleTerminalText(t, session, "╭─ Plan review", "● 2. Request changes")
	writeTerminalInput(t, session, "Verify the rollback first\r")
	waitForVisibleTerminalText(t, session, "Changes requested · Verify the rollback first", "branch completed", "tab read")
	checkSession("plan")
	writeTerminalInput(t, session, "/plan propose a read-only plan\r")
	waitForVisibleTerminalText(t, session, "╭─ Plan review", "● 1. Approve plan")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "branch completed", "─ Balanced · ", "tab read")
	checkSession("balanced")
	quitInteractiveSession(t, session)
}
