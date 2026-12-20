package bootstrap

import (
	"bytes"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	modernsqlite "modernc.org/sqlite"
)

const (
	cancelTerminalWrite  = "terminal write"
	cancelTerminalCommit = "terminal commit"
	cancelReceiptWrite   = "receipt write"
	cancelReceiptCommit  = "receipt commit"
	cancelReceiptKey     = "parked-root-original-cancellation"
	cancelReceiptReason  = "Cancel the original parked Run"
	cancelCrashCutEnv    = "FLAME_TEST_CANCEL_ACK_CUT"
	cancelCrashMarkerEnv = "FLAME_TEST_CANCEL_ACK_MARKER"
)

func TestParkedCancellationAcknowledgementCrashHelper(t *testing.T) {
	cut := os.Getenv(cancelCrashCutEnv)
	if cut == "" {
		return
	}
	if cut == cancelTerminalWrite || cut == cancelReceiptWrite {
		if err := modernsqlite.RegisterScalarFunction("test_crash_cancel_ack", 0, func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	home := os.Getenv("FLAME_HOME")
	ctx := t.Context()
	model := newLifecycleModel()
	host, api, stores := openProtocolRuntime(t, model)
	fixture := &protocolLifecycleFixture{t: t, home: home, ctx: ctx, model: model, host: host, api: api, stores: stores}
	fixture.startAndPark(ctx)
	marker, err := json.Marshal(parkedProtocolMarker{SessionID: fixture.sessionID, Started: fixture.started})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv(cancelCrashMarkerEnv), marker, 0o600); err != nil {
		t.Fatal(err)
	}

	var crashStore operation.ReplayStore
	switch cut {
	case cancelTerminalWrite:
		questionCrashDatabase(t, home, `CREATE TRIGGER cancel_ack_crash BEFORE UPDATE OF payload ON idempotency_records
			WHEN NEW.kind = OLD.kind BEGIN SELECT test_crash_cancel_ack(); END`)
	case cancelTerminalCommit:
		crashStore = atomicReceiptCommitCrashStore{ReplayStore: stores.Idempotency}
	case cancelReceiptWrite:
		questionCrashDatabase(t, home, `CREATE TRIGGER cancel_ack_crash BEFORE UPDATE OF payload ON idempotency_records
			WHEN NEW.kind <> OLD.kind BEGIN SELECT test_crash_cancel_ack(); END`)
	case cancelReceiptCommit:
		crashStore = commandCrashStore{ReplayStore: stores.Idempotency, phase: crashAfterReceipt}
	default:
		t.Fatalf("unknown parked cancellation cut %q", cut)
	}
	endpoint := host.Endpoint()
	if crashStore != nil {
		endpoint, err = delivery.NewEndpoint(api.handler, delivery.EndpointConfig{
			Lifetime:         t.Context(),
			IdempotencyStore: crashStore, ValidateStorage: stores.ValidateDirectory,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	result := endpoint.Invoke(ctx, delivery.RunsCancel, saveCancelRequest(t, os.Getenv(cancelCrashMarkerEnv), cancelRequest(t, api, fixture.started.RunID, cancelReceiptReason)), protocol.CommandOptions{IdempotencyKey: cancelReceiptKey})
	t.Fatalf("cancellation did not reach the %s cut: %+v", cut, result.Failure)
}

func TestParkedCancellationAcknowledgementSurvivesProcessCrash(t *testing.T) {
	for _, cut := range []string{cancelTerminalWrite, cancelTerminalCommit, cancelReceiptWrite, cancelReceiptCommit} {
		t.Run(cut, func(t *testing.T) { testParkedCancellationAcknowledgementCrash(t, cut) })
	}
}

func testParkedCancellationAcknowledgementCrash(t *testing.T, cut string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	path := filepath.Join(t.TempDir(), "parked-cancellation.json")
	requireCrash(t, "TestParkedCancellationAcknowledgementCrashHelper", cancelCrashCutEnv+"="+cut, cancelCrashMarkerEnv+"="+path)
	if cut == cancelTerminalWrite || cut == cancelReceiptWrite {
		questionCrashDatabase(t, home, "DROP TRIGGER cancel_ack_crash")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parked parkedProtocolMarker
	if err := json.Unmarshal(data, &parked); err != nil {
		t.Fatal(err)
	}

	model := newLifecycleModel()
	model.calls.Store(1)
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	request := loadCancelRequest(t, path)
	meta := protocol.CommandOptions{IdempotencyKey: cancelReceiptKey}
	endpoint := host.Endpoint()
	current, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, request.RunID))
	if err != nil {
		t.Fatal(err)
	}
	if cut == cancelTerminalWrite {
		waiting, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: request.RunID})
		if err != nil || current.Run.Status != protocol.RunStatusWaiting || len(waiting.Data) != 1 {
			t.Fatalf("uncommitted cancellation changed the parked Run or open question: %+v, %+v, %v", current, waiting, err)
		}
		call := endpoint.Invoke(ctx, delivery.RunsCancel, request, meta)
		if call.Failure != nil {
			t.Fatalf("same key could not cancel after rollback: %+v", call.Failure)
		}
		current, err = api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, request.RunID))
		if err != nil {
			t.Fatal(err)
		}
	}
	if current.Run.Status != protocol.RunStatusFinished || current.Run.Outcome == nil ||
		current.Run.Outcome.Kind != runoutcome.Canceled || current.Run.Outcome.Detail != cancelReceiptReason {
		t.Fatalf("history did not contain the exact canceled Run: %+v", current)
	}
	waiting, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: request.RunID})
	if err != nil || len(waiting.Data) != 0 {
		t.Fatalf("terminal Run kept its open question: %+v, %v", waiting, err)
	}

	if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, parked.SessionID)); err != nil {
		t.Fatalf("retire the original Run before receipt recovery: %v", err)
	}
	want := cancellationResponseJSON(t, &protocol.Cancellation{RunID: current.Run.ID, State: protocol.CancellationAlreadyEnded, Outcome: current.Run.Outcome})
	for range 2 {
		reply, err := endpoint.Call[protocol.CancelRunRequest, *protocol.Cancellation](ctx, delivery.RunsCancel, request, meta)
		if err != nil {
			t.Fatalf("recover the original cancellation: %v", err)
		}
		if got := cancellationResponseJSON(t, reply); !bytes.Equal(got, want) {
			t.Fatalf("same key lost its original terminal result after retirement:\ngot  %s\nwant %s", got, want)
		}
	}
	request.Reason = "different cancellation"
	if changed := endpoint.Invoke(ctx, delivery.RunsCancel, request, meta); !errors.Is(changed.Failure, protocol.ErrKeyConflict) {
		t.Fatalf("changed cancellation reused the original key: %+v", changed)
	}
}

func cancellationResponseJSON(t *testing.T, reply *protocol.Cancellation) []byte {
	t.Helper()
	data, err := json.Marshal(reply, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParkedCancellationAcknowledgementSurvivesSQLiteRefusal(t *testing.T) {
	for _, cut := range []string{cancelTerminalWrite, cancelReceiptWrite} {
		t.Run(cut, func(t *testing.T) {
			fixture := newProtocolLifecycleFixture(t)
			fixture.startAndPark(fixture.ctx)
			if cut == cancelTerminalWrite {
				questionCrashDatabase(t, fixture.home, `CREATE TRIGGER cancel_ack_refusal BEFORE UPDATE OF payload ON idempotency_records
					WHEN NEW.kind = OLD.kind BEGIN SELECT RAISE(ABORT, 'terminal write refused'); END`)
			} else {
				questionCrashDatabase(t, fixture.home, `CREATE TRIGGER cancel_ack_refusal BEFORE UPDATE OF payload ON idempotency_records
					WHEN NEW.kind <> OLD.kind BEGIN SELECT RAISE(ABORT, 'receipt write refused'); END`)
			}
			request := cancelRequest(t, fixture.api, fixture.started.RunID, cancelReceiptReason)
			meta := protocol.CommandOptions{IdempotencyKey: cancelReceiptKey}
			endpoint := fixture.host.Endpoint()
			wantProblem, wantStatus := protocol.ErrInternal, protocol.RunStatusWaiting
			if cut == cancelReceiptWrite {
				wantProblem, wantStatus = protocol.ErrCommandProcessing, protocol.RunStatusFinished
			}
			if reply := endpoint.Invoke(fixture.ctx, delivery.RunsCancel, request, meta); !errors.Is(reply.Failure, wantProblem) {
				t.Fatalf("SQLite refusal returned the wrong outcome: %+v; want %v", reply, wantProblem)
			}
			current, err := fixture.api.query[*protocol.RunDetail](fixture.ctx, "runs.get", getRunRequest(t, fixture.api, request.RunID))
			if err != nil || current.Run.Status != wantStatus {
				t.Fatalf("SQLite refusal moved the wrong boundary: %+v, %v; want %s", current, err, wantStatus)
			}
			questionCrashDatabase(t, fixture.home, "DROP TRIGGER cancel_ack_refusal")
			reply, err := endpoint.Call[protocol.CancelRunRequest, *protocol.Cancellation](fixture.ctx, delivery.RunsCancel, request, meta)
			if err != nil || reply == nil || reply.Outcome == nil || reply.Outcome.Kind != runoutcome.Canceled ||
				reply.Outcome.Detail != cancelReceiptReason {
				t.Fatalf("same key lost the original cancellation after a SQLite refusal: %+v, %v", reply, err)
			}
			if cut == cancelReceiptWrite {
				got := cancellationResponseJSON(t, reply)
				want := cancellationResponseJSON(t, &protocol.Cancellation{RunID: current.Run.ID, State: protocol.CancellationAlreadyEnded, Outcome: current.Run.Outcome})
				if !bytes.Equal(got, want) {
					t.Fatalf("receipt retry changed the committed terminal result:\ngot  %s\nwant %s", got, want)
				}
			}
		})
	}
}

func cancelRequest(t *testing.T, api *protocolFixture, runID, reason string) protocol.CancelRunRequest {
	t.Helper()
	target := getRunRequest(t, api, runID)
	ctx := t.Context()
	detail, err := api.query[*protocol.RunDetail](ctx, "runs.get", target)
	if err != nil {
		t.Fatal(err)
	}
	action := detail.Run.Actions.Cancel
	if !action.Allowed || action.Condition == nil {
		t.Fatalf("cannot cancel %s: %+v", runID, detail.Run)
	}
	return protocol.CancelRunRequest{SessionKey: target.SessionKey, RunID: runID, Reason: reason, Condition: action.Condition.Token}
}

func saveCancelRequest(t *testing.T, path string, request protocol.CancelRunRequest) protocol.CancelRunRequest {
	t.Helper()
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".request", data, 0600); err != nil {
		t.Fatal(err)
	}
	return request
}

func loadCancelRequest(t *testing.T, path string) protocol.CancelRunRequest {
	t.Helper()
	data, err := os.ReadFile(path + ".request")
	if err != nil {
		t.Fatal(err)
	}
	var request protocol.CancelRunRequest
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	return request
}
