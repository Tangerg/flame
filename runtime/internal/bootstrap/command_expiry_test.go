package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestExpiredReceiptNeverReadmitsALateCommand(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	const key = "expiring-session-creation"
	request := protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Original"}}
	original := r.must(delivery.SessionsCreate, request, key).(*protocol.SessionInfo)
	r.close()
	questionCrashDatabase(t, cfg.stores.DataDirectory, `UPDATE idempotency_records SET expires_at=0 WHERE key='expiring-session-creation'`)
	reopenTestStores(t, &cfg)
	r = poMCPOpen(t, cfg)
	verify := func() {
		t.Helper()
		lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
		if lookup.State != "expired" || lookup.Decision != nil || lookup.Receipt != nil {
			t.Fatalf("expired receipt leaked an outcome or disappeared: %+v", lookup)
		}
		if result := r.invoke(delivery.SessionsCreate, request, key); !errors.Is(result.Failure, protocol.ErrKeyConflict) {
			t.Fatalf("late submission: %+v", result)
		}
	}
	verify()
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Independent"}}, "independent-session-creation")
	r = reopenPluginRuntime(t, r, &cfg)
	verify()
	page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{Search: request.Title}, "").(*protocol.Page[protocol.SessionCard])
	if len(page.Data) != 1 || page.Data[0].ID != original.ID {
		t.Fatalf("late command changed the original session: %+v", page.Data)
	}
}
