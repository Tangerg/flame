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

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestAutomaticScheduleDispatchUsesItsCapturedProject(t *testing.T) {
	packaged := filepath.Join(firstPartyPackages, "schedules")
	t.Run("new occurrence", func(t *testing.T) {
		testAutomaticScheduleDispatch(t, packaged, "schedules", false)
	})
	t.Run("independent trigger recovers a pending occurrence", func(t *testing.T) {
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
		if err := os.WriteFile(manifest, []byte(strings.Replace(string(data), `"flame.schedules"`, `"example.project-check"`, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		authorPluginPackage(t, source)
		testAutomaticScheduleDispatch(t, source, "schedules", true)
	})
}

func TestUnavailableScheduleWorkspaceDoesNotBlockItsNextOccurrence(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.poMCPTools(new(installedServerKey(installed.ID, "schedules")), scheduleToolsReady)
	oldWorkspace, newWorkspace := t.TempDir(), t.TempDir()
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Enabled: true, Title: "Daily review", Instructions: "Review this workspace.",
		Cron: "0 9 * * *", TimeZone: "Asia/Shanghai", Cwd: oldWorkspace,
	}), fixtureCommandKey("create-daily-schedule"))
	if err := os.Remove(oldWorkspace); err != nil {
		t.Fatal(err)
	}
	setEnabled := func(enabled bool, key string) {
		t.Helper()
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, enabled), key)
	}
	setEnabled(false, "stop-before-first-firing")
	db, err := persistencefixture.OpenExistingSQL(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := t.Context()
	first := time.Now().UTC().Truncate(time.Minute).Add(-25 * time.Hour)
	second := first.Add(24 * time.Hour)
	scan := func(due time.Time, key string) (state, runID, workspaceID string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, "UPDATE schedules SET next_run_at = ? WHERE id = ?", due.UnixMilli(), saved.Id); err != nil {
			t.Fatal(err)
		}
		setEnabled(true, key)
		awaitScheduleScan(r, installed.source("schedules-provider"), db, saved.Id, due, false)
		if err := db.QueryRowContext(ctx, `SELECT state, coalesce(run_id,''), workspace_id FROM schedule_firings WHERE schedule_id = ? AND due_at = ?`, saved.Id, due.UnixMilli()).Scan(&state, &runID, &workspaceID); err != nil {
			t.Fatalf("missing firing at %v: %v", due, err)
		}
		return state, runID, workspaceID
	}
	state, rejected, captured := scan(first, "scan-captured-unavailable-workspace")
	if state != "refused" || saved.WorkspaceId == nil || captured != *saved.WorkspaceId {
		t.Fatalf("unavailable captured workspace left its firing in state %q for %q", state, captured)
	}
	if rejected != "" {
		t.Fatalf("refused firing produced a Run: %s", rejected)
	}
	var reason string
	if err := db.QueryRowContext(ctx, `SELECT refusal FROM schedule_firings WHERE schedule_id=? AND due_at=?`, saved.Id, first.UnixMilli()).Scan(&reason); err != nil || reason != protocol.ErrWorkspaceUnavailable.Error() {
		t.Fatalf("original refusal evidence = %q, %v", reason, err)
	}
	r.mustPluginCall(scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
		Id: saved.Id, ExpectedRevision: readSchedulePage(r).Rows[0].Revision, Cwd: &newWorkspace,
	}), "repair-schedule-workspace")
	setEnabled(false, "stop-before-next-firing")
	state, accepted, captured := scan(second, "scan-next-firing-with-repaired-workspace")
	expectedWorkspace := testWorkspaceID(t, r.api, newWorkspace)
	if state != "accepted" || captured != expectedWorkspace || accepted == rejected {
		t.Fatalf("next firing = %q, %q in %q, want a new accepted Run in %q", state, accepted, captured, expectedWorkspace)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, accepted)
	run, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, accepted))
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("repaired occurrence did not run: %+v, %v", run, err)
	}
}

func testAutomaticScheduleDispatch(t *testing.T, source, serverName string, restart bool) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := new(installedServerKey(installed.ID, serverName))
	r.poMCPTools(server, scheduleToolsReady)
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
		TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath,
	})
	saved := readScheduleCreate(r, create, fixtureCommandKey("create-schedule"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-before-due"))
	db, err := persistencefixture.OpenExistingSQL(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx := t.Context()
	due := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	if _, err := db.ExecContext(ctx, "UPDATE schedules SET next_run_at = ? WHERE id = ?", due.UnixMilli(), saved.Id); err != nil {
		t.Fatal(err)
	}
	activate := func(key string, paused bool) {
		t.Helper()
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), key)
		awaitScheduleScan(r, installed.source("schedules-provider"), db, saved.Id, due, paused)
	}
	activate(fixtureCommandKey("scan-due-occurrence"), policy.Paused)

	var runID, sessionID, capturedProject, state string
	readFiring := func() {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT coalesce(run_id,''),coalesce(session_id,''),project_id,state
       FROM schedule_firings WHERE schedule_id=? AND due_at=?`, saved.Id, due.UnixMilli()).Scan(&runID, &sessionID, &capturedProject, &state); err != nil {
			t.Fatal(err)
		}
		if capturedProject != project.ID {
			t.Fatalf("occurrence captured Project %q, want %q", capturedProject, project.ID)
		}
	}
	readFiring()
	if restart {
		if state != "pending" || runID != "" || sessionID != "" || activity().AdmittedToday != 0 {
			t.Fatalf("paused project admitted an occurrence: %s, %q, %q", state, runID, sessionID)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), "stop-with-pending-occurrence")
		policy.Paused = false
		r.must(delivery.ProjectsSetBackground, protocol.SetBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, fixtureCommandKey("unpause-project"))
		activate("reopen-with-pending-occurrence", policy.Paused)
		readFiring()
	}
	if state != "accepted" || runID == "" || sessionID == "" {
		t.Fatalf("missing Runtime admission: %s, %q, %q", state, runID, sessionID)
	}
	admitted := activity()
	if admitted.AdmittedToday != 1 || len(admitted.Recent.Data) != 1 {
		t.Fatalf("automatic dispatch admitted %d Runs to the captured Project, want one", admitted.AdmittedToday)
	}
	entry := admitted.Recent.Data[0]
	occurrenceID := fmt.Sprintf("%s:%d", saved.Id, due.UnixMilli())
	if entry.RunID != runID || entry.SessionID != sessionID || entry.Title != "Scheduled project check" || entry.Trigger.Event != "schedule" ||
		entry.Trigger.Source.InstallationID != installed.ID || entry.Trigger.Source.Release != installed.Selected.Digest || entry.Trigger.Source.ContributionID != create.Source.ContributionID ||
		entry.Trigger.OccurrenceID != saved.Id || entry.Trigger.OccurrenceVersion != occurrenceID || entry.Trigger.ProjectID != capturedProject {
		t.Fatalf("automatic dispatch changed its captured occurrence: %+v", entry)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, runID)
	finished, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, runID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("captured scheduled Run did not complete: %+v, %v", finished, err)
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Id != saved.Id || page.Rows[0].LatestRun == nil || page.Rows[0].NextRunAt == nil {
		t.Fatalf("schedule did not retain its firing acceptance: %+v", page)
	}
	result := page.Rows[0].LatestRun
	if result == nil || result.RunId != runID || result.SessionId != sessionID {
		t.Fatalf("catalog result does not identify the accepted cron occurrence: %+v", result)
	}
	if next, err := time.Parse(time.RFC3339Nano, string(*page.Rows[0].NextRunAt)); err != nil || !next.After(due) {
		t.Fatalf("schedule did not advance past its accepted occurrence: %v, %v", next, err)
	}
	if !restart {
		// Restored history reuses the original IDs. Even conflicting imported
		// outcomes cannot settle the same background admission a second time.
		original := activity().Recent.Data[0]
		charges := func() protocol.UsageBucket {
			return r.must(delivery.UsageReport, protocol.UsageReportRequest{ProjectID: project.ID}, "").(*protocol.UsageReport).Totals
		}
		billed := charges()
		if original.Outcome == nil || original.Outcome.Kind != runoutcome.Completed || billed.CallCount == 0 {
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

// A disabled source cannot be observed. Subscribe once it is active, then
// read the firing in case the initial scan already committed its change.
func awaitScheduleScan(r *poMCPRuntime, source protocol.Source, db *sql.DB, id string, due time.Time, paused bool) {
	t := r.t
	t.Helper()
	waitForChange := watchPluginData(r, source)
	var ready bool
	if err := db.QueryRowContext(t.Context(), `SELECT EXISTS(
        SELECT 1 FROM schedule_firings
        WHERE schedule_id = ? AND due_at = ? AND (? OR state <> 'pending')
    )`, id, due.UnixMilli(), paused).Scan(&ready); err != nil {
		t.Fatal(err)
	}
	if !ready {
		waitForChange()
	}
}
