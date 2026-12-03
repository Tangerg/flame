package terminal

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/uitest"
)

func runUIFromConfig(t *testing.T, config Config) (*uitest.Host, func(), func() *workbench.Store) {
	t.Helper()
	if config.OpenWorkbench == nil {
		config.OpenWorkbench = persistentTestWorkbench(t.TempDir())
	}
	openWorkbench, currentWorkbench := observeTestWorkbench(config.OpenWorkbench)
	config.OpenWorkbench = openWorkbench
	host := uitest.New(t, uitest.Config{Width: 96, Height: 28})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- runScreen(ctx, config, &handoverTestHost{Host: host})
	}()

	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			if err := <-done; err != nil {
				t.Errorf("terminal session stopped with %v", err)
			}
		})
	}
	t.Cleanup(stop)
	return host, stop, currentWorkbench
}

type handoverTestHost struct {
	*uitest.Host
	handing atomic.Bool
}

func (h *handoverTestHost) Hand(prepare, run func() error) error {
	if !h.handing.CompareAndSwap(false, true) {
		return term.ErrHandoverActive
	}
	defer h.handing.Store(false)
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	if run != nil {
		return run()
	}
	return nil
}

func waitForTerminalState(t *testing.T, ctx context.Context, label string, read func() (bool, error)) {
	t.Helper()
	const probeInterval = 20 * time.Millisecond
	probe := time.NewTicker(probeInterval)
	defer probe.Stop()
	for {
		ready, err := read()
		if err != nil {
			t.Fatalf("read %s: %v", label, err)
		}
		if ready {
			return
		}
		select {
		case <-probe.C:
		case <-ctx.Done():
			t.Fatalf("waiting for %s: %v", label, context.Cause(ctx))
		}
	}
}
