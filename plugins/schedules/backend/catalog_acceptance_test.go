package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestCatalogKeepsTheLastAcceptedIdentityAtTheSameFiringTime(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "schedules.db")
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := pluginstorage.BindRuntimeTarget(ctx, db, protocol.Store{ID: "original", Generation: "first"}); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewScheduleStore(db)
	now := time.UnixMilli(1700000000634).UTC()
	definition, err := schedule.New("sch_acceptance", schedule.Draft{
		Instructions: "Review the workspace.", Cron: "* * * * *", TimeZone: "UTC", Enabled: true,
	}, "", now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Insert(ctx, definition); err != nil {
		t.Fatal(err)
	}
	invocation := framecall.Invocation{ID: "catalog", Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "schedules"}}
	input, err := framevalue.EncodeJSON(wire.ItemInput{ID: definition.ID()})
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(map[string]schedule.RunReference)
	capture := func(suffix, commandID string, firedAt time.Time) schedule.ManualRun {
		t.Helper()
		sessionID, err := identity.NewSession(suffix)
		if err != nil {
			t.Fatal(err)
		}
		runID, err := identity.NewRun(suffix)
		if err != nil {
			t.Fatal(err)
		}
		request, err := definition.ManualRun(commandID, firedAt, invocation, "manual-scope")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pluginstorage.AdmitCommand[schedule.RunReference](ctx, db, wire.RunNow, request.CommandID(), input, nil); err != nil {
			t.Fatal(err)
		}
		if err := store.QueueManual(ctx, request); err != nil {
			t.Fatal(err)
		}
		accepted[request.EventVersion()] = schedule.RunReference{SessionID: sessionID.String(), RunID: runID.String()}
		return request
	}
	first := capture("zz", "manual-one", now)
	second := capture("bb", "manual-two", now)
	late := capture("aa-late", "manual-unsettled", now.Add(-time.Second))
	admissionFor := func(request schedule.ManualRun) *pluginstorage.Admission[schedule.RunReference] {
		t.Helper()
		command, err := pluginstorage.ResumeCommand[schedule.RunReference](ctx, db, wire.RunNow, request.CommandID())
		if err != nil {
			t.Fatal(err)
		}
		return command
	}
	if err := store.AcceptManual(ctx, first, accepted[first.EventVersion()], admissionFor(second)); err == nil {
		t.Fatal("a different command acknowledged the first firing")
	}
	accept := func(request schedule.ManualRun) {
		t.Helper()
		if err := store.AcceptManual(ctx, request, accepted[request.EventVersion()], admissionFor(request)); err != nil {
			t.Fatal(err)
		}
	}
	assertLatest := func(want schedule.RunRequest, revision uint64) {
		t.Helper()
		page, err := listSchedules(ctx, store, wire.ListInput{})
		if err != nil || len(page.Rows) != 1 {
			t.Fatalf("catalog: %+v, %v", page, err)
		}
		row := page.Rows[0]
		if row.Revision != revision || !row.LatestRun.FiredAt.Equal(want.FiredAt()) || row.LatestRun.RunID != accepted[want.EventVersion()].RunID || row.LatestRun.SessionID != accepted[want.EventVersion()].SessionID {
			t.Fatalf("catalog revision %d latest %+v, want revision %d Run %s in Session %s", row.Revision, row.LatestRun, revision, accepted[want.EventVersion()].RunID, accepted[want.EventVersion()].SessionID)
		}
	}
	accept(first)
	assertLatest(first, 2)
	pending, err := store.PendingManual(ctx, "", 1)
	if err != nil || len(pending) != 1 || pending[0].Scope() != "manual-scope" || pending[0].CommandID() != second.CommandID() {
		t.Fatalf("first outstanding command: %+v, %v", pending, err)
	}
	pending, err = store.PendingManual(ctx, pending[0].CommandID(), 1)
	if err != nil || len(pending) != 1 || pending[0].CommandID() != late.CommandID() {
		t.Fatalf("next outstanding command: %+v, %v", pending, err)
	}
	accept(second)
	assertLatest(second, 3)
	accept(late)
	accept(first)
	assertLatest(second, 4)
	current, err := store.Get(ctx, definition.ID())
	if err != nil {
		t.Fatal(err)
	}
	cronSession, err := identity.NewSession("cron")
	if err != nil {
		t.Fatal(err)
	}
	cronRun, err := identity.NewRun("cron")
	if err != nil {
		t.Fatal(err)
	}
	claim, err := current.Claim(now, invocation, "background-scope")
	if err != nil {
		t.Fatal(err)
	}
	cronRef := schedule.RunReference{SessionID: cronSession.String(), RunID: cronRun.String()}
	accepted[claim.Occurrence().EventVersion()] = cronRef
	claimed, err := store.Claim(ctx, claim)
	if err != nil || !claimed {
		t.Fatalf("claim cron occurrence: %t, %v", claimed, err)
	}
	if err := store.AcceptOccurrence(ctx, claim.Occurrence(), cronRef); err != nil {
		t.Fatal(err)
	}
	assertLatest(claim.Occurrence(), 6)
	last := capture("after-cron", "manual-last", now)
	accept(last)
	if err := store.AcceptOccurrence(ctx, claim.Occurrence(), cronRef); err != nil {
		t.Fatal(err)
	}
	assertLatest(last, 7)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	store = sqlite.NewScheduleStore(reopened)
	assertLatest(last, 7)
	if pending, err := store.PendingManual(ctx, "", 1); err != nil || len(pending) != 0 {
		t.Fatalf("acknowledged commands returned to the dispatch queue: %+v, %v", pending, err)
	}
}
