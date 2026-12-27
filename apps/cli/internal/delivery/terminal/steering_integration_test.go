package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestAcceptedSteerSettlesEvenWhenTheFollowingDraftCannotBeSaved(t *testing.T) {
	provider, entered, _ := openSteeringModel(t)
	connection, source := openTerminalIntegrationRuntime(t, provider)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	observed := make(chan runworkflow.Admission, 1)
	release := make(chan struct{})
	backend := &heldTerminalSteerReceipt{Connection: connection, accepted: observed, release: release}
	directory := t.TempDir()
	config := sessionNavigationConfig(backend, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, stop, currentStore := runUIFromConfig(t, config)
	defer stop()
	host.Shows(t, "Ask flame")
	if !host.Type("start the held model call") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the opening prompt")
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("Runtime did not enter the loopback provider", context.Cause(ctx))
	}
	host.Shows(t, "holding the first model call")
	const instruction = "    remember the accepted steering instruction  "
	if !host.Type("/steer "+instruction) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the steering command")
	}
	select {
	case receipt := <-observed:
		if receipt.UserItemID == "" {
			t.Fatal("Runtime accepted steering without its user item identity")
		}
	case <-ctx.Done():
		t.Fatal("Runtime did not accept steering", context.Cause(ctx))
	}
	if _, pending := currentStore().PendingSteer(source.ID); !pending {
		t.Fatal("the original steer was never staged in the Workbench")
	}
	const draft = "following draft whose write is refused"
	database := inspectSessionWorkbench(t, directory)
	if _, err := database.ExecContext(ctx, `CREATE TRIGGER refuse_following_draft
		BEFORE INSERT ON drafts WHEN instr(new.document, 'following draft whose write is refused') > 0
		BEGIN SELECT RAISE(ABORT, 'following draft refused'); END`); err != nil {
		t.Fatal(err)
	}
	if !host.Type(draft) {
		t.Fatal("terminal refused the following draft")
	}
	host.Shows(t, draft)
	host.Shows(t, "could not save the draft")
	close(release)
	waitForTerminalState(t, ctx, "the accepted steer to leave the Workbench journal", func() (bool, error) {
		_, pending := currentStore().PendingSteer(source.ID)
		return !pending, nil
	})
	host.Shows(t, draft)
	if _, err := database.ExecContext(ctx, "DROP TRIGGER refuse_following_draft"); err != nil {
		t.Fatal(err)
	}
	stop()
	reopened, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	if _, pending := reopened.PendingSteer(source.ID); pending {
		t.Fatal("accepted steer is still pending after reopening")
	}
	if !slices.ContainsFunc(reopened.History(), func(message authoring.Message) bool { return message.Text == instruction }) {
		t.Fatal("the accepted steering instruction is missing from history")
	}
	if saved, _ := reopened.Draft(source.ID); saved.Text != draft {
		t.Fatalf("following draft = %q, want %q", saved.Text, draft)
	}
}

type heldTerminalSteerReceipt struct {
	*runtimebinding.Connection
	accepted chan<- runworkflow.Admission
	release  <-chan struct{}
}

func (r *heldTerminalSteerReceipt) SteerRun(request authoring.SteerRun) mutation.Delivery[runworkflow.Admission] {
	delivery := r.Connection.SteerRun(request)
	send := delivery.Send
	delivery.Send = func(ctx context.Context, id mutation.CommandID) (runworkflow.Admission, error) {
		receipt, err := send(ctx, id)
		if err != nil {
			return receipt, err
		}
		r.accepted <- receipt
		select {
		case <-r.release:
			return receipt, nil
		case <-ctx.Done():
			return receipt, context.Cause(ctx)
		}
	}
	return delivery
}

func TestReopenedTerminalReturnsUnreadSteersWhenTheRunStops(t *testing.T) {
	for _, where := range []string{"empty composer", "following draft"} {
		t.Run(where, func(t *testing.T) {
			provider, _, _ := openSteeringModel(t)
			connection, source := openTerminalIntegrationRuntime(t, provider)
			config := sessionNavigationConfig(connection, source)
			config.OpenWorkbench = persistentTestWorkbench(t.TempDir())
			host, stop, store := runUIFromConfig(t, config)
			host.Shows(t, "Ask flame")
			if !host.Type("review now") || !host.Press(input.Enter) {
				t.Fatal("terminal refused the first turn")
			}
			host.Shows(t, "holding the first model call")
			instructions := []string{"also check tests", "review the release notes"}
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			for _, instruction := range instructions {
				if !host.Type("/steer "+instruction) || !host.Press(input.Enter) {
					t.Fatal("terminal refused the steering command")
				}
				waitForTerminalState(t, ctx, "the accepted instruction in history", func() (bool, error) {
					last, ok := store().LastPrompt()
					return ok && last.Text == instruction, nil
				})
			}
			const draft = "my next question"
			want := strings.Join(instructions, "\n\n")
			if where == "following draft" {
				want = draft
				if !host.Type(draft) {
					t.Fatal("terminal refused the following draft")
				}
				host.Shows(t, "❯ "+draft)
			}
			stop()

			host, stop, _ = runUIFromConfig(t, config)
			host.Shows(t, "2 steering  "+instructions[1])
			if where == "empty composer" {
				if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
					t.Fatal("terminal refused the cancel key")
				}
				host.Shows(t, "❯ "+instructions[0])
				host.Shows(t, instructions[1])
			} else {
				host.Shows(t, "❯ "+draft)
				active, err := connection.GetSession(t.Context(), source.ID)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := connection.CancelRun(t.Context(), active.CancelRequest(active.Info.ActiveRootID, "stopped elsewhere")); err != nil {
					t.Fatal(err)
				}
				host.Shows(t, "it is in the history")
				host.Shows(t, "❯ "+draft)
			}
			host.Hides(t, "steering  ")
			stop()

			host, _, store = runUIFromConfig(t, config)
			host.Shows(t, "Canceled")
			host.Hides(t, "steering  ")
			if saved, _ := store().Draft(source.ID); saved.Text != want {
				t.Fatalf("reopened draft = %q, want %q", saved.Text, want)
			}
			history := store().History()
			for _, instruction := range instructions {
				if !slices.ContainsFunc(history, func(m authoring.Message) bool { return m.Text == instruction }) {
					t.Fatalf("instruction %q left history", instruction)
				}
			}
			view, err := connection.GetSession(t.Context(), source.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(view.Items.Inputs) != len(instructions) {
				t.Fatalf("steers after reopening and stopping = %+v", view.Items.Inputs)
			}
			for _, item := range view.Items.Inputs {
				if item.Delivery.Disposition != protocol.InputNotApplied {
					t.Fatalf("delivery after stopping = %+v", item.Delivery)
				}
			}
		})
	}
}

func TestObservedSteerReleasesTheNextPromptWhileLookupIsUnavailable(t *testing.T) {
	provider, _, finish := openSteeringModel(t)
	connection, source := terminalProxy(t, provider, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "inputs.get" {
			next.ServeHTTP(httptest.NewRecorder(), req)
			<-req.Context().Done()
			return
		}
		next.ServeHTTP(w, req)
	})
	notifications := make(chan struct{})
	close(notifications)
	backend := &delayedSessionUpdates{delayedSessionNotifications: delayedSessionNotifications{connection, notifications}}
	host, _, store := runUIFromConfig(t, sessionNavigationConfig(backend, source))
	host.Shows(t, "Ask flame")
	if !host.Type("review now") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the first turn")
	}
	host.Shows(t, "holding the first model call")

	// Let the command receipt get ahead of the watch this time.
	release := backend.hold()
	if !host.Type("/steer also check tests") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the steering command")
	}
	host.Shows(t, "steering  also check tests")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	waitForTerminalState(t, ctx, "the steering receipt to reach the workbench", func() (bool, error) {
		_, pending := store().PendingSteer(source.ID)
		return !pending, nil
	})
	release()
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	host.Shows(t, "Canceled")
	host.Shows(t, "❯ also check tests")
	finish()
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused the returned message")
	}
	host.Shows(t, "completed")
	view, err := connection.GetSession(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	for _, block := range view.Transcript() {
		if block.Kind == conversation.BlockUser {
			sent = append(sent, block.Text)
		}
	}
	if !slices.Equal(sent, []string{"review now", "also check tests"}) {
		t.Fatalf("submitted prompts = %q", sent)
	}
}
