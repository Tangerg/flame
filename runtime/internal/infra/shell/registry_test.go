package shell

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/sandbox"
)

func shellWorkspace(t *testing.T) session.Workspace {
	t.Helper()
	bound, err := directoryid.Bind(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return bound
}

func unconfinedShells(t *testing.T) *Registry {
	t.Helper()
	shells, err := NewRegistry(Config{Program: "/bin/sh", Environment: os.Environ(), Unconfinable: sandbox.ErrUnavailable})
	if err != nil {
		t.Fatal(err)
	}
	return shells
}

func TestLaunchIsolatedWithoutConfinerFailsClosed(t *testing.T) {
	cause := errors.New("sandbox: read-only path must be absolute")
	shells, err := NewRegistry(Config{Program: "/bin/sh", Unconfinable: cause})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shells.Close() })
	if _, err := shells.Launch(t.Context(), session.ShellOrigin{SessionID: ""}, shellWorkspace(t), "true", 0, true); !errors.Is(err, cause) {
		t.Fatalf("isolated launch error = %v, want the confiner's cause", err)
	}
	if _, err := shells.Launch(t.Context(), session.ShellOrigin{SessionID: ""}, shellWorkspace(t), "true", 0, false); err != nil {
		t.Fatalf("non-isolated launch should succeed: %v", err)
	}
}

func TestLaunchFailureReturnsTheOriginalProcessError(t *testing.T) {
	program := filepath.Join(t.TempDir(), "shell")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	shells, err := NewRegistry(Config{Program: program, Unconfinable: sandbox.ErrUnavailable})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shells.Close() })
	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	if sh, err := shells.Launch(t.Context(), session.ShellOrigin{SessionID: "s1"}, shellWorkspace(t), "true", 0, false); sh != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("launch a missing executable = (%p, %v), want no shell and original OS error", sh, err)
	}
}

func waitDone(t *testing.T, sh *Shell) {
	t.Helper()
	select {
	case <-sh.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("shell did not finish in time")
	}
}
