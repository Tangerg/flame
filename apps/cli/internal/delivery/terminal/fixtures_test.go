package terminal

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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

func waitForPromptOrder(t *testing.T, ctx context.Context, conn session.Observer, id string, want []string) conversation.View {
	t.Helper()
	watch := runworkflow.Watch{Open: func(ctx context.Context) (conversation.Observation, error) { return conn.ObserveSession(ctx, id) }}
	var view conversation.View
	var got []string
	for event, err := range watch.Events(ctx) {
		if err != nil {
			t.Fatalf("waiting for %q, saw %q: %v", want, got, err)
		}
		update, err := event.Resolve(view)
		if err != nil {
			t.Fatal(err)
		}
		if update.Snapshot == nil {
			continue
		}
		view = *update.Snapshot
		got = nil
		for _, block := range view.Transcript() {
			if block.Kind == conversation.BlockUser {
				got = append(got, block.Text)
			}
		}
		if len(got) > len(want) || !slices.Equal(got, want[:len(got)]) {
			t.Fatalf("prompts out of order: got %q, want %q", got, want)
		}
		if len(got) == len(want) && view.Info.ActiveRootID == "" {
			return view
		}
	}
	t.Fatalf("watch ended while waiting for %q, saw %q", want, got)
	return view
}
