package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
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
			owner := runtimebinding.NewOwner(runtimebinding.Config{RemoteToken: remote.Token, OpenWorkbench: workbenchdb.ForTargets(t.TempDir())})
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
			target, err := connection.PrepareStart(t.Context(), authoring.RunStartParameters{SessionID: session.ID})
			if err != nil {
				t.Fatal(err)
			}
			opened, err := connection.StartRun(t.Context(), authoring.StartRun{CommandID: mutation.NewCommandID(), Target: target, Options: authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"},
				Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: runtimefixture.DelegateApprovalProbe}}})
			if err != nil {
				t.Fatal(err)
			}
			follow := runworkflow.Follow{Source: connection, SessionID: session.ID, RootRunID: opened.RunID, Update: func(conversation.SessionUpdate) error { return nil }}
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
			var stagedCommand authoring.CommandID
			if pendingAtStartup {
				store, err := openTestWorkbench(t, stateDirectory)
				if err != nil {
					t.Fatal(err)
				}
				stagedCommand = "cli_33333333333333333333333333333333"
				policy, policyErr := mutation.NewReplayPolicy(connection.Discovery().ServerCapabilities, time.Now)
				if policyErr != nil {
					t.Fatal(policyErr)
				}
				stagedReplay, guardErr := policy.NewGuard()
				if guardErr != nil {
					t.Fatal(guardErr)
				}
				pending := workbench.PendingResume{
					CommandID: stagedCommand, RunID: root.ID, Replay: stagedReplay,
					Decisions: conversation.InterruptDecisions{{
						Interrupt: snapshot.Interrupts[0], Answer: conversation.ApprovalAnswer{Decision: protocol.DecisionAllow},
					}},
				}
				if err := store.StagePendingResume(session.ID, pending); err != nil {
					t.Fatal(err)
				}
				if err := store.Close(); err != nil {
					t.Fatal(err)
				}
			}
			openWorkbench, currentWorkbench := observeTestWorkbench(persistentTestWorkbench(stateDirectory))
			backend := &persistedTreeResumeRuntime{
				Connection: connection, workbench: currentWorkbench, sessionID: session.ID,
				observed: make(chan workbench.PendingResume, 1),
			}
			host, stop, _ := runUIFromConfig(t, Config{
				Runtime: backend, Workspace: workspace,
				SessionID: session.ID, OpenWorkbench: openWorkbench, Settings: settings.Default(),
			})
			if pendingAtStartup {
				host.Shows(t, "/retry-input")
				if len(backend.observed) != 0 {
					t.Fatal("opening the workbench resubmitted the saved decision")
				}
				if !host.Type("/retry-input "+string(stagedCommand)) || !host.Press(input.Enter) {
					t.Fatal("terminal refused the original saved decision")
				}
			} else {
				host.Shows(t, "Tool approval")
				host.Press(input.Enter)
			}
			host.Shows(t, "root complete")
			// The visible text can still be a preview. Wait for the root decision.
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			finished, err := follow.UntilBoundary(ctx)
			if err != nil {
				t.Fatal(err)
			}
			stop()
			var pending workbench.PendingResume
			select {
			case pending = <-backend.observed:
			default:
				t.Fatal("resume reached Runtime without its durable decision")
			}
			if pending.RunID != root.ID || pending.Decisions[0].Interrupt.Target().RunID != childID ||
				(pendingAtStartup && pending.CommandID != stagedCommand) {
				t.Fatalf("dispatched root/member review = %+v", pending)
			}
			if len(finished.Runs) != 2 || !slices.ContainsFunc(finished.Runs, func(run conversation.Run) bool {
				return run.ID == root.ID && run.Status == protocol.RunStatusFinished && run.Outcome.Status == runoutcome.Completed
			}) {
				t.Fatalf("resumed tree = %+v", finished.Runs)
			}
			store, err := openTestWorkbench(t, stateDirectory)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if _, found := store.PendingResume(session.ID); found {
				t.Fatal("acknowledged root resume remains pending")
			}
		})
	}
}

type persistedTreeResumeRuntime struct {
	*runtimebinding.Connection
	workbench func() *workbench.Store
	sessionID string
	observed  chan workbench.PendingResume
}

func (r *persistedTreeResumeRuntime) RespondRun(ctx context.Context, command conversation.RespondRun) (protocol.Responded, error) {
	pending, found := r.workbench().PendingResume(r.sessionID)
	if found && pending.CommandID == command.CommandID && pending.Decisions.Equal(command.Decisions) {
		r.observed <- pending
	}
	return r.Connection.RespondRun(ctx, command)
}
