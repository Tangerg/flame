package runtimebinding

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestRunningTreeRecoveryUsesTheRuntimeSnapshotAndSuccessorTail(t *testing.T) {
	configureIntegrationRuntime(t)
	childEntered := make(chan struct{})
	releaseChild := make(chan struct{})
	var entered, release sync.Once
	defer release.Do(func() { close(releaseChild) })
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		if bytes.Contains(body, []byte(runtimefixture.ChildApprovalProbe)) {
			entered.Do(func() { close(childEntered) })
			select {
			case <-releaseChild:
			case <-request.Context().Done():
				return
			}
		}
		runtimefixture.ServeDelegatedApproval(w, request)
	}))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_BASEURL", provider.URL)
	workspace := disttest.TempDirectory(t)
	connection := openIntegrationRuntime(t, workspace)
	reviewedPolicy, policyErr := connection.GetApprovalMode(t.Context())
	if policyErr != nil {
		t.Fatal(policyErr)
	}
	if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeYolo, Version: reviewedPolicy.Version}); err != nil {
		t.Fatal(err)
	}
	session, err := connection.CreateSession(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	command := testStartRequest(t, connection, session.ID, runtimefixture.DelegateApprovalProbe)
	command.Options = authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"}
	rootRunID := startTestRun(t, ctx, connection, command).RunID
	select {
	case <-childEntered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	observer, stopObserving := context.WithCancel(ctx)
	defer stopObserving()
	interrupted, err := connection.ObserveSession(observer, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	stopObserving()
	var observationErr error
	for _, err := range interrupted.Updates {
		if err != nil {
			observationErr = err
			break
		}
	}
	if !errors.Is(observationErr, context.Canceled) {
		t.Fatalf("canceling the observation returned %v", observationErr)
	}

	recovered, err := connection.ObserveSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recovered.Snapshot.Items.Runs) != 2 || recovered.Updates == nil {
		t.Fatalf("coherent running tree = %+v, stream=%+v", recovered.Snapshot.Items.Runs, recovered.Snapshot.Session())
	}
	root, _ := recovered.Snapshot.ActiveRun()
	release.Do(func() { close(releaseChild) })
	childFinished := false
	view := recovered.Snapshot
	for event, err := range recovered.Updates {
		if err != nil {
			t.Fatal(err)
		}
		if event.Change == nil {
			continue
		}
		view, err = event.Change(view)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range view.Items.Runs {
			if run.Status == protocol.RunStatusFinished && run.ID != rootRunID {
				childFinished = true
			}
		}
		root, _ = view.RunByID(rootRunID)
		if root.Status == protocol.RunStatusFinished {
			break
		}

	}
	if !childFinished || root.Status != protocol.RunStatusFinished || conversation.OutcomeOf(root).Kind != runoutcome.Completed {
		t.Fatalf("recovered tree: childFinished=%t status=%s outcome=%+v", childFinished, root.Status, conversation.OutcomeOf(root))
	}
}

func TestOneShotRecoversADelegatedApprovalBeforeResumingTheRoot(t *testing.T) {
	configureIntegrationRuntime(t)
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeDelegatedApproval))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_BASEURL", provider.URL)

	connection := openIntegrationRuntime(t, disttest.TempDirectory(t))
	reviewedPolicy, policyErr := connection.GetApprovalMode(t.Context())
	if policyErr != nil {
		t.Fatal(policyErr)
	}
	if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: reviewedPolicy.Version}); err != nil {
		t.Fatal(err)
	}
	session, err := connection.CreateSession(t.Context(), disttest.TempDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	runtime := &interruptedRootStream{Connection: connection}
	renderer := new(recoveryRenderer)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := runworkflow.Execute(ctx, runworkflow.Invocation{
		Runtime: runtime, Renderer: renderer,
		AnswerInterrupts: runworkflow.UnattendedAnswers(true),
		Destination:      authoring.Destination{SessionID: session.ID},
		Options:          authoring.RunOptions{Provider: "deepseek", Model: "deepseek-chat"},
		Input:            []protocol.InputBlock{{Kind: protocol.InputText, Text: runtimefixture.DelegateApprovalProbe}},
	}); err != nil {
		t.Fatal(err)
	}
	if !runtime.disconnected || runtime.subscriptions == 0 || runtime.resumptions != 1 {
		t.Fatalf("recovery: disconnected=%t subscriptions=%d resumptions=%d", runtime.disconnected, runtime.subscriptions, runtime.resumptions)
	}
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil {
		t.Fatal(err)
	}
	root, ok := snapshot.LatestRun()
	if !ok || root.Status != protocol.RunStatusFinished || root.Outcome.Kind != runoutcome.Completed || len(snapshot.Interrupts) != 0 {
		t.Fatalf("root after recovery = %+v, interrupts = %+v", root, snapshot.Interrupts)
	}
	if len(snapshot.Items.Runs) != 2 {
		t.Fatalf("continuation changed the admitted root and child: %+v", snapshot.Items.Runs)
	}
	if !slices.ContainsFunc(snapshot.Transcript(), func(block conversation.Block) bool {
		return block.RunID != root.ID && block.Tool != nil && block.Tool.Name == "shell" &&
			block.Tool.Status == conversation.ToolOK && strings.Contains(block.Tool.Output, "approved") &&
			block.Tool.ExitCode != nil && *block.Tool.ExitCode == 0
	}) {
		t.Fatalf("approved child tool did not complete: %+v", snapshot.Transcript())
	}
	if !slices.ContainsFunc(renderer.snapshots, func(snapshot conversation.View) bool {
		current, ok := snapshot.RunByID(root.ID)
		return ok && current.Status == protocol.RunStatusFinished
	}) {
		t.Fatal("the recovered root completion was not rendered")
	}
}

type interruptedRootStream struct {
	*Connection
	disconnected  bool
	subscriptions int
	resumptions   int
}

func (r *interruptedRootStream) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	r.subscriptions++
	if r.disconnected {
		return r.Connection.ObserveSession(ctx, id)
	}
	// Lose the first observation at the real delegated approval boundary.
	initial, err := r.Connection.GetSession(ctx, id)
	if err != nil {
		return conversation.Observation{}, err
	}
	root, ok := initial.LatestRun()
	if !ok {
		return conversation.Observation{}, conversation.ErrNotFound
	}
	watch := runworkflow.Follow{Source: r.Connection, Admission: protocol.RunAdmission{SessionKey: root.Key(), RunID: root.ID}, Update: func(conversation.SessionUpdate) error { return nil }}
	waiting, err := watch.UntilBoundary(ctx)
	if err != nil {
		return conversation.Observation{}, err
	}
	if len(waiting.Interrupts) != 1 {
		return conversation.Observation{}, fmt.Errorf("interrupts before the disconnect = %d, want one delegated approval: runs = %+v, cause = %v", len(waiting.Interrupts), waiting.Items.Runs, context.Cause(ctx))
	}
	r.disconnected = true
	return conversation.Observation{}, conversation.ErrDisconnected
}

func (r *interruptedRootStream) RespondRun(decisions conversation.InterruptDecisions) mutation.Delivery[protocol.RunAdmission] {
	r.resumptions++
	return r.Connection.RespondRun(decisions)
}

type recoveryRenderer struct {
	snapshots []conversation.View
}

func (*recoveryRenderer) Begin(protocol.RunAdmission, authoring.RunOptions) error { return nil }
func (*recoveryRenderer) Close() error                                            { return nil }
func (r *recoveryRenderer) Update(update conversation.SessionUpdate) error {
	if update.Snapshot != nil {
		r.snapshots = append(r.snapshots, *update.Snapshot)
	}
	return nil
}
