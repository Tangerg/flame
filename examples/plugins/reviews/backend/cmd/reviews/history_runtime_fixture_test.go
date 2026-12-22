package main

import (
	"context"
	"io"
	"os"
	"reflect"
	"sync/atomic"
	"testing"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestReceiptHistoryRuntimeFixture(t *testing.T) {
	directory := os.Getenv("FLAME_TEST_REVIEWS_RUNTIME_DATA")
	if directory == "" {
		return
	}
	store := openTestStore(t, directory)
	initial, err := store.list(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	input := reviews.Update{ID: "history-missing", ExpectedRevision: 1, Status: reviews.Open}
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	// Cross the former lifetime quota with one real receipt and independent
	// historical IDs. Only the new commands need separate durable commits.
	const history = 4096
	contracts, err := reviews.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	seed, err := frame.NewCommandInvocation("history-1", contracts.Update.Method().Name(), admitted)
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.update(t.Context(), seed, input)
	if err != nil || result.Type != reviews.NotFound {
		t.Fatalf("seed receipt: %+v, %v", result, err)
	}
	err = store.db.RunIndependentTx(t.Context(), func(ctx context.Context) error {
		_, err := store.db.Executor(ctx).ExecContext(ctx, `WITH RECURSIVE ids(n) AS (
    SELECT 2 UNION ALL SELECT n+1 FROM ids WHERE n < ?
)
INSERT INTO commands (id,method,business_input_json,reply)
SELECT 'history-' || n, method, business_input_json, reply FROM ids, commands WHERE id='history-1'`, history)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	unit, err := newUnit(store)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := pluginsdk.ReceiptMethod()
	if err != nil {
		t.Fatal(err)
	}
	var updates, toolUpdates, receiptReads atomic.Int32
	stop := serveObserved(t, unit, func(_ context.Context, call observedCall) error {
		switch {
		case call.Params.Member == contracts.Update.Method().Name():
			updates.Add(1)
		case call.Params.Member == receipt.Method().Name():
			receiptReads.Add(1)
		case call.toolName() == updateReviewTool:
			toolUpdates.Add(1)
		}
		return nil
	})
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
	stop()
	current, err := store.list(t.Context())
	if err != nil || !reflect.DeepEqual(current, initial) {
		t.Fatalf("history refusal changed private review: %+v, %v", current, err)
	}
	var receipts int
	if err := scanDatabase(t.Context(), store.db, `SELECT count(*) FROM commands`, nil, &receipts); err != nil || receipts != history+4 {
		t.Fatalf("new refusals were lost or recovery wrote receipts: %d, %v", receipts, err)
	}
	if updates.Load() != 2 || toolUpdates.Load() != 2 || receiptReads.Load() != 4 {
		t.Fatalf("history recovery changed dispatch: typed=%d tool=%d receipt=%d", updates.Load(), toolUpdates.Load(), receiptReads.Load())
	}
}
