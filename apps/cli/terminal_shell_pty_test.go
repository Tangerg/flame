//go:build unix

package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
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
	connection := observePTYRuntime(t, hosted.endpoint)
	advance := shellGate(t, hosted.workspace, "advance")
	finish := shellGate(t, hosted.workspace, "finish")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 23}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "follow the build log\r")
	waitForVisibleTerminalText(t, session, "Tool approval", "Build the workspace", "1. Allow once")
	writeTerminalInput(t, session, "\r")
	screen := waitForVisibleTerminalText(t, session, "stage 36", "进度 25%", "[1 tool]", "enter queue", "f9 live")
	rows := strings.Join(screen.Rows(), "\n")
	for _, unwanted := range []string{"[32m", "obsolete progress", "discarded"} {
		if strings.Contains(rows, unwanted) {
			t.Fatalf("terminal control data or replaced progress was displayed: %s", rows)
		}
	}
	writeTerminalInput(t, session, "preserve my draft")
	screen = waitForVisibleTerminalText(t, session, "preserve my draft", "[1 tool]")
	clickTerminalLabel(t, session, screen, "[1 tool]")
	waitForVisibleTerminalText(t, session, "Reader", "进度 25%", "r details")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "preserve my draft", "f9 live")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "Reader", "进度 25%", "100%", "running")
	writeTerminalInput(t, session, "\x1b[H")
	waitForVisibleTerminalText(t, session, "stage 01", "follow")
	writeTerminalInput(t, session, "v")
	waitForVisibleTerminalText(t, session, "enter quote")
	advance()
	waitForVisibleTerminalText(t, session, "stage 01", "paused")
	writeTerminalInput(t, session, "\x1b[27u")
	screen = waitForVisibleTerminalText(t, session, "stage 01", "follow", "v select")
	clickTerminalLabel(t, session, screen, "follow")
	screen = waitForVisibleTerminalText(t, session, "stage 36", "进度 75%", "100%")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "进度 25%") {
		t.Fatal("progress update produced a second line")
	}
	finish()
	waitForVisibleTerminalText(t, session, "Reader", "built 36 targets", "done")
	writeTerminalInput(t, session, "r")
	waitForVisibleTerminalText(t, session, "Command · Build the workspace", "Arguments")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "built 36 targets", "branch completed", "preserve my draft", "enter send")
	for _, block := range readPTYSession(t, connection).Transcript {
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

func TestInteractiveFollowRetainedShellAfterHandoff(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	release := shellGate(t, hosted.workspace, "release")
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 98, Rows: 23}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "watch the background job\r")
	waitForVisibleTerminalText(t, session, "Tool approval", "Start the build watcher")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "watcher ready", "background · /shells", "branch completed", "enter send")
	writeTerminalInput(t, session, "/shells\r")
	waitForVisibleTerminalText(t, session, "Session shells", "watcher", "running")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Reader", "watcher ready", "running")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "enter send")
	writeTerminalInput(t, session, "keep draft\x1b[20~")
	waitForVisibleTerminalText(t, session, "Session shells", "watcher", "running")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "keep draft", "enter send")
	writeTerminalInput(t, session, "\x1b[20~")
	waitForVisibleTerminalText(t, session, "Session shells", "watcher", "running")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "Reader", "watcher ready", "running")
	release()
	screen := waitForVisibleTerminalText(t, session, "Reader", "watcher finished", "exit 9")
	if strings.Count(strings.Join(screen.Rows(), "\n"), "watcher ready") != 1 {
		t.Fatal("the original log was lost or appended twice while following the retained process")
	}
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "keep draft", "enter send")
	quitInteractiveSession(t, session)
}
