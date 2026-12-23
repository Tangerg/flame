package bootstrap

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRejectedArchiveExpiresWithoutAnotherUpload(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	const archive = `{"format":"flame.session","revision":"flame.archive.1","exportedAt":"2026-01-01T00:00:00Z",
	"session":{"id":"ses_archived","title":"Original","createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","isolated":false,"favorite":false},
	"runs":[],"items":[],"messages":[],"toolResults":[],"inputs":[],"blobs":[]}`
	stage := func(key string, data string) protocol.Content {
		t.Helper()
		upload := protocol.Upload{Scope: r.Endpoint().Scope(ctx), Key: key, Purpose: protocol.ContentRestore, MediaType: "application/json", Data: []byte(data)}
		result, created, err := r.Endpoint().StageContent(ctx, upload, key, protocol.ContentDigest(upload.Data))
		if err != nil || !created || result.Value.ExpiresAt.IsZero() {
			t.Fatalf("stage %s = %+v, %v", key, result.Value, err)
		}
		return result.Value
	}
	key := fixtureCommandKey("obsolete-transfer-key")
	old := stage(key, archive)
	other := stage(fixtureCommandKey("independent-transfer-key"), "{}")
	review := protocol.PreviewRestoreRequest{Ref: old.Ref, SHA256: old.SHA256, Mode: protocol.RestoreCreate, WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)}
	if _, err := r.api.query[*protocol.RestorePreview](ctx, "history.previewRestore", review); !errors.Is(err, protocol.ErrArchiveRevision) {
		t.Fatalf("review of obsolete archive = %v", err)
	}
	r.close()
	db, err := persistencefixture.OpenRawSQL(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reopenTestStores(t, &cfg)
	// Advance just this persisted deadline while the Runtime is stopped.
	expires := time.Now().Add(500 * time.Millisecond).UnixMilli()
	if _, err := db.ExecContext(ctx, "UPDATE staged_content SET expires_at=? WHERE ref=?", expires, old.Ref); err != nil {
		t.Fatal(err)
	}
	r = poMCPOpen(t, cfg)
	r.startWorkers()
	probe, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	for {
		var present bool
		if err := db.QueryRowContext(probe, "SELECT EXISTS(SELECT 1 FROM staged_content WHERE ref=?)", old.Ref).Scan(&present); err != nil {
			t.Fatalf("checking for expired archive bytes: %v", err)
		}
		if !present {
			if time.Now().UnixMilli() < expires {
				t.Fatal("staged bytes removed before expiry")
			}
			break
		}
		select {
		case <-probe.Done():
			t.Fatal("expired archive bytes persisted on an idle Runtime")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if _, err := r.Endpoint().ReadContent(ctx, old.Ref); !errors.Is(err, delivery.ErrContentGone) {
		t.Fatalf("expired content: %v", err)
	}
	if current, err := r.Endpoint().ReadContent(ctx, other.Ref); err != nil || string(current.Data) != "{}" {
		t.Fatalf("independent content = %q, %v", current.Data, err)
	}
	lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
	if lookup.State != protocol.LookupAccepted || lookup.Body == nil || lookup.Body.State != protocol.BodyExpired || lookup.Decision != nil {
		t.Fatalf("evidence after byte collection: %+v", lookup)
	}
	if page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard]); len(page.Data) != 0 {
		t.Fatalf("rejected archive created sessions: %+v", page.Data)
	}
}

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
