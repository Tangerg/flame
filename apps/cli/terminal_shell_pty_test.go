//go:build unix

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func shellGate(t *testing.T, workspace, gate string) func() {
	t.Helper()
	if err := exec.CommandContext(t.Context(), "mkfifo", filepath.Join(workspace, gate)).Run(); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'continue\\n' > \"$1\"", "release", gate)
		cmd.Dir = workspace
		if err := cmd.Run(); err != nil {
			t.Fatalf("release %s: %v", gate, err)
		}
	}
}

func TestInteractiveFollowForegroundShell(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	advance := shellGate(t, hosted.workspace, "advance")
	finish := shellGate(t, hosted.workspace, "finish")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 23}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "follow the build log\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Build the workspace", "1. Allow once")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "compile running", "link ready", "进度 25%", "ctrl+c stop", "f9 live")
	rows := strings.Join(screen.Rows(), "\n")
	for _, unwanted := range []string{"[32m", "obsolete progress", "discarded"} {
		if strings.Contains(rows, unwanted) {
			t.Fatalf("terminal control data or replaced progress was displayed: %s", rows)
		}
	}
	if err := session.Resize(ptytest.Size{Cols: 24, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, session, "workspace  running", "link ready", "进度 25%")
	clickTerminalLabel(t, session, screen, "进度 25%")
	waitForVisibleTerminalText(t, session, "esc close", "stage 36", "进度 25%")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "进度 25%", "tab prompt")
	writeTerminalInput(t, session, "\t")
	if err := session.Resize(ptytest.Size{Cols: 96, Rows: 23}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "Ask flame", "f9 live")
	writeTerminalInput(t, session, "\x1b[200~检查构建日志\nkeep this context\npreserve my draft!\x1b[201~")
	waitForVisibleTerminalText(t, session, "检查构建日志", "preserve my draft!", "f9 live")
	writeTerminalInput(t, session, "\x1b[D\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "stage 35")
	waitForVisibleTerminalText(t, session, "1/1", "esc cancel")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "检查构建日志", "preserve my draft!", "f9 live")
	writeTerminalInput(t, session, "\x06\x1b[200~进度 25%\x1b[201~")
	waitForVisibleTerminalText(t, session, "Find in the conversation", "❯ 进度 25%", "1/1")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "检查构建日志", "preserve my draft!", "f9 live")
	writeTerminalInput(t, session, "\x06stage 23\x03 here")
	screen = waitForVisibleTerminalText(t, session, "keep this context", "preserve my draft here!", "f9 live")
	clickTerminalLabel(t, session, screen, "f9 live")
	screen = waitForVisibleTerminalText(t, session, "esc close", "stage 36", "进度 25%", "r details")
	if rows := strings.Join(screen.Rows(), "\n"); strings.Contains(rows, "compile queued") || strings.Contains(rows, "link pending") {
		t.Fatalf("redrawing two progress rows left obsolete output: %s", rows)
	}
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "preserve my draft", "f9 live")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "esc close", "进度 25%", "live", "running")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 01", "follow", "below")
	writeTerminalInput(t, session, "/\x1b[200~stage 32\x1b[201~")
	waitForVisibleTerminalText(t, session, "Find in the reader", "❯ stage 32", "1/1", "  stage 32")
	// Shrinking only the height leaves the scan valid. Changing the width
	// needs a new scan. Both must keep the actual log line in view.
	for _, size := range []ptytest.Size{{Cols: 96, Rows: 14}, {Cols: 64, Rows: 10}} {
		if err := session.Resize(size); err != nil {
			t.Fatal(err)
		}
		waitForVisibleTerminalText(t, session, "❯ stage 32", "1/1", "  stage 32")
	}
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "stage 01", "follow", "below")
	writeTerminalInput(t, session, "/stage\r")
	screen = waitForVisibleTerminalText(t, session, "/ stage", "stage 01", "end follow", "below", "N prev", "n next")
	follow := terminalClickSequence(t, screen, "end follow")
	clickTerminalLabel(t, session, screen, "N prev")
	waitForVisibleTerminalText(t, session, "36/36", "stage 36", "end follow", "below")
	// Jumping near the end leaves fewer rows below, but the same click must still resume.
	writeTerminalInput(t, session, follow)
	screen = waitForVisibleTerminalText(t, session, "36/36", "live", "进度 25%", "n next")
	clickTerminalLabel(t, session, screen, "n next")
	screen = waitForVisibleTerminalText(t, session, "1/36", "stage 01", "end follow", "below")
	clickTerminalLabel(t, session, screen, "end follow")
	waitForVisibleTerminalText(t, session, "stage 36", "live", "/ stage")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 01", "/ stage", "below")
	if err := session.Resize(ptytest.Size{Cols: 46, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, session, "stage 01", "/ stage ", "below")
	clickTerminalLabel(t, session, screen, "/ stage ")
	screen = waitForVisibleTerminalText(t, session, "Find in the reader", "❯ stage", "1/36", "esc cancel")
	row := strings.Join(screen.Rows(), "\n")
	if strings.Contains(row, "↑ prev") != strings.Contains(row, "↓ next") {
		t.Fatalf("offered only one search direction:\n%s", row)
	}
	cancelX, cancelY := terminalLabelCell(t, screen, "esc cancel")
	writeTerminalInput(t, session, "not in this log")
	screen = waitForVisibleTerminalText(t, session, "No matches", "❯ not in this log", "esc cancel")
	if x, y := terminalLabelCell(t, screen, "esc cancel"); x != cancelX || y != cancelY {
		t.Fatal("changing the query moved cancel out from under the pointer")
	}
	if err := session.Resize(ptytest.Size{Cols: 24, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, session, "0/0", "esc cancel")
	clickTerminalLabel(t, session, screen, "esc cancel")
	screen = waitForVisibleTerminalText(t, session, "stage 01", "esc close", "1/36")
	clickTerminalLabel(t, session, screen, "1/36")
	waitForVisibleTerminalText(t, session, "❯ stage", "esc cancel")
	if err := session.Resize(ptytest.Size{Cols: 20, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "╭─ Find ─", "1/36", "esc")
	writeTerminalInput(t, session, "\x1b[B")
	screen = waitForVisibleTerminalText(t, session, "2/36", "esc")
	clickTerminalLabel(t, session, screen, "esc")
	waitForVisibleTerminalText(t, session, "stage 01", "esc close")
	if err := session.Resize(ptytest.Size{Cols: 46, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, session, "stage 01", "/ stage ", "1/36", "below")
	clickTerminalLabel(t, session, screen, "below")
	waitForVisibleTerminalText(t, session, "stage 36", "live", "/ stage ", "1/36")
	writeTerminalInput(t, session, "x\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 01", "follow", "below")
	if err := session.Resize(ptytest.Size{Cols: 96, Rows: 23}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "stage 01", "stage 16", "below")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Command · Build the workspace", "r output")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "stage 01", "follow", "below")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "enter quote")
	advance()
	waitForVisibleTerminalText(t, session, "stage 01", "paused")
	writeTerminalInput(t, session, "\x1b[27u")
	screen = waitForVisibleTerminalText(t, session, "stage 01", "follow", "v select")
	clickTerminalLabel(t, session, screen, "follow")
	screen = waitForVisibleTerminalText(t, session, "stage 36", "compile finished", "link running", "进度 75%", "live")
	for _, stale := range []string{"进度 25%", "compile running", "link ready"} {
		if strings.Contains(strings.Join(screen.Rows(), "\n"), stale) {
			t.Fatalf("progress update left stale output %q", stale)
		}
	}
	writeTerminalInput(t, session, "/")
	waitForVisibleTerminalText(t, session, "Find in the reader")
	writeTerminalInput(t, session, "built 36 targets")
	waitForVisibleTerminalText(t, session, "No matches", "built 36 targets")
	finish()
	waitForVisibleTerminalText(t, session, "Find in the reader", "1/1", "done")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "esc close", "built 36 targets", "done", "100%")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Command · Build the workspace", "Proposed arguments")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "built 36 targets", "branch completed", "preserve my draft", "enter send")
	for _, block := range readPTYSession(t, connection).Transcript() {
		if tool := block.Tool; tool != nil && tool.Name == "shell" {
			if strings.Count(tool.Output, "stage 36") != 1 || !strings.Contains(tool.Output, "\r\x1b[32m进度 25%") {
				t.Fatalf("original command log changed: %q", tool.Output)
			}
			quitInteractiveSession(t, session)
			return
		}
	}
	t.Fatal("approved shell result missing from the conversation")
}

// The process is known to have ended, so its Run is canceled, not lost, and the
// session goes on.
func TestInteractiveStopOfARunningCommandKeepsTheSession(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	shellGate(t, hosted.workspace, "advance")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 30}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "follow the build log\r")
	waitForVisibleTerminalText(t, session, "Build the workspace", "1. Allow once")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "compile running", "ctrl+c stop")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "stopped", "compile running", "Canceled", "Ask flame")
	writeTerminalInput(t, session, "run after cancellation\r")
	waitForVisibleTerminalText(t, session, "run after cancellation", "input received", "completed")
	snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote))
	if len(snapshot.Items.Runs) != 2 || snapshot.Items.Runs[0].Outcome.Kind != runoutcome.Canceled || snapshot.Items.Runs[1].Outcome.Kind != runoutcome.Completed {
		t.Fatalf("stopping the command cost the session its next Run: %+v", snapshot.Items.Runs)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveSearchKeepsAMatchUntilItLeavesTheOutputPreview(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	advance := shellGate(t, hosted.workspace, "advance")
	finish := shellGate(t, hosted.workspace, "finish")
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "follow the build log\r")
	waitForVisibleTerminalText(t, s, "Build the workspace", "1. Allow once")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "stage 35", "进度 25%", "f9 live")
	writeTerminalInput(t, s, "follow up\x06stage 35\r")
	waitForVisibleTerminalText(t, s, "Find stage 35  1/1", "进度 25%", "follow up")
	start := len(s.Transcript().String())
	advance()
	waitForVisibleTerminalText(t, s, "Find stage 35  1/1", "进度 75%", "follow up")
	ptytest.RequireNotContains(t, s.Transcript().Bytes()[start:], "No matches")
	// Settlement shortens the preview, but the full log still has the line.
	finish()
	screen := waitForVisibleTerminalText(t, s, "Find stage 35  No matches", "built 36 targets", "branch completed", "follow up")
	clickTerminalLabel(t, s, screen, "built 36 targets")
	waitForVisibleTerminalText(t, s, "esc close", "built 36 targets", "stage 35")
	writeTerminalInput(t, s, "/stage 35\r")
	waitForVisibleTerminalText(t, s, "esc close", "/ stage 35  1/1", "  stage 35")
	writeTerminalInput(t, s, "q")
	waitForVisibleTerminalText(t, s, "Find stage 35  No matches", "follow up", "tab prompt")
	quitInteractiveSession(t, s)
}

func TestInteractiveShellSearchKeepsItsRowAtExit(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	advance := shellGate(t, hosted.workspace, "advance")
	finish := shellGate(t, hosted.workspace, "finish")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 64, Rows: 18}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "follow the build log\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Build the workspace", "1. Allow once")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "进度 25%", "f9 live")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "esc close", "进度 25%")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 01", "below")
	writeTerminalInput(t, session, "/stage 32\r")
	waitForVisibleTerminalText(t, session, "/ stage 32", "1/1", "  stage 32")
	if err := session.Resize(ptytest.Size{Cols: 40, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "/ stage 32", "1/1", "  stage 32")
	writeTerminalInput(t, session, "\x1b[Hv")
	waitForVisibleTerminalText(t, session, "  stage 01", "esc clear", "enter quote")
	advance()
	waitForVisibleTerminalText(t, session, "  stage 01", "enter quote", "paused")
	if err := session.Resize(ptytest.Size{Cols: 64, Rows: 18}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "  stage 01", "stage 13", "paused")
	// The step ends the selection, so the output it held back arrives with it.
	writeTerminalInput(t, session, "n")
	waitForVisibleTerminalText(t, session, "/ stage 32", "1/1", "  stage 32")
	writeTerminalInput(t, session, "\x1b[H/stage 12\r")
	before := waitForVisibleTerminalText(t, session, "/ stage 12", "1/1", "stage 13", "running")
	start := len(session.Transcript().String())
	finish()
	after := waitForVisibleTerminalText(t, session, "/ stage 12", "1/1", "stage 13", "done")
	// The last output changes other rows. The visible match must not blink
	// back to an empty search while the new document is being scanned.
	ptytest.RequireNotContains(t, session.Transcript().Bytes()[start:], "finding", "No matches")
	// The status and line count change, but the line under the pointer must not move.
	isHit := func(row string) bool {
		return strings.Contains(row, "stage 12") && !strings.Contains(row, "/ stage 12")
	}
	if y := slices.IndexFunc(before.Rows(), isHit); y < 0 || slices.IndexFunc(after.Rows(), isHit) != y {
		t.Fatalf("finishing the shell moved the search hit:\n%s\n---\n%s", strings.Join(before.Rows(), "\n"), strings.Join(after.Rows(), "\n"))
	}
	// Output that arrived after the search must not cost the match its place.
	if err := session.Resize(ptytest.Size{Cols: 64, Rows: 10}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "/ stage 12", "1/1", "  stage 12")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 01", "1/1", "done")
	// A retained query must not undo a manual scroll during reflow.
	if err := session.Resize(ptytest.Size{Cols: 78, Rows: 11}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "stage 01", "stage 07", "1/1", "done")
	writeTerminalInput(t, session, "n")
	waitForVisibleTerminalText(t, session, "  stage 12", "1/1")
	if err := session.Resize(ptytest.Size{Cols: 70, Rows: 18}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\x1b[H/stage\r")
	first := waitForVisibleTerminalText(t, session, "/ stage  1/36", "N prev", "n next")
	// The same button stays under the pointer as the count gains a digit.
	prev := terminalClickSequence(t, first, "N prev")
	writeTerminalInput(t, session, prev)
	waitForVisibleTerminalText(t, session, "/ stage  36/36", "stage 36")
	writeTerminalInput(t, session, prev)
	found := waitForVisibleTerminalText(t, session, "/ stage  35/36", "stage 35")
	clickTerminalLabel(t, session, found, "n next")
	waitForVisibleTerminalText(t, session, "/ stage  36/36")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "branch completed", "tab read")
	quitInteractiveSession(t, session)
}

func TestInteractiveLiveOutputDuringApprovalDelivery(t *testing.T) {
	for _, decision := range []protocol.AnswerDecision{protocol.DecisionAllow, protocol.DecisionDeny} {
		t.Run(string(decision), func(t *testing.T) {
			testLiveOutputDuringApprovalDelivery(t, decision)
		})
	}
}

func testLiveOutputDuringApprovalDelivery(t *testing.T, decision protocol.AnswerDecision) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	target, err := url.Parse(hosted.remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the command pending until the user has opened the live reader.
	resume := make(chan struct{})
	proxy := httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "runs.respond" {
			select {
			case <-req.Context().Done():
				return
			case <-resume:
			}
		}
		proxy.ServeHTTP(w, req)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(server.CloseClientConnections)
	hosted.remote.Endpoint = server.URL
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "exercise the shell branch\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Run contract checks", "1. Allow once")
	if decision == protocol.DecisionDeny {
		writeTerminalInput(t, session, "3\tmanual review")
		waitForVisibleTerminalText(t, session, "Deny once", "manual review")
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "f9 live", "ctrl+c stop")
	writeTerminalInput(t, session, "校对 e\u0301 ▪️ 🧑‍💻\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "esc deselect")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "esc close", "answered")
	close(resume)
	if decision == protocol.DecisionDeny {
		denied := waitForVisibleTerminalText(t, session, "esc close", "denied", "manual review", "r details")
		if strings.Contains(strings.Join(denied.Rows(), "\n"), "r output") {
			t.Fatal("the live reader retained a log after denial")
		}
	} else {
		waitForVisibleTerminalText(t, session, "esc close", "original", "done", "r details")
		writeTerminalInput(t, session, "r")
		waitForVisibleTerminalText(t, session, "Proposed arguments", "printf original", "r output")
	}
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "校对 e\u0301 ▪️ 🧑‍💻", "esc deselect")
	writeTerminalInput(t, session, "OK")
	waitForVisibleTerminalText(t, session, "校对 e\u0301 ▪️ OK", "enter send")
	quitInteractiveSession(t, session)
}

func TestInteractiveShellRereadKeepsNewRowsAndTheCompleteLog(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	advance := shellGate(t, hosted.workspace, "advance")
	finish := shellGate(t, hosted.workspace, "finish")
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 30}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "reread the build log\r")
	waitForVisibleTerminalText(t, s, "Watch staged output", "1. Allow once")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "row one", "background", "Read command output", "f9 live")
	writeTerminalInput(t, s, "draft!\x1b[D\x1b[20~")
	waitForVisibleTerminalText(t, s, "Read command output", "r details", "row one", "row stable")
	advance()
	waitForVisibleTerminalText(t, s, "3 lines", "row stable")
	writeTerminalInput(t, s, "q")
	check := func(screen *ptytest.Screen) {
		t.Helper()
		body := strings.Join(screen.Rows(), "\n")
		if strings.Count(body, "row one") != 1 || strings.Count(body, "row stable") != 2 {
			t.Fatalf("preview repeated old output or hid a new identical line:\n%s", body)
		}
	}
	check(waitForVisibleTerminalText(t, s, "enter queue", "draft!", "Read command output"))
	finish()
	check(waitForVisibleTerminalText(t, s, "row done", "branch completed", "enter send"))
	writeTerminalInput(t, s, "\t\x1b[Av")
	details := waitForVisibleTerminalText(t, s, "Read command output", "r output", "row done")
	clickTerminalLabel(t, s, details, "r output")
	waitForVisibleTerminalText(t, s, "r details", "row one", "row done")
	writeTerminalInput(t, s, "/row stable\r")
	waitForVisibleTerminalText(t, s, "/ row stable  1/2", "row done")
	writeTerminalInput(t, s, "q\t?")
	waitForVisibleTerminalText(t, s, "draft?!", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveShellReaderSurvivesHandoff(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	// Drop only the reader's first connection, leaving the Run and the
	// Runtime event stream intact. Hold recovery until the worker progresses.
	target, err := url.Parse(hosted.remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) }}
	var follows atomic.Int32
	disconnect := make(chan context.CancelFunc, 1)
	reconnect := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "shells.watch" {
			if follows.Add(1) == 1 {
				ctx, cancel := context.WithCancel(req.Context())
				defer cancel()
				disconnect <- cancel
				req = req.WithContext(ctx)
			} else {
				select {
				case <-req.Context().Done():
					return
				case <-reconnect:
				}
			}
		}
		proxy.ServeHTTP(w, req)
	}))
	t.Cleanup(server.Close)
	hosted.remote.Endpoint = server.URL
	split := shellGate(t, hosted.workspace, "split")
	advance := shellGate(t, hosted.workspace, "advance")
	finish := shellGate(t, hosted.workspace, "finish")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 22}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "follow through handoff\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Compile the workspace")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "builder ready", "f9 live")
	writeTerminalInput(t, session, "keep draft\x1b[20~")
	waitForVisibleTerminalText(t, session, "r details", "builder ready", "running")
	waitForVisibleTerminalText(t, session, "esc close", "builder ready", "background", "s stop")
	split()
	waitForVisibleTerminalText(t, session, "esc close", "phase ", "s stop")
	select {
	case cancel := <-disconnect:
		cancel()
	default:
		t.Fatal("reader did not attach to the live shell")
	}
	waitForVisibleTerminalText(t, session, "builder ready", "reconnecting")
	advance()
	close(reconnect)
	waitForVisibleTerminalText(t, session, "esc close", "phase 中文 builder linked", "r details")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Compile the workspace", "Proposed arguments", "r output")
	finish()
	writeTerminalInput(t, session, "r")
	screen := waitForVisibleTerminalText(t, session, "esc close", "builder done", "exit 0")
	if calls := follows.Load(); calls != 2 {
		t.Fatalf("output subscriptions = %d, want one and its recovery", calls)
	}
	for _, line := range []string{"builder ready", "builder linked", "builder done"} {
		if strings.Count(strings.Join(screen.Rows(), "\n"), line) != 1 {
			t.Fatalf("lost or duplicated output after handoff: %v", screen.Rows())
		}
	}
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "branch completed", "keep draft", "enter send")
	quitInteractiveSession(t, session)
}

func TestInteractiveFollowRetainedShellAfterHandoff(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	other := observePTYRuntime(t, hosted.remote)
	release := shellGate(t, hosted.workspace, "release")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 23}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "watch the background job\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Start the build watcher")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "watcher ready", "background · /shells", "branch completed", "tab read")
	writeTerminalInput(t, session, "/shells\r")
	waitForVisibleTerminalText(t, session, "Session shells", "watcher", "running")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "r details", "watcher ready", "running")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "tab read")
	writeTerminalInput(t, session, "keep draft\x1b[20~")
	waitForVisibleTerminalText(t, session, "Session shells", "watcher", "running")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "keep draft", "enter send")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "Session shells", "watcher", "running")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "r details", "watcher ready", "running", "s stop")
	writeTerminalInput(t, session, "s")
	waitForVisibleTerminalText(t, session, "Stop this process?", "Cancel")
	release()
	screen := waitForVisibleTerminalText(t, session, "esc close", "watcher finished", "exit 9", "d discard")
	if strings.Count(strings.Join(screen.Rows(), "\n"), "watcher ready") != 1 {
		t.Fatal("the original log was lost or appended twice while following the retained process")
	}
	writeTerminalInput(t, session, "d")
	waitForVisibleTerminalText(t, session, "Discard this log?", "Cancel")
	sessionID := readPTYSession(t, other).Info.ID
	shells, err := other.ListSessionShells(t.Context(), sessionID)
	if err != nil || len(shells) != 1 {
		t.Fatalf("second client could not find the log: %+v %v", shells, err)
	}
	if err := other.ReleaseSessionShell(t.Context(), protocol.ReleaseShellRequest{ShellKey: protocol.ShellKey{SessionID: sessionID, ShellID: shells[0].ID}, Version: shells[0].Version}); err != nil {
		t.Fatal(err)
	}
	screen = waitForVisibleTerminalText(t, session, "esc close", "discarded", "watcher finished")
	if rows := strings.Join(screen.Rows(), "\n"); strings.Contains(rows, "d discard") || strings.Contains(rows, "Discard this log?") {
		t.Fatalf("stale release action after another client discarded the log: %s", rows)
	}
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "keep draft", "enter send")
	quitInteractiveSession(t, session)
}

func TestInteractiveShellListTracksExit(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	release := shellGate(t, hosted.workspace, "release")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "watch the background job\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Start the build watcher")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "watcher ready", "tab read", "[1 shell]")
	writeTerminalInput(t, session, "report")
	status := waitForVisibleTerminalText(t, session, "report", "[1 shell]")
	clickTerminalLabel(t, session, status, "[1 shell]")
	waitForVisibleTerminalText(t, session, "Session shells", "running", "watcher")
	writeTerminalInput(t, session, "watcheR")
	waitForVisibleTerminalText(t, session, "watcheR", "enter read log", "ctrl+r running only")
	writeTerminalInput(t, session, "\x12")
	screen := waitForVisibleTerminalText(t, session, "watcheR", "ctrl+r show all", "running", "alt+s stop")
	clickTerminalLabel(t, session, screen, "alt+s stop")
	waitForVisibleTerminalText(t, session, "Stop this process?", "Cancel", "Stop process")
	release()
	waitForVisibleTerminalText(t, session, "watcheR", "No running shells", "ctrl+r show all")
	writeTerminalInput(t, session, "\x12")
	// The command behind the empty picker can itself contain "exit 9".
	// Only a finished row offers both reading and discarding its log.
	waitForVisibleTerminalText(t, session, "watcheR", "exit 9", "enter read log", "alt+d discard")
	writeTerminalInput(t, session, "\r")
	screen = waitForVisibleTerminalText(t, session, "watcher finished", "exit 9", "r details", "b list")
	clickTerminalLabel(t, session, screen, "b list")
	waitForVisibleTerminalText(t, session, "watcheR", "exit 9", "enter read log")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "watcher finished", "r details")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Command", "read -r line", "r output")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "watcher finished", "v select")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "enter quote")
	writeTerminalInput(t, session, "\r")
	screen = waitForVisibleTerminalText(t, session, "report", "> watcher ready", "enter send")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "[1 shell]") {
		t.Fatal("the finished command still appears as running")
	}
	writeTerminalInput(t, session, "\x1f")
	waitForVisibleTerminalText(t, session, "report", "enter send")
	quitInteractiveSession(t, session)
}

func TestInteractiveControlShellFromFilteredList(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	shellGate(t, hosted.workspace, "release")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "watch the background job\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Start the build watcher")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "watcher ready", "branch completed", "[1 shell]")
	sessionID := readPTYSession(t, connection).Info.ID
	shells, err := connection.ListSessionShells(t.Context(), sessionID)
	if err != nil || len(shells) != 1 || shells[0].State != protocol.ShellRunning {
		t.Fatalf("running watcher: %+v, %v", shells, err)
	}
	id := shells[0].ID
	writeTerminalInput(t, session, "pending note\x18")
	waitForVisibleTerminalText(t, session, "Shortcuts", "search keys or actions")
	writeTerminalInput(t, session, "session shells")
	waitForVisibleTerminalText(t, session, "alt+s", "Stop the selected shell", "alt+d", "Discard the selected log")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "pending note", "enter send")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "Session shells", "alt+s stop")
	writeTerminalInput(t, session, "wATcher")
	waitForVisibleTerminalText(t, session, "wATcher", "alt+s stop")
	writeTerminalInput(t, session, "\x1bs")
	waitForVisibleTerminalText(t, session, "Stop this process?", id, "Stop process")
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "wATcher", "stopped", "alt+d discard")
	shells, err = connection.ListSessionShells(t.Context(), sessionID)
	if err != nil || len(shells) != 1 || shells[0].ID != id || shells[0].State != protocol.ShellExited || shells[0].Signal == "" {
		t.Fatalf("stopped watcher: %+v, %v", shells, err)
	}
	writeTerminalInput(t, session, "\x1bd")
	waitForVisibleTerminalText(t, session, "Discard this log?", id, "Cancel")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "wATcher", "alt+d discard")
	clickTerminalLabel(t, session, screen, "alt+d discard")
	waitForVisibleTerminalText(t, session, "Discard this log?", id)
	writeTerminalInput(t, session, "\x1b[B\r")
	waitForVisibleTerminalText(t, session, "pending note", "enter send")
	if remaining, err := connection.ListSessionShells(t.Context(), sessionID); err != nil || len(remaining) != 0 {
		t.Fatalf("released watcher: %+v, %v", remaining, err)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveReadOffloadedShellOutput(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 110, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "inspect a paged build\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Collect build stages")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "received bounded preview", "tab read")
	var found bool
	for _, block := range readPTYSession(t, connection).Transcript() {
		if tool := block.Tool; tool != nil && tool.Name == "shell" {
			found = tool.ExitCode != nil && *tool.ExitCode == 7 && tool.OutputPage != nil &&
				tool.OutputPage.HasMore && tool.OutputPage.ShellID != "" && strings.Contains(tool.Output, "stage 2048")
		}
	}
	if !found {
		t.Fatalf("model offload lost the recorded command page, process status or handle: %v", screen.Rows())
	}
	screen = waitForVisibleTerminalText(t, session, "stage 4096", "more output", "exit 7")
	clickTerminalLabel(t, session, screen, "stage 4096")
	waitForVisibleTerminalText(t, session, "r details", "stage 4100", "exit 7", "d discard")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 0001")
	writeTerminalInput(t, session, "/")
	waitForVisibleTerminalText(t, session, "Find in the reader")
	writeTerminalInput(t, session, "stage 000\r")
	waitForVisibleTerminalText(t, session, "/ stage 000  1/9")
	if err := session.Resize(ptytest.Size{Cols: 78, Rows: 22}); err != nil {
		t.Fatal(err)
	}
	// Keep the next keystroke even if the new width is still being searched.
	writeTerminalInput(t, session, "n")
	waitForVisibleTerminalText(t, session, "stage 0002", "/ stage 000  2/9")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Command", "r output")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "stage 0002", "/ stage 000  2/9", "esc close")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Reading", "stage 4096", "exit 7")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "tab read")
	quitInteractiveSession(t, session)
}

func TestInteractiveControlRetainedShell(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	// Hold just the acknowledgement. The independent output stream still
	// delivers the real exit and makes the retained log releasable.
	target, err := url.Parse(hosted.remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	stopped, reply := make(chan struct{}), make(chan struct{})
	forward := sync.OnceFunc(func() { close(reply) })
	defer forward()
	server := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) },
		ModifyResponse: func(res *http.Response) error {
			if res.Request.Header.Get("X-Method") != "shells.stop" {
				return nil
			}
			close(stopped)
			select {
			case <-reply:
				return nil
			case <-res.Request.Context().Done():
				return res.Request.Context().Err()
			}
		},
	})
	t.Cleanup(server.Close)
	hosted.remote.Endpoint = server.URL
	shellGate(t, hosted.workspace, "release")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "watch the background job\r")
	waitForVisibleTerminalText(t, session, "╭─ Approve ", "Start the build watcher")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "watcher ready", "branch completed", "tab read")
	snapshot := readPTYSession(t, connection)
	list := func() []protocol.Shell {
		t.Helper()
		shells, err := connection.ListSessionShells(t.Context(), snapshot.Info.ID)
		if err != nil {
			t.Fatal(err)
		}
		return shells
	}
	shells := list()
	if len(shells) != 1 || shells[0].State != protocol.ShellRunning {
		t.Fatalf("shells = %+v, want one running watcher", shells)
	}
	id := shells[0].ID
	if err := session.Resize(ptytest.Size{Cols: 40, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "next build\x1b[20~")
	waitForVisibleTerminalText(t, session, "Session shells", "running")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "esc close", "watcher ready", "s stop", "live")
	clickTerminalLabel(t, session, screen, "s stop")
	waitForVisibleTerminalText(t, session, "Stop this process?", id, "Cancel", "Stop process")
	writeTerminalInput(t, session, "\rr")
	waitForVisibleTerminalText(t, session, "Command", "r output")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "watcher ready", "s stop")
	if current := list(); len(current) != 1 || current[0].State != protocol.ShellRunning {
		t.Fatalf("default confirmation stopped the watcher: %+v", current)
	}
	writeTerminalInput(t, session, "s")
	waitForVisibleTerminalText(t, session, "Stop this process?", id)
	writeTerminalInput(t, session, "\x1b[B\r")
	screen = waitForVisibleTerminalText(t, session, "watcher ready", "stopped", "d discard")
	if current := list(); len(current) != 1 || current[0].ID != id || current[0].State != protocol.ShellExited || current[0].Signal == "" {
		t.Fatalf("stop did not retain the original log: %+v", current)
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("missing stop receipt after the watcher exited")
	}
	clickTerminalLabel(t, session, screen, "d discard")
	waitForVisibleTerminalText(t, session, "Discard this log?", id, "Cancel")
	writeTerminalInput(t, session, "\x03r")
	waitForVisibleTerminalText(t, session, "Command", "r output")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "watcher ready", "d discard")
	writeTerminalInput(t, session, "d")
	waitForVisibleTerminalText(t, session, "Discard this log?", id)
	if err := session.Resize(ptytest.Size{Cols: 100, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, id, "Discard this log?")
	writeTerminalInput(t, session, "\x1b[B\r")
	screen = waitForVisibleTerminalText(t, session, "next build", "watcher ready", "enter send")
	if current := list(); len(current) != 0 {
		t.Fatalf("released watcher is still listed: %+v", current)
	}
	forward()
	clickTerminalLabel(t, session, screen, "watcher ready")
	waitForVisibleTerminalText(t, session, "esc close", "watcher ready", "recorded page", "r details")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "Reading", "next build")
	quitInteractiveSession(t, session)
}
