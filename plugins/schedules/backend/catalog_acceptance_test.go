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
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestCatalogKeepsTheLastAcceptedIdentityAtTheSameFiringTime(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "schedules.db")
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := pluginstorage.BindRuntimeTarget(ctx, db, "original"); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewScheduleStore(db)
	now := time.UnixMilli(1700000000634).UTC()
	definition, err := schedule.New("sch_acceptance", schedule.Draft{
		Instructions: "Review the workspace.", Cron: "* * * * *", TimeZone: "UTC", Enabled: true,
	}, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Insert(ctx, definition); err != nil {
		t.Fatal(err)
	}
	invocation := framecall.Invocation{ID: "catalog", Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "schedules"}}
	capture := func(suffix string, firedAt time.Time) schedule.ManualRun {
		t.Helper()
		sessionID, err := identity.NewSession(suffix)
		if err != nil {
			t.Fatal(err)
		}
		runID, err := identity.NewRun(suffix)
		if err != nil {
			t.Fatal(err)
		}
		request, err := definition.ManualRun("manual-"+suffix, sessionID, runID, firedAt, invocation)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.QueueManual(ctx, request); err != nil {
			t.Fatal(err)
		}
		return request
	}
	first := capture("zz", now)
	second := capture("aa", now)
	late := capture("late", now.Add(-time.Second))
	accept := func(request schedule.RunRequest) {
		t.Helper()
		if err := store.AcceptRun(ctx, request); err != nil {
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
		if row.Revision != revision || !row.LatestRun.FiredAt.Equal(want.FiredAt()) || row.LatestRun.RunID != want.RunID().String() || row.LatestRun.SessionID != want.SessionID().String() {
			t.Fatalf("catalog revision %d latest %+v, want revision %d Run %s in Session %s", row.Revision, row.LatestRun, revision, want.RunID(), want.SessionID())
		}
	}
	accept(first)
	assertLatest(first, 2)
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
	claim, err := current.Claim(cronSession, cronRun, now, invocation)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := store.Claim(ctx, claim)
	if err != nil || !claimed {
		t.Fatalf("claim cron occurrence: %t, %v", claimed, err)
	}
	accept(claim.Occurrence())
	assertLatest(claim.Occurrence(), 6)
	last := capture("after-cron", now)
	accept(last)
	accept(claim.Occurrence())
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
}
