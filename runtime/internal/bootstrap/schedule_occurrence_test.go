package bootstrap

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestAutomaticScheduleDispatchUsesItsCapturedProject(t *testing.T) {
	packaged := filepath.Join(firstPartyPackages, "schedules")
	t.Run("new_occurrence", func(t *testing.T) {
		testAutomaticScheduleDispatch(t, packaged, false)
	})
	t.Run("independent_trigger_starts_a_waiting_occurrence_after_an_update", func(t *testing.T) {
		source := filepath.Join(t.TempDir(), "project-check")
		if err := os.CopyFS(source, os.DirFS(packaged)); err != nil {
			t.Fatal(err)
		}
		// The backend binary fixes its unit and export names; only the
		// package identity distinguishes the independent installation.
		manifest := filepath.Join(source, testManifestPath)
		data, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifest, []byte(strings.Replace(string(data), `"flame.schedules"`, `"example.project-check"`, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		authorPluginPackage(t, source)
		testAutomaticScheduleDispatch(t, source, true)
	})
}

func TestScheduleCatalogKeepsCreationAndFiringOrderWhenTheClockMovesBack(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	create := func(title string) string {
		t.Helper()
		saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
			Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "default"},
			Title:   title, Instructions: "Review this workspace.", Cron: "0 9 * * *", TimeZone: "UTC",
		}), fixtureCommandKey("save-"+title))
		return saved.Id
	}
	first := create("first")
	request := scheduleRunRequest(r, first)
	before := readScheduleRun(r, request, fixtureCommandKey("first-run"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, before.RunId)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-clock"))
	// The machine clock was a day ahead when the first schedule ran.
	db := openScheduleDatabase(t, cfg, installed.ID)
	ahead := time.Now().Add(24 * time.Hour).UnixMilli()
	if _, err := db.ExecContext(t.Context(), "UPDATE schedules SET created_at=? WHERE id=?", ahead, first); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE firings SET fired_at=? WHERE run_id=?", ahead, before.RunId); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("resume-clock"))
	r.awaitTool(installed.ID, "schedules_list")
	second := create("second")
	after := readScheduleRun(r, request, fixtureCommandKey("next-run"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, after.RunId)
	list := func(cursor *string) *testsupport.SchedulesListV2Output {
		t.Helper()
		query := r.selectedRequest("schedules", testsupport.SchedulesListV2Method, testsupport.SchedulesListV2Input{Cursor: cursor, Limit: generatedNumber(t, "1")})
		return pluginOutput[testsupport.SchedulesListV2Output](r, query, "")
	}
	page := list(nil)
	if len(page.Rows) != 1 || page.NextCursor == "" {
		t.Fatalf("first schedule page: %+v", page)
	}
	rest := list(&page.NextCursor)
	if len(rest.Rows) != 1 || rest.NextCursor != "" {
		t.Fatalf("last schedule page: %+v", rest)
	}
	older, newer := rest.Rows[0], page.Rows[0]
	if newer.Id != second || older.Id != first {
		t.Fatalf("schedule order = %s, %s, want %s, %s", newer.Id, older.Id, second, first)
	}
	if run := older.LatestRun; run == nil || run.RunId != after.RunId || run.SessionId != after.SessionId {
		t.Errorf("latest scheduled run = %+v, want %+v", run, after)
	}

	for _, row := range []*testsupport.SchedulesListing{older, newer} {
		readScheduleDeletion(r, scheduleDeleteRequest(r, row.Id, row.Revision), fixtureCommandKey("remove-"+row.Id))
	}
	create("third")
	if remaining := list(&page.NextCursor); len(remaining.Rows) != 0 || remaining.NextCursor != "" {
		t.Fatalf("an earlier cursor picked up a new definition: %+v", remaining)
	}
}

func TestUnavailableScheduleWorkspaceDoesNotBlockItsNextOccurrence(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	oldWorkspace := t.TempDir()
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Enabled: true, Title: "Daily review", Instructions: "Review this workspace.",
		Cron: "0 9 * * *", TimeZone: "Asia/Shanghai", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &oldWorkspace},
	}), fixtureCommandKey("create-daily-schedule"))
	if saved.WorkspaceId == nil || *saved.WorkspaceId != testWorkspaceID(t, r.api, oldWorkspace) {
		t.Fatalf("schedule lost its original folder: %+v", saved)
	}
	if err := os.Rename(oldWorkspace, filepath.Join(t.TempDir(), "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(oldWorkspace, 0700); err != nil {
		t.Fatal(err)
	}
	replacement := testWorkspaceID(t, r.api, oldWorkspace)
	if replacement == *saved.WorkspaceId {
		t.Fatal("the replacement inherited the old workspace identity")
	}
	setEnabled := func(enabled bool, key string) {
		t.Helper()
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, enabled), key)
	}
	setEnabled(false, "stop-before-first-firing")
	db := openScheduleDatabase(t, cfg, installed.ID)
	first := time.Now().UTC().Truncate(time.Minute).Add(-25 * time.Hour)
	second := first.Add(24 * time.Hour)
	scan := func(due time.Time, key string) *testsupport.SchedulesListing {
		t.Helper()
		makeScheduleDue(t, db, saved.Id, due)
		setEnabled(true, key)
		awaitScheduleScan(r, installed.source("schedules-provider"), db, saved.Id, due, false)
		return readSchedulePage(r).Rows[0]
	}
	refused := scan(first, "scan-captured-unavailable-workspace")
	if refused.LatestRun != nil || refused.LatestRefusal == nil || refused.LatestRefusal.Code != protocol.ErrWorkspaceUnavailable.Code() {
		t.Fatalf("the schedule does not say why its run did not start: %+v", refused)
	}
	requireReplayablePluginRefusal(t, r, scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
		Id: saved.Id, ExpectedRevision: saved.Revision,
		Locator: &testsupport.SchedulesUpdateV2InputLocator{Kind: "root", RootId: saved.WorkspaceId},
	}), "workspace")
	r.mustPluginCall(scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
		Id: saved.Id, ExpectedRevision: saved.Revision,
		Locator: &testsupport.SchedulesUpdateV2InputLocator{Kind: "root", RootId: &replacement},
	}), "repair-schedule-workspace")
	setEnabled(false, "stop-before-next-firing")
	// A later success must clear this refusal even if the wall clock moves back.
	if _, err := db.ExecContext(t.Context(), "UPDATE firings SET fired_at=? WHERE schedule_id=?", time.Now().Add(24*time.Hour).UnixMilli(), saved.Id); err != nil {
		t.Fatal(err)
	}
	started := scan(second, "scan-next-firing-with-repaired-workspace")
	if started.LatestRun == nil || started.LatestRefusal != nil {
		t.Fatalf("the next occurrence did not start: %+v", started)
	}
	session := r.sessionInfo(started.LatestRun.SessionId)
	if session.WorkspaceID != replacement {
		t.Fatalf("the next occurrence started in %q, want %q", session.WorkspaceID, replacement)
	}
	run := waitForProtocolRunTerminal(t, t.Context(), r.api, started.LatestRun.RunId).Run
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("repaired occurrence did not run: %+v", run)
	}
}

func TestPausingOrDeletingAScheduleWithdrawsItsWaitingRun(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Paused project"}, fixtureCommandKey("create-project")).(*protocol.Project)
	activity := func() *protocol.Background {
		t.Helper()
		return r.must(delivery.ProjectsGetBackground, protocol.GetBackgroundRequest{ProjectID: project.ID}, "").(*protocol.Background)
	}
	pauseProject := func(paused bool, key string) {
		t.Helper()
		policy := activity().Policy
		policy.Paused = paused
		r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey(key))
	}
	pauseProject(true, "pause-project")
	create := func(title string) *testsupport.SchedulesCreateV2Output {
		t.Helper()
		return readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
			Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "default"},
			Enabled: true, ProjectId: &project.ID, Title: title, Instructions: "Check the project.", Cron: "0 0 1 1 *", TimeZone: "UTC",
		}), fixtureCommandKey("create-"+title))
	}
	paused, deleted, kept := create("paused"), create("deleted"), create("kept")
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-before-due"))
	db := openScheduleDatabase(t, cfg, installed.ID)
	// The backend starts waiting runs in the order they became due.
	due := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	makeScheduleDue(t, db, paused.Id, due.Add(-2*time.Minute))
	makeScheduleDue(t, db, deleted.Id, due.Add(-time.Minute))
	makeScheduleDue(t, db, kept.Id, due)
	scan := func(projectPaused bool, key string) {
		t.Helper()
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey(key))
		awaitScheduleScan(r, installed.source("schedules-provider"), db, kept.Id, due, projectPaused)
	}
	scan(true, "scan-while-paused")
	if state := activity(); state.AdmittedToday != 0 {
		t.Fatalf("a paused project admitted scheduled work: %+v", state)
	}
	r.mustPluginCall(scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{Id: paused.Id, ExpectedRevision: paused.Revision, Enabled: new(false)}), fixtureCommandKey("pause-schedule"))
	readScheduleDeletion(r, scheduleDeleteRequest(r, deleted.Id, deleted.Revision), fixtureCommandKey("delete-schedule"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-with-waiting-runs"))
	pauseProject(false, "unpause-project")
	scan(false, "scan-after-unpausing")
	if state := activity(); state.AdmittedToday != 1 || len(state.Recent.Data) != 1 || state.Recent.Data[0].Trigger.OccurrenceID != kept.Id {
		t.Fatalf("a withdrawn occurrence started: %+v", state)
	}
}

func testAutomaticScheduleDispatch(t *testing.T, source string, restart bool) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	r.awaitTool(installed.ID, "schedules_list")
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Automatic schedule project"}, fixtureCommandKey("create-project")).(*protocol.Project)
	activity := func() *protocol.Background {
		return r.must(delivery.ProjectsGetBackground, protocol.GetBackgroundRequest{ProjectID: project.ID}, "").(*protocol.Background)
	}
	policy := activity().Policy
	if restart {
		policy.Paused = true
		policy = *r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("pause-project")).(*protocol.BackgroundPolicy)
	}
	create := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Enabled: true, ProjectId: &project.ID, Title: "Scheduled project check",
		Instructions: "Complete the original scheduled work.", Cron: "0 0 1 1 *",
		TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath},
	})
	saved := readScheduleCreate(r, create, fixtureCommandKey("create-schedule"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-before-due"))
	db := openScheduleDatabase(t, cfg, installed.ID)
	ctx := t.Context()
	due := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	makeScheduleDue(t, db, saved.Id, due)
	activate := func(key string, paused bool) {
		t.Helper()
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), key)
		awaitScheduleScan(r, installed.source("schedules-provider"), db, saved.Id, due, paused)
	}
	activate(fixtureCommandKey("scan-due-occurrence"), policy.Paused)

	if restart {
		if waiting := readSchedulePage(r).Rows[0]; waiting.LatestRun != nil || waiting.LatestRefusal != nil || activity().AdmittedToday != 0 {
			t.Fatalf("paused project decided an occurrence: %+v", waiting)
		}
		stageCommandReplacement(t, r, installed, source)
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), "stop-with-pending-occurrence")
		policy.Paused = false
		r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("unpause-project"))
		r.must(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), fixtureCommandKey("update-with-pending-occurrence"))
		installed = r.pluginInstallation(installed.ID)
		activate("reopen-with-pending-occurrence", policy.Paused)
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Id != saved.Id || page.Rows[0].LatestRun == nil || page.Rows[0].NextRunAt == nil {
		t.Fatalf("schedule did not retain its firing acceptance: %+v", page)
	}
	runID, sessionID := page.Rows[0].LatestRun.RunId, page.Rows[0].LatestRun.SessionId
	admitted := activity()
	if admitted.AdmittedToday != 1 || len(admitted.Recent.Data) != 1 {
		t.Fatalf("automatic dispatch admitted %d Runs to the captured Project, want one", admitted.AdmittedToday)
	}
	entry := admitted.Recent.Data[0]
	occurrenceID := fmt.Sprintf("%s:%d", saved.Id, due.UnixMilli())
	if entry.RunID != runID || entry.SessionID != sessionID || entry.Title != "Scheduled project check" || entry.Trigger.Event != "schedule" ||
		entry.Trigger.Source.InstallationID != installed.ID || entry.Trigger.Source.Release != installed.Selected.Digest || entry.Trigger.Source.ContributionID != create.Source.ContributionID ||
		entry.Trigger.OccurrenceID != saved.Id || entry.Trigger.OccurrenceVersion != occurrenceID || entry.Trigger.ProjectID != project.ID {
		t.Fatalf("automatic dispatch changed its captured occurrence: %+v", entry)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, runID)
	finished, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, runID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("captured scheduled Run did not complete: %+v, %v", finished, err)
	}
	if next, err := time.Parse(time.RFC3339Nano, string(*page.Rows[0].NextRunAt)); err != nil || !next.After(due) {
		t.Fatalf("schedule did not advance past its accepted occurrence: %v, %v", next, err)
	}
	if !restart {
		// Restored history reuses the original IDs. Even conflicting imported
		// outcomes cannot settle the same background admission a second time.
		original := activity().Recent.Data[0]
		charges := func() protocol.UsageSummary {
			return r.must(delivery.UsageReport, protocol.UsageReportRequest{ProjectID: project.ID}, "").(*protocol.UsageReport).Totals
		}
		billed := charges()
		if original.Outcome == nil || original.Outcome.Kind != runoutcome.Completed || billed.Calls == 0 {
			t.Fatalf("missing project settlement: %+v, %+v", original, billed)
		}
		archive, err := r.api.exportArchive(ctx, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		if len(archive.Runs) != 1 || archive.Runs[0].ID != runID {
			t.Fatalf("unexpected scheduled history: %+v", archive.Runs)
		}
		for _, detail := range []string{"first imported outcome", "second imported outcome"} {
			archive.Runs[0].Outcome = protocol.Outcome{Kind: runoutcome.Canceled, Detail: detail}
			restored, err := restoreArchive(ctx, r.Endpoint(), *archive)
			if err != nil {
				t.Fatal(err)
			}
			imported := r.must("runs.get", protocol.GetRunRequest{SessionKey: protocol.SessionKey{SessionID: sessionID, HistoryID: restored.Session.HistoryID}, RunID: runID}, "").(*protocol.RunDetail)
			if imported.Run.Background != nil || imported.Run.Outcome == nil || imported.Run.Outcome.Detail != detail {
				t.Fatalf("imported run retained live authority: %+v", imported.Run)
			}
			if recent := activity().Recent.Data; len(recent) != 1 || !reflect.DeepEqual(recent[0], original) {
				t.Fatalf("archive changed original admission: %+v vs %+v", recent, original)
			}
			if after := charges(); !reflect.DeepEqual(after, billed) {
				t.Fatalf("archive changed project charges: %+v vs %+v", after, billed)
			}
		}
	}
}

func openScheduleDatabase(t *testing.T, cfg assemblyConfig, installation string) *sql.DB {
	t.Helper()
	db, err := disttest.OpenExistingSQLite(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installation, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func makeScheduleDue(t *testing.T, db *sql.DB, id string, due time.Time) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), "UPDATE schedules SET next_run_at = ? WHERE id = ?", due.UnixMilli(), id); err != nil {
		t.Fatal(err)
	}
}

// A disabled source cannot be observed. Subscribe once it is active, then
// read the firing in case the initial scan already committed its change.
func awaitScheduleScan(r *poMCPRuntime, source protocol.Source, db *sql.DB, id string, due time.Time, paused bool) {
	t := r.t
	t.Helper()
	waitForChange := watchPluginData(r, source)
	var ready bool
	if err := db.QueryRowContext(t.Context(), `SELECT EXISTS(
        SELECT 1 FROM firings
        WHERE schedule_id = ? AND due_at = ? AND (? OR capture IS NULL)
    )`, id, due.UnixMilli(), paused).Scan(&ready); err != nil {
		t.Fatal(err)
	}
	if !ready {
		waitForChange()
	}
}
