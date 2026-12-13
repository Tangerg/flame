package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"sync/atomic"
	"testing"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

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
	for index := range 4096 {
		result, err := store.update(t.Context(), fmt.Sprintf("runtime-history-%d", index), admitted, input)
		if err != nil || result.Type != reviews.NotFound {
			t.Fatalf("prepare receipt history: %+v, %v", result, err)
		}
	}
	unit, err := newUnit(store)
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := reviews.NewContracts()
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
	if err := scanDatabase(t.Context(), store.db, `SELECT count(*) FROM invocations`, nil, &receipts); err != nil || receipts != 4098 {
		t.Fatalf("new refusals were lost or recovery wrote receipts: %d, %v", receipts, err)
	}
	if updates.Load() != 1 || toolUpdates.Load() != 1 || receiptReads.Load() != 2 {
		t.Fatalf("history recovery changed dispatch: typed=%d tool=%d receipt=%d", updates.Load(), toolUpdates.Load(), receiptReads.Load())
	}
}
