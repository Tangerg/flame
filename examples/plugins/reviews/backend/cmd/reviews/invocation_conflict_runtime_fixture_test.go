package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	reviews "github.com/Tangerg/flame/examples/plugins/reviews/backend/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestInvocationConflictRuntimeFixture(t *testing.T) {
	directory := os.Getenv("FLAME_TEST_REVIEWS_RUNTIME_DATA")
	if directory == "" {
		return
	}
	store := openTestStore(t, directory)
	initial, err := store.list(t.Context())
	if err != nil || len(initial) != 1 {
		t.Fatalf("read initial review: %+v, %v", initial, err)
	}
	prior := reviews.Update{ID: "prior-private-call", ExpectedRevision: 1, Status: reviews.Open}
	admitted, err := framevalue.EncodeJSON(prior)
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := reviews.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var priorIDs []string
	claim := func(ctx context.Context, id string) error {
		invocation, err := frame.NewCommandInvocation(id, contracts.Update.Method().Name(), admitted)
		if err != nil {
			return err
		}
		result, err := store.update(ctx, invocation, prior)
		if err != nil {
			return fmt.Errorf("prepare prior private binding: %w", err)
		}
		if result != (reviews.UpdateResult{Type: reviews.NotFound}) {
			return fmt.Errorf("prepare prior private binding: unexpected outcome %+v", result)
		}
		mu.Lock()
		priorIDs = append(priorIDs, id)
		mu.Unlock()
		return nil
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
	stop := serveObserved(t, unit, func(ctx context.Context, call observedCall) error {
		switch {
		case call.Params.Member == contracts.Update.Method().Name():
			if updates.Add(1) == 1 {
				return claim(ctx, call.Params.CommandID)
			}
		case call.Params.Member == receipt.Method().Name():
			receiptReads.Add(1)
		case call.toolName() == updateReviewTool:
			if toolUpdates.Add(1) == 1 {
				return claim(ctx, call.Params.CommandID)
			}
		}
		return nil
	})
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
	stop()
	expected := initial[0]
	expected.Revision, expected.Status = 2, reviews.Resolved
	current, err := store.list(t.Context())
	if err != nil || !reflect.DeepEqual(current, []reviews.Snapshot{expected}) {
		t.Fatalf("conflict recovery or fresh command changed private state: %+v, %v", current, err)
	}
	var receipts int
	if err := scanDatabase(t.Context(), store.db, `SELECT count(*) FROM commands`, nil, &receipts); err != nil || receipts != 3 {
		t.Fatalf("conflicts replaced or invented private receipts: %d, %v", receipts, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(priorIDs) != 2 || priorIDs[0] == priorIDs[1] {
		t.Fatalf("expected distinct prior Tool and typed identities: %v", priorIDs)
	}
	for _, id := range priorIDs {
		retained, _, err := pluginstorage.ReadReceipt(t.Context(), store.db, pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(id), Method: contracts.Update.Method().Name(), InputDigest: admitted.Digest()})
		if err != nil || !retained.HasReply() {
			t.Fatalf("original private receipt lost: %+v, %v", retained, err)
		}
		result, err := pluginsdk.DecodeReply[reviews.UpdateResult](retained.Reply)
		if err != nil || result != (reviews.UpdateResult{Type: reviews.NotFound}) {
			t.Fatalf("conflict overwrote original private outcome: %+v, %v", result, err)
		}
	}
	if updates.Load() != 2 || toolUpdates.Load() != 1 || receiptReads.Load() != 3 {
		t.Fatalf("conflict recovery changed dispatch: typed=%d tool=%d receipt=%d", updates.Load(), toolUpdates.Load(), receiptReads.Load())
	}
}
