//go:build darwin

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	frame "github.com/Tangerg/frame/sdk/go"

	rpc "github.com/Tangerg/flame/plugins/sandbox/internal/contract"
	"github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestNativeExecutionConfinesEffectsAndReplaysTheOriginalOutcomeAfterReopen(t *testing.T) {
	data, home := t.TempDir(), t.TempDir()
	secret := filepath.Join(home, "secret")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(secret, []byte("private-home-content"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLAME_SANDBOX_SECRET", "parent-credential")
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
	input := wire.ExecuteInput{Script: "printf inside > private-file; test ! -r " + quote(secret) + " || exit 91; test ! -r " + quote(outside) + " || exit 93; if printf changed > " + quote(outside) + "; then exit 92; fi; printf '%s' \"${FLAME_SANDBOX_SECRET-unset}\"; exit 7", TimeoutMillis: 3000}
	encoded, _ := framevalue.EncodeJSON(input)
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "sandbox.db")
	db, err := openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	runner, err := newRunner(db, filepath.Join(data, "scratch"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "original", encoded))
	if err != nil || result.Status != sandbox.Completed || result.ExitCode != 7 || result.Stdout.Content != "unset" {
		t.Fatalf("native isolation lost its outcome: %+v %v", result, err)
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "original" {
		t.Fatalf("sandbox wrote outside its scratch root: %q %v", content, err)
	}
	if entries, err := os.ReadDir(runner.scratch); err != nil || len(entries) != 0 {
		t.Fatalf("known execution retained its scratch files: %v %v", entries, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runner, err = newRunner(db, filepath.Join(data, "reopened"))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "original", encoded))
	if err != nil || !reflect.DeepEqual(replay, result) {
		t.Fatalf("replay changed the original outcome: %+v %v", replay, err)
	}
	if _, err := os.Stat(runner.scratch); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replay allocated another workspace: %v", err)
	}
	changed := wire.ExecuteInput{Script: "exit 0", TimeoutMillis: 3000}
	changedJSON, _ := framevalue.EncodeJSON(changed)
	if _, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "original", changedJSON)); !errors.Is(err, frame.ErrConflict) {
		t.Fatalf("accepted identity changed script: %v", err)
	}
	binary := wire.ExecuteInput{Script: "printf '\\377'", TimeoutMillis: 3000}
	binaryJSON, _ := framevalue.EncodeJSON(binary)
	output, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "binary", binaryJSON))
	raw, decodeErr := base64.StdEncoding.DecodeString(output.Stdout.Content)
	if err != nil || decodeErr != nil || output.Stdout.Encoding != sandbox.Base64 || string(raw) != "\xff" {
		t.Fatalf("binary stdout was replaced: %+v %v %v", output, err, decodeErr)
	}
	deadline := wire.ExecuteInput{Script: "sleep 10 & wait", TimeoutMillis: 100}
	deadlineJSON, _ := framevalue.EncodeJSON(deadline)
	timed, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "deadline", deadlineJSON))
	if err != nil || timed.Status != sandbox.TimedOut || timed.DurationMillis > 3000 {
		t.Fatalf("timeout did not terminate the command group: %+v %v", timed, err)
	}
}

func TestUnknownNativeCommandCannotAcquireANewWorkspaceAfterRestart(t *testing.T) {
	data := t.TempDir()
	path := filepath.Join(data, "sandbox.db")
	db, err := openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(data, "blocked")
	if err := os.WriteFile(blocked, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	runner, err := newRunner(db, blocked)
	if err != nil {
		t.Fatal(err)
	}
	contracts, _ := rpc.NewContracts()
	input := wire.ExecuteInput{Script: "printf should-not-run", TimeoutMillis: 1000}
	encoded, _ := framevalue.EncodeJSON(input)
	_, err = runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "unknown", encoded))
	if op, ok := errors.AsType[*os.PathError](err); !ok || op.Path != blocked {
		t.Fatalf("unexpected failure became a refusal: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runner, err = newRunner(db, filepath.Join(data, "scratch"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "unknown", encoded)); !errors.Is(err, pluginstorage.ErrCommandUnconfirmed) {
		t.Fatalf("unknown admission repeated work: %v", err)
	}
	invalid := wire.ExecuteInput{Script: "printf before\x00after", TimeoutMillis: 1000}
	invalidJSON, _ := framevalue.EncodeJSON(invalid)
	for range 2 {
		_, err := runner.execute(scriptCommand(t, contracts.Execute.Method().Name(), "invalid", invalidJSON))
		refusal, known := frame.RefusalOf(err)
		if !known || refusal.Code != "invalid_program" {
			t.Fatalf("local refusal did not settle before execution: %v", err)
		}
	}
	if _, err := os.Stat(runner.scratch); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unconfirmed or invalid command acquired a workspace: %v", err)
	}
}

func scriptCommand(t *testing.T, method, id string, input framevalue.JSON) (context.Context, frame.Invocation, wire.ExecuteInput) {
	t.Helper()
	command, err := frame.NewCommandInvocation(id, method, input)
	if err != nil {
		t.Fatal(err)
	}
	var value wire.ExecuteInput
	if err := input.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return t.Context(), command, value
}
