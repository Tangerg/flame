package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
)

func queueBehindApproval(t *testing.T, host *uitest.Host, respond func()) []string {
	t.Helper()
	prompts := []string{"exercise the shell branch", "show the release checklist"}
	invokeTerminalAction(t, host, prompts[0])
	host.Shows(t, "working")
	invokeTerminalAction(t, host, prompts[1])
	host.Shows(t, "1 queued")
	respond()
	host.Shows(t, "1. Allow once")
	return prompts
}

func TestTerminalResumesTheQueueWhenAnswerRetirementRecovers(t *testing.T) {
	provider, respond := runtimefixture.PausedInteractiveModel(t)
	var replies atomic.Int32
	conn, source := terminalProxy(t, provider, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "runs.respond" {
			replies.Add(1)
		}
		next.ServeHTTP(w, req)
	})
	directory := t.TempDir()
	config := sessionNavigationConfig(conn, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, _, store := runUIFromConfig(t, config)
	host.Shows(t, "Ask flame")
	invokeTerminalAction(t, host, "/rename Queue recovery")
	host.Shows(t, "Flame  Queue recovery")
	prompts := queueBehindApproval(t, host, respond)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	db := inspectSessionWorkbench(t, directory)
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER keep_answers
		BEFORE DELETE ON answers
		BEGIN SELECT RAISE(ABORT, 'answer retirement refused'); END`); err != nil {
		t.Fatal(err)
	}
	host.Press(input.Enter)
	host.Shows(t, "could not record your answers")
	view := waitForPromptOrder(t, ctx, conn, source.ID, prompts[:1])

	// The terminal must see the final update before the store recovers.
	// A later notification could wake the queue on its own.
	if _, err := conn.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: source.ID, Title: new("Approval completed"), Version: view.Info.Version,
	}); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, "Approval completed")
	host.Shows(t, "1 queued")
	if _, pending := store().PendingAnswers(source.ID); !pending {
		t.Fatal("the failed retirement lost the answer")
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER keep_answers"); err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "could not record your answers")
	host.Shows(t, "Check the release notes.")
	waitForPromptOrder(t, ctx, conn, source.ID, prompts)
	if _, pending := store().PendingAnswers(source.ID); pending || replies.Load() != 1 {
		t.Fatalf("answer pending = %v, submissions = %d", pending, replies.Load())
	}
}

func TestApprovalPreviewBelongsToItsForm(t *testing.T) {
	for _, form := range []string{"current session", "dashboard"} {
		t.Run(form, func(t *testing.T) {
			provider, respond := runtimefixture.PausedInteractiveModel(t)
			previews := make(chan context.Context, 1)
			var holdSnapshot atomic.Bool
			held, release := context.WithCancel(t.Context())
			defer release()
			conn, source := terminalProxy(t, provider, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
				if holdSnapshot.Load() && req.Header.Get("X-Method") == "sessions.snapshot" {
					select {
					case <-held.Done():
					case <-req.Context().Done():
						return
					}
				}
				if req.Header.Get("X-Method") != "requests.preview" {
					next.ServeHTTP(w, req)
					return
				}
				next.ServeHTTP(httptest.NewRecorder(), req)
				select {
				case previews <- req.Context():
					<-req.Context().Done()
				case <-req.Context().Done():
				}
			})
			host := openSessionNavigationTerminal(t, conn, source)
			prompts := queueBehindApproval(t, host, respond)
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			if form == "dashboard" {
				host.Press(input.Esc)
				host.Shows(t, "tab approval")
				const title = "Other approval"
				startAnotherApproval(t, ctx, conn, source, title)
				// The list offers review before the selected Session's snapshot arrives.
				holdSnapshot.Store(true)
				invokeTerminalAction(t, host, "/dashboard")
				host.Shows(t, "Agent Dashboard")
				host.Type("Other")
				host.Shows(t, "❯ Other")
				host.Shows(t, "Waiting for you  "+title)
				host.Shows(t, "tab review")
				host.Press(input.Tab)
				host.Shows(t, "opening review")
				host.Type(" approval")
				host.Shows(t, "❯ "+title)
				host.Shows(t, "tab review")
				host.Press(input.Tab)
				host.Shows(t, "opening review")
				host.Press(input.Esc)
				host.Shows(t, "tab review")
				host.Shows(t, "esc clear")
				host.Press(input.Tab)
				host.Shows(t, "opening review")
				release()
				host.Shows(t, "esc dashboard")
			}
			host.Type("2")
			host.Press(input.Enter)
			preview := awaitSessionRead(t, ctx, previews, "the decision preview")

			// A different client answers the open Session while the preview is in flight.
			view, err := conn.GetSession(ctx, source.ID)
			if err != nil || len(view.Interrupts) != 1 {
				t.Fatalf("pending requests = %v, %v", view.Interrupts, err)
			}
			decisions := conversation.InterruptDecisions{{
				Interrupt: view.Interrupts[0], Answer: conversation.ApprovalAnswer{Decision: protocol.DecisionAllow},
			}}
			if _, err := runworkflow.Answer(ctx, conn, conn.NewCommand(), decisions); err != nil {
				t.Fatal(err)
			}
			waitForPromptOrder(t, ctx, conn, source.ID, prompts)
			if form == "dashboard" {
				host.Shows(t, "esc dashboard")
				if preview.Err() != nil {
					t.Fatal("the dashboard lost its own approval preview")
				}
				return
			}
			host.Shows(t, "Check the release notes.")
			select {
			case <-preview.Done():
			case <-ctx.Done():
				t.Fatal("the preview outlived its request")
			}
		})
	}
}

func startAnotherApproval(t *testing.T, ctx context.Context, conn Runtime, source conversation.Session, title string) {
	t.Helper()
	other, err := conn.CreateSession(ctx, source.Workspace.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: other.ID, Title: new(title), Version: other.Version,
	}); err != nil {
		t.Fatal(err)
	}
	target, err := conn.PrepareStart(ctx, authoring.Destination{SessionID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := conn.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "exercise the shell branch"}},
	}).Begin(ctx, conn.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	follow := runworkflow.Follow{Source: conn, SessionID: other.ID, RootRunID: admitted.RootRunID, Update: func(conversation.SessionUpdate) error { return nil }}
	if _, err := follow.UntilBoundary(ctx); err != nil {
		t.Fatal(err)
	}
}
