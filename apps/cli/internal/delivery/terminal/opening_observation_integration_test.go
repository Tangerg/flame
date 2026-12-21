package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalRecoversAnAcceptedRunAfterInvalidOpeningObservation(t *testing.T) {
	allowProvider := make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		select {
		case <-request.Context().Done():
		case <-allowProvider:
			runtimefixture.ServeDelegatedApproval(w, request)
		}
	}))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_APIKEY", "integration-key")
	t.Setenv("FLAME_BASEURL", provider.URL)
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, os.Environ())
	owner := runtimebinding.NewOwner(runtimebinding.Config{RemoteToken: remote.Token, OpenWorkbench: workbenchdb.ForTargets(t.TempDir())})
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	connection, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: remote.Endpoint})
	if err != nil {
		t.Fatal(err)
	}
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
	releaseProvider := sync.OnceFunc(func() { close(allowProvider) })
	defer releaseProvider()
	waitingReads := make(chan context.Context, 1)
	releaseRead := make(chan struct{})
	releaseWaiting := sync.OnceFunc(func() { close(releaseRead) })
	defer releaseWaiting()
	var waitingRefresh context.Context
	backend := &openingObservationFault{
		Connection:      connection,
		starts:          make(chan authoring.CommandID, 8),
		cancellations:   make(chan string, 8),
		accepted:        make(chan string, 8),
		releaseProvider: releaseProvider,
		waitingRead:     heldSessionRead{captured: waitingReads, release: releaseRead},
		beforeResume: func() {
			if waitingRefresh == nil || waitingRefresh.Err() == nil {
				t.Error("the previous Session read was still active when the approval reached Runtime")
			}
			releaseWaiting()
		},
	}
	host, stop, store := runUIFromConfig(t, Config{
		Runtime: backend, Workspace: workspace,
		SessionID: session.ID,
		Settings:  settings.Default(),
	})
	if _, err := host.Repaint(t.Context()); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, "Ask flame")
	if !host.Type(runtimefixture.DelegateApprovalProbe) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the prompt")
	}
	acceptance, cancelAcceptance := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelAcceptance()
	var accepted string
	select {
	case accepted = <-backend.accepted:
	case id := <-backend.cancellations:
		t.Fatalf("opening observation canceled the accepted Run %s", id)
	case <-acceptance.Done():
		t.Fatal("terminal did not reconcile the original Run: ", context.Cause(acceptance))
	}
	cancelAcceptance()
	host.Shows(t, "Tool approval")
	waiting, cancelWaiting := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelWaiting()
	waitingRefresh = awaitSessionRead(t, waiting, waitingReads, "waiting Run snapshot")
	waitForApprovedOpeningRun(t, connection, session.Key(), accepted, func() {
		if !host.Press(input.Enter) {
			t.Fatal("terminal refused the approval")
		}
	})
	host.Shows(t, "root complete")
	select {
	case id := <-backend.cancellations:
		t.Fatalf("the terminal canceled Run %s without an explicit request", id)
	default:
	}
	if starts := len(backend.starts); starts != 1 {
		t.Fatalf("Runtime received %d start deliveries", starts)
	}
	if _, pending := store().Queue().Head(session.ID); pending {
		t.Fatal("confirmed prompt is still pending in the Workbench")
	}
	stop()
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil {
		t.Fatal(err)
	}
	root, found := snapshot.LatestRun()
	if !found || root.ID != accepted || root.Outcome.Status != runoutcome.Completed {
		t.Fatalf("accepted root Run = %+v, receipt = %+v", root, accepted)
	}
}

func waitForApprovedOpeningRun(t *testing.T, connection *runtimebinding.Connection, key protocol.SessionKey, runID string, approve func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicRuns}}})
	if err != nil {
		t.Fatal(err)
	}
	approve()
	for event, err := range changes {
		if err != nil {
			t.Fatalf("observing accepted Run %s: %v", runID, err)
		}
		if event.Resync == nil && (event.Invalidate == nil || event.Invalidate.Ref == nil || *event.Invalidate.Ref != (protocol.Ref{Type: "Run", ID: runID})) {
			continue
		}
		run, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: key, RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		if run.Run.Status == protocol.RunStatusFinished {
			if run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("accepted Run did not complete: %+v", run)
			}
			return
		}
	}
	t.Fatalf("did not observe completion of accepted Run %s: %v", runID, context.Cause(ctx))
}

type openingObservationFault struct {
	*runtimebinding.Connection
	starts          chan authoring.CommandID
	cancellations   chan string
	accepted        chan string
	releaseProvider func()
	waitingRead     heldSessionRead
	beforeResume    func()
}

func (o *openingObservationFault) ObserveSession(ctx context.Context, request string) (conversation.Observation, error) {
	stream, err := o.Connection.ObserveSession(ctx, request)
	if err == nil {
		o.releaseProvider()
	}
	return stream, err
}

func (o *openingObservationFault) GetSession(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	snapshot, err := o.Connection.GetSession(ctx, id)
	if err == nil && len(snapshot.Interrupts) != 0 {
		return o.waitingRead.wait(ctx, snapshot)
	}
	return snapshot, err
}

func (o *openingObservationFault) RespondRun(ctx context.Context, request conversation.RespondRun) (protocol.Responded, error) {
	o.beforeResume()
	return o.Connection.RespondRun(ctx, request)
}

func (o *openingObservationFault) StartRun(ctx context.Context, request authoring.StartRun) (protocol.Started, error) {
	o.starts <- request.CommandID
	opened, err := o.Connection.StartRun(ctx, request)
	if err == nil {
		return protocol.Started{}, protocol.ErrInvalidResponse
	}
	return opened, err
}

func (o *openingObservationFault) GetCommand(ctx context.Context, request protocol.GetCommandRequest) (protocol.CommandLookup, error) {
	receipt, err := o.Connection.GetCommand(ctx, request)
	if err == nil && receipt.State == "accepted" {
		_, id, _, err := receipt.RunReferences(o.Discovery().Scope, "runs.start", request.Key)
		if err != nil {
			return protocol.CommandLookup{}, err
		}
		o.accepted <- id
	}
	return receipt, err
}

func (o *openingObservationFault) CancelRun(ctx context.Context, request conversation.CancelRun) (protocol.Cancellation, error) {
	o.cancellations <- request.RunID
	return o.Connection.CancelRun(ctx, request)
}

func (o *openingObservationFault) CancelOpeningRun(ctx context.Context, request conversation.CancelRun, id authoring.CommandID, mode mutation.Delivery) (protocol.Cancellation, error) {
	o.cancellations <- request.RunID
	return o.Connection.CancelOpeningRun(ctx, request, id, mode)
}
