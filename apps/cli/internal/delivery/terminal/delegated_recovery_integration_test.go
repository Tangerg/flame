package terminal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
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
			endpoint := runtimefixture.StartService(t, workspace, os.Environ())
			owner := runtimebinding.NewOwner(runtimebinding.Config{ClientVersion: "test"})
			connection, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: endpoint})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := owner.Shutdown(context.WithoutCancel(t.Context())); err != nil {
					t.Error(err)
				}
			})
			if _, err := connection.SetApprovalMode(t.Context(), protocol.ApprovalModeSafe); err != nil {
				t.Fatal(err)
			}
			session, err := connection.CreateSession(t.Context(), workspace)
			if err != nil {
				t.Fatal(err)
			}
			stream, err := connection.StartRun(t.Context(), authoring.StartRun{
				RunStartParameters: authoring.RunStartParameters{SessionID: session.ID, Options: authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"}},
				Input:              []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: runtimefixture.DelegateApprovalProbe}},
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, err := range stream.Events {
				if err != nil {
					t.Fatal(err)
				}
			}
			snapshot, err := connection.GetSession(t.Context(), session.ID)
			if err != nil {
				t.Fatal(err)
			}
			root, ok := snapshot.ActiveRun()
			if !ok || root.Status != protocol.RunStatusWaiting || len(snapshot.Interrupts) != 1 {
				t.Fatalf("waiting tree = %+v", snapshot)
			}
			childID := conversation.InterruptRunID(snapshot.Interrupts[0])
			if childID == root.ID {
				t.Fatal("fixture did not delegate the approval")
			}
			profile := connection.Profile()
			stateDirectory := t.TempDir()
			var stagedCommand authoring.CommandID
			if pendingAtStartup {
				store, err := openTestWorkbench(t, stateDirectory)
				if err != nil {
					t.Fatal(err)
				}
				stagedCommand = "cli_33333333333333333333333333333333"
				policy, policyErr := mutation.NewReplayPolicy(profile.IdempotencyLimits(), time.Now)
				if policyErr != nil {
					t.Fatal(policyErr)
				}
				stagedReplay, guardErr := policy.NewGuard()
				if guardErr != nil {
					t.Fatal(guardErr)
				}
				pending := workbench.PendingResume{
					Command: conversation.ResumeRun{CommandID: stagedCommand, RunID: root.ID, Answers: []conversation.InterruptAnswer{{
						ItemID: conversation.InterruptItemID(snapshot.Interrupts[0]), Answer: conversation.ApprovalAnswer{Decision: protocol.ApprovalApprove},
					}}},
					Interrupts: snapshot.Interrupts, Replay: stagedReplay,
				}
				if err := store.StagePendingResume(session.ID, pending, nil); err != nil {
					t.Fatal(err)
				}
				if err := store.Close(); err != nil {
					t.Fatal(err)
				}
			}
			openWorkbench, currentWorkbench := observeTestWorkbench(persistentTestWorkbench(stateDirectory))
			backend := &persistedTreeResumeRuntime{
				Connection: connection, workbench: currentWorkbench, sessionID: session.ID,
				observed: make(chan workbench.PendingResume, 1), rootFinished: make(chan error, 1),
			}
			host, stop, _ := runUIFromConfig(t, Config{
				Runtime: backend, RuntimeProfile: &profile, Workspace: workspace,
				Workspaces: connection, Changes: connection, Transfers: connection, Usage: connection, ModelConfig: connection,
				Goals: connection, Skills: connection, MCP: connection, Plugins: connection,
				DiagnosticTools: connection.DiagnosticTools(), AuthoringContext: connection.AuthoringContext(),
				Hooks: connection.Hooks(), Feedback: connection.Feedback(),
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
			select {
			case err := <-backend.rootFinished:
				if err != nil {
					t.Fatal(err)
				}
			case <-t.Context().Done():
				t.Fatal(context.Cause(t.Context()))
			}
			host.Shows(t, "root complete")
			stop()
			var pending workbench.PendingResume
			select {
			case pending = <-backend.observed:
			default:
				t.Fatal("resume reached Runtime without its durable decision")
			}
			if pending.Command.RunID != root.ID || conversation.InterruptRunID(pending.Interrupts[0]) != childID ||
				(pendingAtStartup && pending.Command.CommandID != stagedCommand) {
				t.Fatalf("dispatched root/member review = %+v", pending)
			}
			finished, err := connection.GetSession(t.Context(), session.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(finished.Runs) != 2 || !slices.ContainsFunc(finished.Runs, func(run conversation.Run) bool {
				return run.ID == root.ID && run.Status == protocol.RunStatusFinished && run.Outcome.Status == protocol.OutcomeCompleted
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
	workbench    func() *workbench.Store
	sessionID    string
	observed     chan workbench.PendingResume
	rootFinished chan error
	rootFinish   sync.Once
}

func (r *persistedTreeResumeRuntime) ResumeRun(ctx context.Context, command conversation.ResumeRun) (conversation.SegmentStream, error) {
	store := r.workbench()
	pending, found := store.PendingResume(r.sessionID)
	if found && pending.Command.Equal(command) {
		r.observed <- pending
	}
	stream, err := r.Connection.ResumeRun(ctx, command)
	if err != nil {
		r.finishRootObservation(err)
		return stream, err
	}
	events := stream.Events
	stream.Events = func(yield func(conversation.RunEvent, error) bool) {
		defer r.finishRootObservation(errors.New("resume stream ended before the root finished"))
		for event, err := range events {
			if err != nil {
				r.finishRootObservation(err)
			}
			if finished, ok := event.Event.(conversation.SegmentFinished); ok && event.RunID == command.RunID && finished.Run.Status == protocol.RunStatusFinished {
				r.finishRootObservation(nil)
			}
			if !yield(event, err) {
				return
			}
		}
	}
	return stream, nil
}

func (r *persistedTreeResumeRuntime) finishRootObservation(err error) {
	r.rootFinish.Do(func() { r.rootFinished <- err })
}
