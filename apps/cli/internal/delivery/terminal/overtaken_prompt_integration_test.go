package terminal

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestEditedPromptOvertakenByAnotherClientGoesOutAfterThatRun(t *testing.T) {
	t.Run("refused during the competing run", func(t *testing.T) { testOvertakenPrompt(t, protocol.RunStatusRunning) })
	t.Run("refused after the competing run", func(t *testing.T) { testOvertakenPrompt(t, protocol.RunStatusFinished) })
}

func testOvertakenPrompt(t *testing.T, refuseAt protocol.RunStatus) {
	const theirs, wording = "written by another client", "the edited follow-up"
	provider, finish := runtimefixture.PausedInteractiveModel(t)
	sending, overtaken := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(overtaken) })
	t.Cleanup(release)
	var reached atomic.Bool
	connection, session := terminalProxy(t, provider, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "runs.start" && reached.CompareAndSwap(false, true) {
			close(sending)
			select {
			case <-overtaken:
			case <-req.Context().Done():
				return
			}
		}
		next.ServeHTTP(w, req)
	})
	directory := t.TempDir()
	seedEditedPrompt(t, directory, session.ID, wording)

	config := sessionNavigationConfig(connection, session)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "1 queued")
	if !host.Type("/clear") || !host.Press(input.Enter) {
		t.Fatal("terminal refused to clear the screen")
	}
	host.Shows(t, "cleared")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	watch, err := connection.ObserveSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused to send the waiting prompt")
	}
	select {
	case <-sending:
	case <-ctx.Done():
		t.Fatal("the waiting prompt did not leave the terminal")
	}

	view := watch.Snapshot
	target, err := view.Session().StartTarget()
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := connection.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: theirs}},
	}).Begin(ctx, connection.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	if refuseAt == protocol.RunStatusFinished {
		finish()
	}
	released := false
	for event, err := range watch.Updates {
		if err != nil {
			t.Fatal(err)
		}
		update, err := event.Resolve(view)
		if err != nil {
			t.Fatal(err)
		}
		if update.Snapshot == nil {
			continue
		}
		view = *update.Snapshot
		if len(view.Items.Runs) > 1 {
			break
		}
		run, ok := view.RunByID(admitted.RootRunID)
		if released || !ok || run.Status != refuseAt {
			continue
		}
		// The new title proves the terminal has observed the competing
		// Run at this boundary before the local Start is refused.
		title := "Another window"
		if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: session.ID, Version: view.Info.Version, Title: &title,
		}); err != nil {
			t.Fatal(err)
		}
		host.Shows(t, "Flame  "+title)
		release()
		released = true
		if refuseAt == protocol.RunStatusRunning {
			host.Shows(t, theirs)
			host.Shows(t, "1 queued")
			if _, err := connection.CancelRun(ctx, view.CancelRequest(run.ID, "the other client changed its mind")); err != nil {
				t.Fatal(err)
			}
		}
	}
	var sent []string
	for _, block := range view.Transcript() {
		if block.Kind == conversation.BlockUser {
			sent = append(sent, block.Text)
		}
	}
	if !slices.Equal(sent, []string{theirs, wording}) {
		t.Fatalf("messages after the competing run = %q", sent)
	}
}

func seedEditedPrompt(t *testing.T, directory, sessionID, wording string) {
	t.Helper()
	store, err := persistentTestWorkbench(directory)()
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := store.Queue().Enqueue(sessionID, authoring.Message{Text: "the first wording"}, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Queue().Update(sessionID, prompt, authoring.Message{Text: wording}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}
