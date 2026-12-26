package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/oolong/ui/core/process"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestCommandsWorkBesideTheOnlyOpenTerminal(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	binary, size := standaloneBinary(t), ptytest.Size{Cols: 92, Rows: 24}
	environment := append(terminalTestEnvironment(t, nil),
		"FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	inWorkspace := []string{"--workspace", hosted.workspace, "--notifications=false"}
	terminal := launchTerminalPTY(t, size, environment, inWorkspace...)
	waitForVisibleTerminalText(t, terminal, "Ask flame")

	result := decodeCommandJSON[struct {
		SessionID string `json:"sessionId"`
	}](t, runTestBinary(t, binary, environment, "run", "--workspace", hosted.workspace, "--json", "sent beside the terminal"), "run result")
	fork := strings.TrimSpace(string(runTestBinary(t, binary, environment, "sessions", "fork", result.SessionID)))
	if deleted := strings.TrimSpace(string(runTestBinary(t, binary, environment, "sessions", "delete", fork, "--yes"))); fork == "" || deleted != fork {
		t.Fatalf("deleted session = %q; want the fork %q", deleted, fork)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	second, err := ptytest.Start(ctx, ptytest.Config{Size: size, Env: environment}, binary, inWorkspace...)
	if err != nil {
		t.Fatal(err)
	}
	shown := second.Transcript().WaitFor(ctx, "another flame terminal is working with this Runtime")
	ended, closed := second.Wait(ctx), second.Close()
	if exit, failed := errors.AsType[*process.ExitError](ended); shown != nil || !failed || exit.Code != 1 {
		t.Fatalf("second terminal ended with %v", errors.Join(shown, ended, closed))
	}

	writeTerminalInput(t, terminal, "sent from the terminal\r")
	waitForVisibleTerminalText(t, terminal, "input received")
	quitInteractiveSession(t, terminal)
}
