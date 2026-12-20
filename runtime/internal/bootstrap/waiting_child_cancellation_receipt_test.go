package bootstrap

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"iter"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

const (
	waitingChildReceiptEnv    = "FLAME_TEST_WAITING_CHILD_CANCEL_RECEIPT"
	waitingChildReceiptKey    = "original-waiting-child-cancel"
	waitingChildReceiptReason = "Cancel the originally interrupted sibling"
)

type waitingChildReceiptCrashStore struct {
	operation.ReplayStore
	path          string
	awaitSurvivor func() protocol.Request
}

type waitingChildReceiptCut struct {
	Outcome         jsontext.Value `json:"outcome"`
	SurvivingRunID  string         `json:"survivingRunId"`
	SurvivingItemID string         `json:"survivingItemId"`
}

func (s waitingChildReceiptCrashStore) Complete(ctx context.Context, record operation.ReplayRecord) (operation.ReplayRecord, error) {
	if len(record.Settlement) == 0 {
		return s.ReplayStore.Complete(ctx, record)
	}
	original, found, err := s.ReplayStore.Lookup(ctx, record.Key, record.Fingerprint)
	if err != nil {
		return operation.ReplayRecord{}, err
	}
	if !found || len(original.Settlement) == 0 || !bytes.Equal(original.Settlement, record.Settlement) {
		return operation.ReplayRecord{}, errors.New("original waiting child cancellation settlement was not durably staged")
	}
	// A released sibling can enter an Effect outside the cancellation
	// recovery window. Cut only once its question is durably waiting.
	survivor := s.awaitSurvivor()
	data, err := json.Marshal(waitingChildReceiptCut{
		Outcome: record.Payload, SurvivingRunID: survivor.RunID, SurvivingItemID: survivor.ItemID,
	})
	if err != nil {
		return operation.ReplayRecord{}, err
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return operation.ReplayRecord{}, err
	}
	os.Exit(commandCrashExit)
	return operation.ReplayRecord{}, nil
}

func TestWaitingChildCancellationReceiptCrashHelper(t *testing.T) {
	path := os.Getenv(waitingChildReceiptEnv)
	if path == "" {
		return
	}
	_, api, stores := openProtocolRuntime(t, waitingSiblingModel())
	meta := waitingChildCancellationMeta()
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, os.Getenv("FLAME_HOME")), Title: "cancel waiting sibling",
	})
	if err != nil {
		t.Fatal(err)
	}
	opening, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both siblings"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "first waiting sibling")
	pending, err := api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: opening.RunID})
	if err != nil || len(pending.Data) != 2 {
		t.Fatalf("expected at least one waiting sibling: %+v, %v", pending, err)
	}
	canceledRunID := pending.Data[0].RunID
	endpoint, err := delivery.NewEndpoint(api.Handler, delivery.EndpointConfig{
		Lifetime: t.Context(),
		IdempotencyStore: waitingChildReceiptCrashStore{
			ReplayStore: stores.Idempotency, path: path,
			awaitSurvivor: func() protocol.Request {
				return awaitSurvivingSibling(t, ctx, api, opening.RunID, canceledRunID)
			},
		},
		ValidateStorage: stores.ValidateDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	result := endpoint.Invoke(ctx, delivery.RunsCancel, saveCancelRequest(t, path, cancelRequest(t, api, canceledRunID, waitingChildReceiptReason)), protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: waitingChildReceiptKey})
	if result.Failure == nil {
		t.Fatal("waiting child cancellation returned without reaching its receipt cut")
	}
	if settlement, ok := errors.AsType[*runs.CancellationSettlementError](result.Failure); ok {
		t.Fatalf("waiting child cancellation did not reach its receipt cut: %v", settlement)
	}
	t.Fatalf("waiting child cancellation did not reach its receipt cut: %v (%v)", result.Failure, errors.Unwrap(result.Failure))
}

func awaitSurvivingSibling(t *testing.T, ctx context.Context, api *protocolFixture, rootRunID, canceledRunID string) protocol.Request {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{
		Topics: []protocol.RuntimeTopic{protocol.TopicInterruptsChanged},
	})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		pending, err := api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: rootRunID})
		if err != nil {
			t.Fatal(err)
		}
		if len(pending.Data) == 1 {
			survivor := pending.Data[0]
			if survivor.RunID != canceledRunID && survivor.RunID != rootRunID {
				return survivor
			}
		}
		_, err, ok := next()
		if err != nil || !ok {
			t.Fatalf("the surviving sibling did not commit its question after cancellation: %+v, %v, %v", pending, err, ctx.Err())
		}
	}
}

func TestWaitingChildCancellationRecoversOriginalAcknowledgement(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "original-child-cancel-outcome.json")
	requireCrash(t, "TestWaitingChildCancellationReceiptCrashHelper", waitingChildReceiptEnv+"="+path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cut waitingChildReceiptCut
	if err := json.Unmarshal(data, &cut); err != nil {
		t.Fatal(err)
	}
	var original struct {
		Value *protocol.Cancellation `json:"value"`
	}
	if err := json.Unmarshal(cut.Outcome, &original); err != nil {
		t.Fatal(err)
	}
	want := original.Value
	if want == nil || want.State != protocol.CancellationAlreadyEnded || want.Outcome == nil ||
		want.Outcome.Kind != runoutcome.Canceled || want.Outcome.Detail != waitingChildReceiptReason {
		t.Fatalf("the original operation did not produce child cancellation: %s", data)
	}

	host, api, _ := openProtocolRuntime(t, waitingSiblingModel())
	meta := waitingChildCancellationMeta()
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	child, err := api.GetRun(ctx, getRunRequest(t, api, want.RunID))
	if err != nil || child.Run.ParentRunID == "" {
		t.Fatalf("canceled child history: %+v, %v", child, err)
	}
	answerWaitingSibling(t, ctx, api, child.Run.RootRunID, cut)
	finished, err := api.GetRun(ctx, getRunRequest(t, api, child.Run.RootRunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed ||
		finished.Run.Status != protocol.RunStatusFinished {
		t.Fatalf("the parent did not move beyond the original result: %+v, %v; original %+v", finished, err, child.Run.RootRunID)
	}

	endpoint := host.Endpoint()
	request := loadCancelRequest(t, path)
	limited := protocol.CallMetadata{IdempotencyKey: waitingChildReceiptKey}
	if result := endpoint.Invoke(ctx, delivery.RunsCancel, request, limited); !errors.Is(result.Failure, protocol.ErrCapabilityNotNeg) {
		t.Fatalf("unnegotiated child cancellation replay exposed its original outcome: %+v", result)
	}
	opts := protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: waitingChildReceiptKey}
	recovered, err := endpoint.Call[protocol.CancelRunRequest, *protocol.Cancellation](ctx, delivery.RunsCancel, request, opts)
	if err != nil {
		t.Fatal(err)
	}
	got, expected := cancellationResponseJSON(t, recovered), cancellationResponseJSON(t, want)
	if !bytes.Equal(got, expected) {
		t.Fatalf("the replay adopted a later parent observation:\ngot  %s\nwant %s", got, expected)
	}
	if result := endpoint.Invoke(ctx, delivery.RunsCancel, request, limited); !errors.Is(result.Failure, protocol.ErrCapabilityNotNeg) {
		t.Fatalf("settled child receipt bypassed capability negotiation: %+v", result)
	}
	request.Reason = "different reason"
	if result := endpoint.Invoke(ctx, delivery.RunsCancel, request, opts); !errors.Is(result.Failure, protocol.ErrIdempotencyConflict) {
		t.Fatalf("changed request reused the child cancellation key: %+v", result)
	}
}

func answerWaitingSibling(t *testing.T, ctx context.Context, api *protocolFixture, rootRunID string, cut waitingChildReceiptCut) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	pending, err := api.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: rootRunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("the surviving sibling did not retain its question %q: %+v, %v", cut.SurvivingItemID, pending, err)
	}
	survivor := pending.Data[0]
	if survivor.RunID != cut.SurvivingRunID || survivor.ItemID != cut.SurvivingItemID {
		t.Fatalf("the surviving question changed across restart: %+v, want %s / %s", survivor, cut.SurvivingRunID, cut.SurvivingItemID)
	}
	_, events, err := api.respondObserved(ctx, replyTo(survivor, "Yes"))
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "answered surviving sibling")
	waitForProtocolRunTerminal(t, ctx, api, rootRunID)
}
