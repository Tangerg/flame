package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalResumesAColdDelegatedApprovalThroughTheWorkbench(t *testing.T) {
	for _, pendingAtStartup := range []bool{false, true} {
		name := "review child approval"
		if pendingAtStartup {
			name = "recover persisted child decision"
		}
		t.Run(name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeDelegatedApproval))
			t.Cleanup(provider.Close)
			t.Setenv("FLAME_PROVIDER", "deepseek")
			t.Setenv("FLAME_MODEL", "deepseek-chat")
			t.Setenv("FLAME_APIKEY", "integration-key")
			t.Setenv("FLAME_BASEURL", provider.URL)

			workspace := t.TempDir()
			remote := runtimefixture.StartService(t, workspace, os.Environ())
			owner := runtimebinding.NewOwner(runtimebinding.Config{RemoteToken: remote.Token, OpenJournal: localstate.Root(t.TempDir()).OpenJournal})
			connection, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: remote.Endpoint})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := owner.Close(); err != nil {
					t.Error(err)
				}
			})
			reviewedPolicy, policyErr := connection.GetApprovalMode(t.Context())
			if policyErr != nil {
				t.Fatal(policyErr)
			}
			if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: reviewedPolicy.Version}); err != nil {
				t.Fatal(err)
			}
			session, err := connection.CreateSession(t.Context(), workspace)
			if err != nil {
				t.Fatal(err)
			}
			target, err := connection.PrepareStart(t.Context(), authoring.Destination{SessionID: session.ID})
			if err != nil {
				t.Fatal(err)
			}
			opened, err := connection.StartRun(authoring.StartRun{
				Target: target, Options: authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"},
				Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: runtimefixture.DelegateApprovalProbe}},
			}).Begin(t.Context(), connection.NewCommand())
			if err != nil {
				t.Fatal(err)
			}
			follow := runworkflow.Follow{Source: connection, SessionID: session.ID, RootRunID: opened.RootRunID, Update: func(conversation.SessionUpdate) error { return nil }}
			snapshot, err := follow.UntilBoundary(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			root, ok := snapshot.ActiveRun()
			if !ok || root.Status != protocol.RunStatusWaiting || len(snapshot.Interrupts) != 1 {
				t.Fatalf("waiting tree = %+v", snapshot)
			}
			childID := snapshot.Interrupts[0].Target().RunID
			if childID == root.ID {
				t.Fatal("fixture did not delegate the approval")
			}
			stateDirectory := t.TempDir()
			saved := connection.NewCommand()
			if pendingAtStartup {
				store, err := openTestWorkbench(t, stateDirectory)
				if err != nil {
					t.Fatal(err)
				}
				if err := store.StageAnswers(session.ID, saved, conversation.InterruptDecisions{{
					Interrupt: snapshot.Interrupts[0], Answer: conversation.ApprovalAnswer{Decision: protocol.DecisionAllow},
				}}); err != nil {
					t.Fatal(err)
				}
				if err := store.Close(); err != nil {
					t.Fatal(err)
				}
			}
			openWorkbench, currentWorkbench := observeTestWorkbench(persistentTestWorkbench(stateDirectory))
			backend := &observedAnswers{
				Connection: connection, workbench: currentWorkbench, sessionID: session.ID,
				observed: make(chan workbench.PendingAnswers, 1),
			}
			host, stop, _ := runUIFromConfig(t, Config{
				Runtime: backend, Workspace: workspace,
				SessionID: session.ID, OpenWorkbench: openWorkbench, Settings: settings.Default(),
			})
			if pendingAtStartup {
				host.Shows(t, "Not sent yet")
				host.Shows(t, "● 1. Allow once")
				if len(backend.observed) != 0 {
					t.Fatal("opening the workbench resubmitted the saved decision")
				}
			} else {
				host.Shows(t, "╭─ Approve ")
			}
			host.Press(input.Enter)
			host.Shows(t, "root complete")
			// The visible text can still be a preview. Wait for the root decision.
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			finished, err := follow.UntilBoundary(ctx)
			if err != nil {
				t.Fatal(err)
			}
			stop()
			var pending workbench.PendingAnswers
			select {
			case pending = <-backend.observed:
			default:
				t.Fatal("the answers reached Runtime without having been saved")
			}
			if _, given := pending.Decisions(snapshot.Interrupts); !given || pending.RunID != root.ID || pending.ID == saved.ID {
				t.Fatalf("answers on their way = %+v", pending)
			}
			if len(finished.Items.Runs) != 2 || !slices.ContainsFunc(finished.Items.Runs, func(run protocol.Run) bool {
				return run.ID == root.ID && run.Status == protocol.RunStatusFinished && run.Outcome.Kind == runoutcome.Completed
			}) {
				t.Fatalf("resumed tree = %+v", finished.Items.Runs)
			}
			store, err := openTestWorkbench(t, stateDirectory)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if _, found := store.PendingAnswers(session.ID); found {
				t.Fatal("acknowledged answers remain pending")
			}
		})
	}
}

type observedAnswers struct {
	*runtimebinding.Connection
	workbench func() *workbench.Store
	sessionID string
	observed  chan workbench.PendingAnswers
}

func (r *observedAnswers) RespondRun(decisions conversation.InterruptDecisions) mutation.Delivery[runworkflow.Admission] {
	delivery := r.Connection.RespondRun(decisions)
	send := delivery.Send
	delivery.Send = func(ctx context.Context, id mutation.CommandID) (runworkflow.Admission, error) {
		if pending, found := r.workbench().PendingAnswers(r.sessionID); found && pending.ID == id {
			r.observed <- pending
		}
		return send(ctx, id)
	}
	return delivery
}
