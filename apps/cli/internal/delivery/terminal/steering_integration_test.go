package terminal

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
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

func openSteeringTurn(t *testing.T, config Config) (*uitest.Host, func(), func() *workbench.Store) {
	t.Helper()
	host, stop, store := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")
	invokeTerminalAction(t, host, "review now")
	host.Shows(t, "holding the first model call")
	return host, stop, store
}

func waitForSteerHistory(t *testing.T, ctx context.Context, store *workbench.Store, instruction string) {
	t.Helper()
	waitForTerminalState(t, ctx, "the steering instruction in history", func() (bool, error) {
		message, ok := store.LastPrompt()
		return ok && message.Text == instruction, nil
	})
}

func stopSteeredRun(t *testing.T, ctx context.Context, conn *runtimebinding.Connection, id string) {
	t.Helper()
	active, err := conn.GetSession(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.CancelRun(ctx, active.CancelRequest(active.Info.ActiveRootID, "stopped elsewhere")); err != nil {
		t.Fatal(err)
	}
	waitForTerminalState(t, ctx, "the original Run to stop", func() (bool, error) {
		view, err := conn.GetSession(ctx, id)
		return view.Info.ActiveRootID == "", err
	})
}

func TestStoppedSteerSurvivesAWorkbenchWriteFailure(t *testing.T) {
	for _, step := range []string{"receipt", "return"} {
		t.Run(step, func(t *testing.T) {
			provider, _, _ := openSteeringModel(t)
			conn, source := openTerminalIntegrationRuntime(t, provider)
			accepted := make(chan runworkflow.Admission, 1)
			release := make(chan struct{})
			backend := &heldTerminalSteerReceipt{Connection: conn, accepted: accepted, release: release}
			directory := t.TempDir()
			config := sessionNavigationConfig(backend, source)
			config.OpenWorkbench = persistentTestWorkbench(directory)
			host, stop, store := openSteeringTurn(t, config)
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			const instruction = "check the tests too"
			invokeTerminalAction(t, host, "/steer "+instruction)
			var receipt runworkflow.Admission
			select {
			case receipt = <-accepted:
			case <-ctx.Done():
				t.Fatal("Runtime did not accept the steering instruction")
			}
			database := inspectSessionWorkbench(t, directory)
			write := "UPDATE"
			if step == "return" {
				write = "DELETE"
			}
			if _, err := database.ExecContext(ctx, "CREATE TRIGGER refuse_steer BEFORE "+write+" ON steers BEGIN SELECT RAISE(ABORT, 'steer write refused'); END"); err != nil {
				t.Fatal(err)
			}
			close(release)
			const warning = "could not record your message"
			if step == "receipt" {
				host.Shows(t, warning)
			} else {
				waitForSteerHistory(t, ctx, store(), instruction)
			}
			stopSteeredRun(t, ctx, conn, source.ID)
			host.Shows(t, "Canceled")
			host.Shows(t, warning)
			want := instruction
			if step == "return" {
				want = "keep this newer draft"
				if !host.Type(want) {
					t.Fatal("terminal refused the following draft")
				}
				host.Shows(t, "❯ "+want)
			}
			if _, err := database.ExecContext(ctx, "DROP TRIGGER refuse_steer"); err != nil {
				t.Fatal(err)
			}
			host.Hides(t, warning)
			host.Hides(t, "steering  "+instruction)
			host.Shows(t, "❯ "+want)
			stop()
			reopened, err := openTestWorkbench(t, directory)
			if err != nil {
				t.Fatal(err)
			}
			if draft, _ := reopened.Draft(source.ID); draft.Text != want || len(reopened.Steers(source.ID)) != 0 {
				t.Fatalf("reopened with draft %q and steers %+v", draft.Text, reopened.Steers(source.ID))
			}
			if last, ok := reopened.LastPrompt(); !ok || last.Text != instruction {
				t.Fatalf("last prompt after recovery = %q", last.Text)
			}
			view, err := conn.GetSession(ctx, source.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(view.Items.Inputs) != 1 || view.Items.Inputs[0].Delivery.UserItemID != receipt.UserItemID || len(view.Items.Runs) != 1 {
				t.Fatalf("unexpected inputs after storage recovery: %+v", view.Items.Inputs)
			}
		})
	}
}

func TestStoppedSteersThatCannotShareADraftStayInHistory(t *testing.T) {
	provider, _, finish := openSteeringModel(t)
	conn, source := openTerminalIntegrationRuntime(t, provider)
	directory := t.TempDir()
	config := sessionNavigationConfig(conn, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, stop, store := openSteeringTurn(t, config)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	files := t.TempDir()
	var sent []authoring.Message
	for i, count := range []int{authoring.MaxMessageAttachments, 1} {
		for j := range count {
			name := fmt.Sprintf("notes-%d-%d.txt", i, j)
			path := filepath.Join(files, name)
			if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
				t.Fatal(err)
			}
			invokeTerminalAction(t, host, "/attach "+path)
			host.Shows(t, "attached "+name)
		}
		instruction := fmt.Sprintf("read set %d", i+1)
		invokeTerminalAction(t, host, "/steer "+instruction)
		waitForSteerHistory(t, ctx, store(), instruction)
		message, _ := store().LastPrompt()
		if len(message.Attachments) != count {
			t.Fatalf("instruction %d sent %d attachments, want %d", i, len(message.Attachments), count)
		}
		sent = append(sent, message)
	}
	stopSteeredRun(t, ctx, conn, source.ID)
	host.Shows(t, "unread instructions are in the input history")
	host.Hides(t, "steering  ")
	if _, saved := store().Draft(source.ID); saved || len(store().Steers(source.ID)) != 0 {
		t.Fatal("the canceled instructions still hold the editor or the next prompt")
	}
	finish()
	invokeTerminalAction(t, host, "start another turn")
	host.Shows(t, "completed")
	waitForSteeringOrder(t, ctx, conn, source.ID, []string{"review now", "start another turn"})
	stop()
	reopened, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range sent {
		if !slices.ContainsFunc(reopened.History(), message.Equal) {
			t.Fatalf("lost the original files of %q", message.Text)
		}
	}
}

func TestStoppedRunReturnsItsInstructionsTogetherAcrossALateReply(t *testing.T) {
	for _, order := range []string{"late acceptance", "late refusal", "late watch", "reopen before watch"} {
		t.Run(order, func(t *testing.T) {
			provider, _, _ := openSteeringModel(t)
			conn, source := openTerminalIntegrationRuntime(t, provider)
			notifications := make(chan struct{})
			close(notifications)
			watch := &delayedSessionUpdates{delayedSessionNotifications: delayedSessionNotifications{conn, notifications}}
			requests := make(chan authoring.SteerRun, 1)
			replies := make(chan runworkflow.Admission, 1)
			release := make(chan struct{}, 1)
			release <- struct{}{} // Let the first command through.
			var backend Runtime = &heldTerminalSteerDispatch{Runtime: watch, arrived: requests, refused: make(chan error, 2), release: release}
			if order == "late acceptance" {
				backend = &heldTerminalSteerReceipt{Connection: conn, accepted: replies, release: release}
			}
			config := sessionNavigationConfig(backend, source)
			config.OpenWorkbench = persistentTestWorkbench(t.TempDir())
			host, stop, store := openSteeringTurn(t, config)
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			instructions := []string{"first check the tests", "then read the notes"}
			for i, instruction := range instructions {
				invokeTerminalAction(t, host, "/steer "+instruction)
				select {
				case <-replies:
				case <-requests:
				case <-ctx.Done():
					t.Fatal("steer did not reach the expected side of the command")
				}
				if i == 0 {
					waitForSteerHistory(t, ctx, store(), instruction)
				}
			}
			var resume func()
			if order == "late watch" || order == "reopen before watch" {
				resume = watch.hold()
			}
			stopSteeredRun(t, ctx, conn, source.ID)
			if resume == nil {
				host.Shows(t, "Canceled")
			}
			close(release)
			if resume != nil {
				waitForTerminalState(t, ctx, "the second command to settle", func() (bool, error) {
					_, pending := store().PendingSteer(source.ID)
					return !pending, nil
				})
				if order == "reopen before watch" {
					stop()
					resume()
					host, _, store = runUIFromConfig(t, config)
				} else {
					resume()
				}
				host.Shows(t, "Canceled")
			}
			host.Hides(t, "steering  ")
			if draft, _ := store().Draft(source.ID); draft.Text != strings.Join(instructions, "\n\n") || store().Queue().WaitingCount(source.ID) != 0 {
				t.Fatalf("returned draft = %q, still queued = %d", draft.Text, store().Queue().WaitingCount(source.ID))
			}
			view, err := conn.GetSession(ctx, source.ID)
			if err != nil {
				t.Fatal(err)
			}
			accepted := 1
			if order == "late acceptance" {
				accepted = 2
			}
			if len(view.Items.Inputs) != accepted {
				t.Fatalf("accepted %d instructions, want %d", len(view.Items.Inputs), accepted)
			}
		})
	}
}

func TestSteeringAnotherRunDoesNotClaimAnEarlierInstruction(t *testing.T) {
	provider, _, _ := openSteeringModel(t)
	conn, source := openTerminalIntegrationRuntime(t, provider)
	root := t.TempDir()
	config := sessionNavigationConfig(conn, source)
	config.OpenWorkbench = persistentTestWorkbench(root)
	host, _, store := openSteeringTurn(t, config)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	const first = "only the earlier instruction"
	invokeTerminalAction(t, host, "/steer "+first)
	waitForSteerHistory(t, ctx, store(), first)
	db := inspectSessionWorkbench(t, root)
	run := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	run("CREATE TRIGGER hold_old BEFORE DELETE ON steers BEGIN SELECT RAISE(ABORT, 'hold old'); END")
	run("CREATE TRIGGER keep_old BEFORE UPDATE ON steers WHEN instr(new.document,'only the earlier instruction')=0 BEGIN SELECT RAISE(ABORT, 'keep old'); END")
	stopSteeredRun(t, ctx, conn, source.ID)
	host.Shows(t, "could not record your message")
	watch, err := conn.ObserveSession(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	target, err := watch.Snapshot.Session().StartTarget()
	if err != nil {
		t.Fatal(err)
	}
	opened, err := conn.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "open second"}},
	}).Begin(ctx, conn.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	// An instruction sent before the first model call can be read immediately.
	streaming := false
	for event, err := range watch.Updates {
		if err != nil {
			t.Fatal(err)
		}
		if preview := event.Preview; preview != nil && preview.RunID == opened.RootRunID && preview.Channel == protocol.PreviewText {
			streaming = true
			break
		}
	}
	if !streaming {
		t.Fatal("the second Run never reached the model")
	}
	host.Shows(t, "❯ open second")
	const second = "belongs to the new run"
	invokeTerminalAction(t, host, "/steer "+second)
	waitForSteerHistory(t, ctx, store(), second)
	host.Shows(t, "2 steering  "+second)
	run("DROP TRIGGER keep_old")
	run("DROP TRIGGER hold_old")
	host.Shows(t, "❯ "+first)
	if draft, _ := store().Draft(source.ID); draft.Text != first {
		t.Fatalf("first draft = %q", draft.Text)
	}
	if pending := store().Steers(source.ID); len(pending) != 1 || pending[0].Target.RunID != opened.RootRunID || pending[0].Message.Text != second {
		t.Fatalf("other instructions = %+v", pending)
	}
}

func TestReopenedTerminalReturnsUnreadSteersWhenTheRunStops(t *testing.T) {
	for _, where := range []string{"empty composer", "following draft"} {
		t.Run(where, func(t *testing.T) {
			provider, _, _ := openSteeringModel(t)
			connection, source := openTerminalIntegrationRuntime(t, provider)
			config := sessionNavigationConfig(connection, source)
			config.OpenWorkbench = persistentTestWorkbench(t.TempDir())
			host, stop, store := openSteeringTurn(t, config)
			instructions := []string{"also check tests", "review the release notes"}
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			for _, instruction := range instructions {
				if !host.Type("/steer "+instruction) || !host.Press(input.Enter) {
					t.Fatal("terminal refused the steering command")
				}
				waitForSteerHistory(t, ctx, store(), instruction)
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
				stopSteeredRun(t, ctx, connection, source.ID)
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
	host, _, store := openSteeringTurn(t, sessionNavigationConfig(backend, source))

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
