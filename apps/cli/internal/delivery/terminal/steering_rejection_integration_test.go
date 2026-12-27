package terminal

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestSteerThatMissesItsRunBecomesTheNextPrompt(t *testing.T) {
	provider, entered, finishModel := openSteeringModel(t)
	connection, source := openTerminalIntegrationRuntime(t, provider)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	arrived := make(chan authoring.SteerRun, 1)
	refused := make(chan error, 1)
	release := make(chan struct{})
	backend := &heldTerminalSteerDispatch{Runtime: connection, arrived: arrived, refused: refused, release: release}
	directory := t.TempDir()
	config := sessionNavigationConfig(backend, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, stop, currentStore := runUIFromConfig(t, config)
	defer stop()
	host.Shows(t, "Ask flame")
	submit := func(text string) {
		t.Helper()
		if !host.Type(text) || !host.Press(input.Enter) {
			t.Fatalf("terminal refused %q", text)
		}
	}
	submit("start the held model call")
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("Runtime did not enter the loopback provider", context.Cause(ctx))
	}
	host.Shows(t, "holding the first model call")
	const name = "retained-steer-input.txt"
	attachment := filepath.Join(t.TempDir(), name)
	const content = "retained input content"
	if err := os.WriteFile(attachment, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	submit("/attach " + attachment)
	host.Shows(t, "attached "+name)
	submit("/steer keep the rejected input")
	var original authoring.SteerRun
	select {
	case original = <-arrived:
	case <-ctx.Done():
		t.Fatal("the original steer was not ready for dispatch", context.Cause(ctx))
	}
	if len(original.Input) != 2 || original.Input[1].Kind != protocol.InputAttachment || original.Input[1].Ref == "" || original.Input[1].SHA256 != protocol.ContentDigest([]byte(content)) {
		t.Fatalf("original steer input = %+v", original.Input)
	}
	if err := os.WriteFile(attachment, []byte("a later file"), 0o600); err != nil {
		t.Fatal(err)
	}
	pending, found := currentStore().PendingSteer(source.ID)
	if !found {
		t.Fatal("held steer disappeared from the Workbench")
	}
	attachments := pending.Message.Attachments
	if len(attachments) != 1 || attachments[0].Name != name {
		t.Fatalf("pending steer attachments = %+v", attachments)
	}
	const draft = "draft written after the steer"
	if !host.Type(draft) {
		t.Fatal("terminal refused the following draft")
	}
	host.Shows(t, draft)
	host.Shows(t, "steering  keep the rejected input")
	if !host.Send(input.Key{Code: input.Up, Mods: input.Alt}) {
		t.Fatal("terminal refused history preview while steering")
	}
	host.Shows(t, "esc restore")
	finishModel()
	waitForTerminalState(t, ctx, "the original run to finish", func() (bool, error) {
		snapshot, err := connection.GetSession(ctx, source.ID)
		_, active := snapshot.ActiveRun()
		return !active, err
	})
	close(release)
	select {
	case err := <-refused:
		if err == nil {
			t.Fatal("Runtime accepted steering on a finished run")
		}
	case <-ctx.Done():
		t.Fatal("Runtime did not answer the original steering request", context.Cause(ctx))
	}
	waitForTerminalState(t, ctx, "the late instruction to become the next prompt", func() (bool, error) {
		snapshot, err := connection.GetSession(ctx, source.ID)
		_, active := snapshot.ActiveRun()
		return len(snapshot.Items.Runs) == 2 && !active, err
	})
	snapshot, err := connection.GetSession(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	transcript := snapshot.Transcript()
	at := slices.IndexFunc(transcript, func(block conversation.Block) bool {
		return block.Kind == conversation.BlockUser && block.RunID == snapshot.Items.Runs[1].ID
	})
	if at < 0 || transcript[at].UserPrompt != "keep the rejected input" || len(transcript[at].Attachments) != 1 {
		t.Fatalf("the next run did not start from the late instruction: %+v", transcript)
	}
	var digest string
	for _, item := range snapshot.Items.Data {
		if item.ID == transcript[at].ID {
			for _, part := range item.Body.Blocks {
				if part.Kind == protocol.BlockAttachment && part.Content != nil {
					digest = part.Content.SHA256
				}
			}
		}
	}
	if digest != original.Input[1].SHA256 {
		t.Fatalf("the next prompt used a different attachment: got %q, want %q", digest, original.Input[1].SHA256)
	}
	if !host.Press(input.Esc) {
		t.Fatal("terminal refused to exit history")
	}
	host.Shows(t, draft)
	host.Hides(t, "steering  keep")
	stop()
	reopened, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	if saved, _ := reopened.Draft(source.ID); !saved.Message.Equal(authoring.Message{Text: draft}) {
		t.Fatalf("the late instruction changed the draft to %+v", saved)
	}
	if _, pending := reopened.PendingSteer(source.ID); pending {
		t.Fatal("the late instruction is still on its way after it was sent as a prompt")
	}
	if view := reopened.Queue().View(source.ID); view.Sending != nil || len(view.Waiting) != 0 {
		t.Fatal("the late instruction would be sent twice")
	}
}

func TestMissedSteerKeepsItsPlaceUntilTheWorkbenchCanSaveIt(t *testing.T) {
	provider, _, finish := openSteeringModel(t)
	conn, source := openTerminalIntegrationRuntime(t, provider)
	arrived := make(chan authoring.SteerRun, 1)
	refused := make(chan error, 1)
	release := make(chan struct{})
	backend := &heldTerminalSteerDispatch{Runtime: conn, arrived: arrived, refused: refused, release: release}
	directory := t.TempDir()
	config := sessionNavigationConfig(backend, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, _, store := openSteeringTurn(t, config)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	invokeTerminalAction(t, host, "/steer check the tests")
	select {
	case <-arrived:
	case <-ctx.Done():
		t.Fatal("steering instruction never left the terminal")
	}
	invokeTerminalAction(t, host, "then review the comments")
	host.Shows(t, "1 queued")
	database := inspectSessionWorkbench(t, directory)
	if _, err := database.ExecContext(ctx, "CREATE TRIGGER refuse_steer BEFORE DELETE ON steers BEGIN SELECT RAISE(ABORT, 'steer write refused'); END"); err != nil {
		t.Fatal(err)
	}
	finish()
	host.Shows(t, "completed")
	close(release)
	select {
	case err := <-refused:
		if err == nil {
			t.Fatal("Runtime accepted the late instruction")
		}
	case <-ctx.Done():
		t.Fatal("Runtime never replied to the late instruction")
	}
	const warning = "could not record your message"
	host.Shows(t, warning)
	if _, err := database.ExecContext(ctx, "DROP TRIGGER refuse_steer"); err != nil {
		t.Fatal(err)
	}
	waitForSteeringOrder(t, ctx, conn, source.ID, []string{"review now", "check the tests", "then review the comments"})
	host.Hides(t, warning)
	if len(store().Steers(source.ID)) != 0 {
		t.Fatal("steering instruction remained pending")
	}
}

func waitForSteeringOrder(t *testing.T, ctx context.Context, conn Runtime, id string, want []string) {
	t.Helper()
	waitForTerminalState(t, ctx, "the prompts in their original order", func() (bool, error) {
		view, err := conn.GetSession(ctx, id)
		if err != nil {
			return false, err
		}
		var got []string
		for _, block := range view.Transcript() {
			if block.Kind == conversation.BlockUser {
				got = append(got, block.Text)
			}
		}
		if len(got) > len(want) || !slices.Equal(got, want[:len(got)]) {
			return false, fmt.Errorf("prompts out of order: got %q, want %q", got, want)
		}
		return len(got) == len(want) && view.Info.ActiveRootID == "", nil
	})
}

func TestStoppedRunKeepsALateSteerOutOfTheNextTurn(t *testing.T) {
	for _, history := range []string{"retained", "replaced"} {
		t.Run(history, func(t *testing.T) {
			provider, _, _ := openSteeringModel(t)
			connection, source := openTerminalIntegrationRuntime(t, provider)
			arrived := make(chan authoring.SteerRun, 1)
			refused := make(chan error, 1)
			release := make(chan struct{})
			backend := &heldTerminalSteerDispatch{Runtime: connection, arrived: arrived, refused: refused, release: release}
			host, _, store := openSteeringTurn(t, sessionNavigationConfig(backend, source))
			const late = "check the tests too"
			if !host.Type("/steer "+late) || !host.Press(input.Enter) {
				t.Fatal("terminal refused the steering instruction")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			var original authoring.SteerRun
			select {
			case original = <-arrived:
			case <-ctx.Done():
				t.Fatal("the instruction never left the terminal")
			}
			host.Shows(t, "steering  "+late)
			active, err := connection.GetSession(ctx, source.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := connection.CancelRun(ctx, active.CancelRequest(original.RunID, "stopped elsewhere")); err != nil {
				t.Fatal(err)
			}
			host.Shows(t, "Canceled")
			current, err := connection.GetSession(ctx, source.ID)
			if err != nil {
				t.Fatal(err)
			}
			if history == "replaced" {
				review, err := connection.ReviewRollback(ctx, current.Info.Key(), "", protocol.RollbackHistory)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := connection.RollbackSession(review).Begin(ctx, connection.NewCommand()); err != nil {
					t.Fatal(err)
				}
				replacement, err := connection.GetSession(ctx, source.ID)
				if err != nil || replacement.Info.Key() == current.Info.Key() {
					t.Fatalf("history after rollback = %+v, %v", replacement.Info.Key(), err)
				}
				current = replacement
			}
			target, err := current.Session().StartTarget()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := connection.StartRun(authoring.StartRun{
				Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "a different turn"}},
			}).Begin(ctx, connection.NewCommand()); err != nil {
				t.Fatal(err)
			}
			host.Shows(t, "❯ a different turn")
			close(release)
			select {
			case err := <-refused:
				if err == nil {
					t.Fatal("the stopped Run accepted the instruction")
				}
			case <-ctx.Done():
				t.Fatal("the original instruction did not settle")
			}
			waitForTerminalState(t, ctx, "the original instruction to return to its writer", func() (bool, error) {
				return len(store().Steers(source.ID)) == 0, nil
			})
			host.Hides(t, "steering  "+late)
			if draft, _ := store().Draft(source.ID); draft.Text != late || store().Queue().WaitingCount(source.ID) != 0 {
				t.Fatalf("the stopped Run left draft %q and queue %+v", draft.Text, store().Queue().View(source.ID))
			}
			host.Shows(t, "❯ "+late)
		})
	}
}

func openSteeringModel(t *testing.T) (string, <-chan struct{}, func()) {
	t.Helper()
	entered := make(chan struct{})
	finish, finishModel := context.WithCancel(t.Context())
	var first sync.Once
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		const opening = `{"id":"chatcmpl_steer_terminal","object":"chat.completion.chunk","created":1,"model":"deepseek-chat","choices":[{"index":0,"delta":{"role":"assistant","content":"holding the first model call"},"finish_reason":null}]}`
		if _, err := fmt.Fprintf(w, "data: %s\n\n", opening); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		first.Do(func() { close(entered) })
		select {
		case <-finish.Done():
			const closing = `{"id":"chatcmpl_steer_terminal","object":"chat.completion.chunk","created":1,"model":"deepseek-chat","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", closing)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(provider.Close)
	t.Cleanup(finishModel)
	return provider.URL, entered, finishModel
}

type heldTerminalSteerDispatch struct {
	Runtime
	arrived chan<- authoring.SteerRun
	refused chan<- error
	release <-chan struct{}
}

func (r *heldTerminalSteerDispatch) SteerRun(request authoring.SteerRun) mutation.Delivery[runworkflow.Admission] {
	delivery := r.Runtime.SteerRun(request)
	send := delivery.Send
	delivery.Send = func(ctx context.Context, id mutation.CommandID) (runworkflow.Admission, error) {
		r.arrived <- request
		select {
		case <-r.release:
		case <-ctx.Done():
			return runworkflow.Admission{}, context.Cause(ctx)
		}
		receipt, err := send(ctx, id)
		r.refused <- err
		return receipt, err
	}
	return delivery
}
