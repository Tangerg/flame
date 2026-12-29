package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/backendtest"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func openHooks(t *testing.T, data string) (frame.Service, func()) {
	t.Helper()
	unit, err := newUnit(data)
	if err != nil {
		t.Fatal(err)
	}
	setup, release := backendtest.NewSetup(t)
	prepared, err := unit.Open(t.Context(), setup)
	if err != nil {
		t.Fatal(err)
	}
	return prepared.Exports[contribution], release
}

func hookContext(t *testing.T) context.Context {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: "hook-test", Origin: extension.Automatic, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "hooks"}})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestOriginalHookCommandReceiptSurvivesRestartWithoutRepeatingItsEffect(t *testing.T) {
	cwd := t.TempDir()
	data := t.TempDir()
	hooks, release := openHooks(t, data)
	method, err := hookprovider.EvaluateMethod()
	if err != nil {
		t.Fatal(err)
	}
	request := hookprovider.Evaluation{Rules: []hook.Hook{{Event: hook.PreToolUse, Scope: hook.ScopeGlobal, Source: cwd, Command: `printf x >> effect; printf '%s' '{"decision":"deny","reason":"policy"}'`, TimeoutMillis: 1000}}, Input: hook.Input{Event: hook.PreToolUse, CWD: cwd}}
	first, err := method.Command(hookContext(t), hooks, "original", request)
	if err != nil || first.Decision.Verdict != hook.CommandDeny {
		t.Fatalf("original=%+v, %v", first, err)
	}
	release()
	hooks, release = openHooks(t, data)
	replayed, err := method.Command(hookContext(t), hooks, "original", request)
	if err != nil || replayed.Decision.Reason != "policy" {
		t.Fatalf("original receipt=%+v, %v", replayed, err)
	}
	changed := request
	changed.Rules = []hook.Hook{request.Rules[0]}
	changed.Rules[0].Command = `printf y >> effect`
	if _, err := method.Command(hookContext(t), hooks, "original", changed); err == nil {
		t.Fatal("original command identity accepted changed input")
	}

	release()

	// Simulate an evaluation that was interrupted after its command had
	// already changed the filesystem.
	db, err := sql.Open("sqlite", filepath.Join(data, commandsFile))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), "UPDATE commands SET reply=NULL WHERE id=?", "original")
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	hooks, _ = openHooks(t, data)
	_, err = method.Command(hookContext(t), hooks, "original", request)
	if _, refused := frame.RefusalOf(err); err == nil || refused {
		t.Fatalf("interrupted evaluation has a definite end: %v", err)
	}
	bytes, err := os.ReadFile(filepath.Join(cwd, "effect"))
	if err != nil || string(bytes) != "x" {
		t.Fatalf("original effect=%q, %v", bytes, err)
	}
}

func TestDiscoverySkipsUntrustedProjectConfigurationUnderItsCapturedRoot(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	writeHooks(t, home, `{"hooks":[{"event":"SessionStart","inject":"global"}]}`)
	writeHooks(t, cwd, `{ broken project rules`)
	hooks, _ := openHooks(t, t.TempDir())
	method, err := hookprovider.DiscoverMethod()
	if err != nil {
		t.Fatal(err)
	}
	request := hookprovider.Discovery{CWD: cwd, RepositoryRoot: cwd, Home: home}
	result, err := method.Query(hookContext(t), hooks, request)
	if err != nil || len(result) != 1 || result[0].Inject != "global" || result[0].Scope != hook.ScopeGlobal {
		t.Fatalf("untrusted discovery=%+v, %v", result, err)
	}
	request.IncludeRepository = true
	if _, err := method.Query(hookContext(t), hooks, request); err == nil {
		t.Fatal("inspection hid malformed project rules")
	}
}
