package testsupport

import (
	"context"
	"testing"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/frame/runtime/managed"
)

func NewProcessRunner(t testing.TB, deployment localruntime.Distribution, directory string) *managed.Supervisor {
	t.Helper()
	const timeout = 10 * time.Second
	daemon, err := managed.NewDaemon(deployment.RunnerExecutable(), directory, timeout, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := daemon.Close(ctx); err != nil {
			t.Errorf("close process runner: %v", err)
		}
	})
	return daemon
}

func StartRecoveryRunner(t testing.TB, deployment localruntime.Distribution, directory string) *managed.Supervisor {
	t.Helper()
	daemon := NewProcessRunner(t, deployment, directory)
	// Only the process that starts the Frame daemon can close it after the crash helper exits.
	if _, err := daemon.Identity(t.Context()); err != nil {
		t.Fatal(err)
	}
	return daemon
}
