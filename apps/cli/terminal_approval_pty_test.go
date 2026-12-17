package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

func TestInteractiveCatastrophicApprovalStartsOnDenyOnce(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 27}, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_CLI_APPROVAL_REMEMBER": "global",
	}, "--notifications=false")
	connection := observePTYRuntime(t, hosted.endpoint)
	waitForVisibleTerminalText(t, session, "Ask flame", "alt+p Balanced")
	writeTerminalInput(t, session, "print the filesystem tool name\r")
	waitForVisibleTerminalText(t, session, "Tool approval", "catastrophic shell command", "Deny once")
	pending := readPTYSession(t, connection)
	if len(pending.Interrupts) != 1 {
		t.Fatalf("unexpected pending requests = %+v", pending.Interrupts)
	}
	if approval, ok := pending.Interrupts[0].(conversation.Approval); !ok || approval.Cause != protocol.ApprovalCauseCatastrophicCommand {
		t.Fatalf("unexpected approval = %+v", pending.Interrupts[0])
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "branch completed", "enter send")
	snapshot := readPTYSession(t, connection)
	if rules, err := connection.ListApprovalRules(t.Context(), snapshot.Session.ID); err != nil || len(rules) != 0 {
		t.Fatalf("default decision persisted a rule: %v, %v", rules, err)
	}
	for _, block := range snapshot.Transcript {
		if tool := block.Tool; tool != nil && tool.Name == "shell" && tool.Status == conversation.ToolCanceled {
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("default approval did not reject the flagged request")
}

func TestInteractiveApprovalShortcutsKeepDecisionPending(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.endpoint)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 104, Rows: 27}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame", "alt+p Balanced")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, session, "Tool approval", "1. Allow once", "e edit arguments")
	writeTerminalInput(t, session, "e")
	waitForVisibleTerminalText(t, session, "Edit tool arguments", "printf original")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Tool approval", "1. Allow once")
	writeTerminalInput(t, session, "\x0f")
	waitForVisibleTerminalText(t, session, "Change Runtime approval mode", "Set default to YOLO", "Pending approvals")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Tool approval", "1. Allow once")
	writeTerminalInput(t, session, "e")
	waitForVisibleTerminalText(t, session, "Edit tool arguments", "printf original")
	writeTerminalInput(t, session, "\x1ba"+`{"command":"printf replacement","description":"Review replacement"}`+"\x13")
	waitForVisibleTerminalText(t, session, "Edited arguments", "Allow edited once", "ctrl+r restore original", "printf replacement")
	writeTerminalInput(t, session, "4")
	global := waitForVisibleTerminalText(t, session, "Allow edited · global", "Matches across workspaces")
	clickTerminalLabel(t, session, global, "Edited arguments")
	waitForVisibleTerminalText(t, session, "Reader", "Pending · Allow edited · global", "printf original", "printf replacement")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the reader")
	writeTerminalInput(t, session, "printf replacement")
	waitForVisibleTerminalText(t, session, "enter keep", "esc cancel", "1/2")
	writeTerminalInput(t, session, "\x1b[B")
	waitForVisibleTerminalText(t, session, "2/2", `"command": "printf replacement"`)
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "Reader", "Pending · Allow edited · global", "esc close")
	writeTerminalInput(t, session, "\x1b[27u")
	global = waitForVisibleTerminalText(t, session, "Allow edited · global", "Matches across workspaces", "[5 deny original once]")
	clickTerminalLabel(t, session, global, "[5 deny original once]")
	denied := waitForVisibleTerminalText(t, session, "Deny original once", "[1 allow edited once]")
	clickTerminalLabel(t, session, denied, "[1 allow edited once]")
	waitForVisibleTerminalText(t, session, "Allow edited once", "[5 deny original once]")
	writeTerminalInput(t, session, "\x12\x06")
	restored := waitForVisibleTerminalText(t, session, "Reader", "Command · Run contract checks", "printf original")
	if strings.Contains(strings.Join(restored.Rows(), "\n"), "printf replacement") {
		t.Fatal("restoring the request left the replacement in the approval")
	}
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "Tool approval", "1. Allow once")
	writeTerminalInput(t, session, "5\x1b[D")
	waitForVisibleTerminalText(t, session, "5. Deny once")
	const feedback = "preserve draft 123jke"
	writeTerminalInput(t, session, feedback)
	waitForVisibleTerminalText(t, session, feedback)
	if got := readPTYSession(t, connection).Interrupts; len(got) != 1 {
		t.Fatalf("review already answered: %+v", got)
	}
	if mode, err := connection.GetApprovalMode(t.Context()); err != nil || mode.Mode != protocol.ApprovalModeBalanced {
		t.Fatalf("canceled default change = %+v, %v", mode, err)
	}
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "branch completed", "enter send")
	snapshot := readPTYSession(t, connection)
	for _, block := range snapshot.Transcript {
		if tool := block.Tool; tool != nil && tool.Name == "shell" {
			if tool.Status != conversation.ToolCanceled || !strings.Contains(tool.Output, feedback) {
				t.Fatalf("denied shell = %+v", tool)
			}
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("no shell decision in the session transcript")
}

func TestInteractiveReviewCommandBeforeExecution(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.endpoint)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 20}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect a long command\r")
	approval := waitForVisibleTerminalText(t, session, "Tool approval", "Check all stages", "pgdn", "1. Allow once")
	requireFullViewportDialog(t, approval, "Tool approval")
	writeTerminalInput(t, session, "4")
	waitForVisibleTerminalText(t, session, "Matches across workspaces", "pgup/pgdn", "Allow · global")
	writeTerminalInput(t, session, "1\x1b[6~")
	waitForVisibleTerminalText(t, session, "# review step", "1. Allow once")
	writeTerminalInput(t, session, "\x1b[1;5F")
	waitForVisibleTerminalText(t, session, "exit 7", "1. Allow once")
	writeTerminalInput(t, session, "\x1b[27u")
	parked := waitForVisibleTerminalText(t, session, "awaiting approval", "tab approval")
	if len(readPTYSession(t, connection).Interrupts) != 1 {
		t.Fatal("reading the command resolved the pending decision")
	}
	clickTerminalLabel(t, session, parked, "Waiting for you")
	waitForVisibleTerminalText(t, session, "Tool approval", "exit 7", "1. Allow once")
	writeTerminalInput(t, session, "\r")
	result := waitForVisibleTerminalText(t, session, "exit 7", "earlier lines", "last result", "branch completed", "enter send")
	if strings.Contains(strings.Join(result.Rows(), "\n"), "done exit 7") {
		t.Fatal("nonzero exit appeared successful")
	}
	clickTerminalLabel(t, session, result, "last result")
	waitForVisibleTerminalText(t, session, "Reader", "first", "last result", "exit 7")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "Reading", "earlier lines")
	writeTerminalInput(t, session, "\x1bq")
	waitForVisibleTerminalText(t, session, "> first", "> last result", "enter send")
	for _, block := range readPTYSession(t, connection).Transcript {
		if tool := block.Tool; tool != nil && tool.ExitCode != nil && *tool.ExitCode == 7 && strings.Contains(tool.Output, "last result") {
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("the approved command was not executed as reviewed")
}

func TestInteractiveReviewReplacementAgainstSearchResults(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.endpoint)
	if _, err := connection.SetApprovalMode(t.Context(), protocol.ApprovalModeSafe); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(hosted.workspace, "sample.go")
	const source = "package sample\nconst OldValue = 17\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 88, Rows: 26}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame", "alt+p Safe")
	writeTerminalInput(t, session, "inspect proposed rename\r")
	waitForVisibleTerminalText(t, session, "Tool approval", "Replace all · sample.go", "-OldValue", "+NewValue")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "tab approval", "awaiting approval", "Approve edit · sample.go")
	writeTerminalInput(t, session, "\x0f")
	waitForVisibleTerminalText(t, session, "sample.go:2", "const OldValue = 17", "awaiting approval")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Tool approval", "Replace all · sample.go")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "branch completed", "enter send")
	if got, err := os.ReadFile(path); err != nil || string(got) != source {
		t.Fatalf("rejecting the replacement changed the file: %q, %v", got, err)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveApprovalModeFollowsRuntimeAndPlan(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	binary := standaloneBinary(t)
	env := terminalTestEnvironment(t, map[string]string{"FLAME_CLI_RUNTIME_ENDPOINT": hosted.endpoint})
	mode := func(args ...string) protocol.ApprovalModeResult {
		t.Helper()
		return decodeCommandJSON[protocol.ApprovalModeResult](t, runTestBinary(t, binary, env, append([]string{"approvals", "mode", "--json"}, args...)...), "approval mode")
	}
	if defaults := mode("safe", "--yes"); defaults.Mode != protocol.ApprovalModeSafe || len(defaults.Modes) == 0 {
		t.Fatalf("set default = %+v", defaults)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 30}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame", "alt+p Safe")
	connection := observePTYRuntime(t, hosted.endpoint)
	id := readPTYSession(t, connection).Session.ID
	checkSession := func(want protocol.SessionApprovalMode) {
		t.Helper()
		result := decodeCommandJSON[protocol.SessionApprovalModeResult](t, runTestBinary(t, binary, env, "approvals", "mode", "--session", id, "--json"), "session approval mode")
		if result.Mode != want {
			t.Fatalf("session mode=%s, want %s", result.Mode, want)
		}
	}
	expectApprovalCommandFailure(t, env, "without --yes", "mode", "yolo")
	expectApprovalCommandFailure(t, env, "remove --session", "mode", "yolo", "--yes", "--session", id)
	checkSession(protocol.SessionApprovalModeSafe)

	writeTerminalInput(t, session, "draft stays here\x1bp")
	waitForVisibleTerminalText(t, session, "Runtime approval mode", "Safe · default", "Balanced", "Auto-review", "YOLO", "Plan · this session", "network")
	writeTerminalInput(t, session, "yolo")
	waitForVisibleTerminalText(t, session, "1/5", "YOLO", "enter review")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Change Runtime approval mode", "all clients", "Set default to YOLO")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "draft stays here", "alt+p Safe", "enter send")
	if current := mode(); current.Mode != protocol.ApprovalModeSafe {
		t.Fatalf("confirmation default changed mode: %s", current.Mode)
	}
	mode("balanced", "--yes")
	waitForVisibleTerminalText(t, session, "draft stays here", "alt+p Balanced")
	writeTerminalInput(t, session, "\x15/always-approve\r")
	waitForVisibleTerminalText(t, session, "Set default to YOLO")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "alt+p YOLO", "Ask flame")
	checkSession(protocol.SessionApprovalModeYolo)
	writeTerminalInput(t, session, "/always-approve\r")
	waitForVisibleTerminalText(t, session, "Set default to Safe")
	// The composer stays visible behind the confirmation. A bare Escape
	// followed immediately by "/" can be decoded as Alt+/.
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "alt+p YOLO", "Ask flame")
	writeTerminalInput(t, session, "/mode safe")
	waitForVisibleTerminalText(t, session, "alt+p YOLO", "/mode safe")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Change Runtime approval mode", "Set default to Safe")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "alt+p Safe", "Ask flame")
	checkSession(protocol.SessionApprovalModeSafe)
	expectApprovalCommandFailure(t, env, "require --session", "mode", "plan", "--yes")
	expectApprovalCommandFailure(t, env, "without --yes", "mode", "default", "--session", id)
	writeTerminalInput(t, session, "/auto\r")
	waitForVisibleTerminalText(t, session, "Set default to Auto-review", "utility model")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "alt+p Auto-review", "Ask flame")
	checkSession(protocol.SessionApprovalModeAuto)
	writeTerminalInput(t, session, "/plan\r")
	waitForVisibleTerminalText(t, session, "alt+p Plan", "default Auto-review", "Ask flame")
	checkSession(protocol.SessionApprovalModePlan)
	writeTerminalInput(t, session, "/auto\r")
	waitForVisibleTerminalText(t, session, "Set default to Safe", "stays in read-only Plan")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "alt+p Plan", "default Safe")
	writeTerminalInput(t, session, "/mode default\r")
	waitForVisibleTerminalText(t, session, "Leave Plan for this session only?", "starts no work")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "alt+p Safe", "Ask flame")
	checkSession(protocol.SessionApprovalModeSafe)
	runTestBinary(t, binary, env, "approvals", "mode", "plan", "--session", id, "--yes")
	waitForVisibleTerminalText(t, session, "alt+p Plan", "default Safe")
	runTestBinary(t, binary, env, "approvals", "mode", "default", "--session", id, "--yes")
	waitForVisibleTerminalText(t, session, "alt+p Safe", "Ask flame")
	writeTerminalInput(t, session, "/plan propose a read-only plan\r")
	waitForVisibleTerminalText(t, session, "Approve this Plan", "Keep Plan mode")
	checkSession(protocol.SessionApprovalModePlan)
	writeTerminalInput(t, session, "\x1b")
	parked := waitForVisibleTerminalText(t, session, "alt+p Plan", "default Safe", "tab question")
	clickTerminalLabel(t, session, parked, "alt+p Plan")
	waitForVisibleTerminalText(t, session, "Runtime approval mode · session Plan", "Safe · default", "Finish the active run")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "tab question", "default Safe")
	mode("balanced", "--yes")
	waitForVisibleTerminalText(t, session, "alt+p Plan", "default Balanced")
	checkSession(protocol.SessionApprovalModePlan)
	if got := readPTYSession(t, connection).Interrupts; len(got) != 1 {
		t.Fatalf("pending Plan review=%+v", got)
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Approve this Plan", "Keep Plan mode")
	writeTerminalInput(t, session, "1\r")
	waitForVisibleTerminalText(t, session, "branch completed", "alt+p Balanced", "enter send")
	checkSession(protocol.SessionApprovalModeBalanced)
	quitInteractiveSession(t, session)
}
