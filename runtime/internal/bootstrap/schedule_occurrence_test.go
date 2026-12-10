package bootstrap

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
		rename := strings.NewReplacer(
			`"flame.schedules"`, `"example.project-check"`,
			`"schedules": {`, `"project-check": {`,
			`"server": "schedules"`, `"server": "project-check"`,
			`"schedules-provider"`, `"project-check-trigger"`,
		)
		for _, path := range []string{"plugin.json", "mcp.json", "io.github.tangerg.flame/declaration.json"} {
			file := filepath.Join(source, path)
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(rename.Replace(string(data))), 0600); err != nil {
				t.Fatal(err)
			}
		}
		authorPluginPackage(t, source)
		testAutomaticScheduleDispatch(t, source, "project-check", true)
	})
}

func TestUnavailableScheduleWorkspaceDoesNotBlockItsNextOccurrence(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.poMCPTools(&protocol.MCPServerID{
		Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID},
		Name:   "schedules",
	}, scheduleToolsReady)
	oldWorkspace, newWorkspace := t.TempDir(), t.TempDir()
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Enabled: true, Title: "Daily review", Instructions: "Review this workspace.",
		Cron: "0 9 * * *", TimeZone: "Asia/Shanghai", Cwd: oldWorkspace,
	}), "create-daily-schedule")
	if err := os.Remove(oldWorkspace); err != nil {
		t.Fatal(err)
	}
	setEnabled := func(enabled bool, key string) {
		t.Helper()
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{
			InstallationID: installed.ID, Enabled: enabled,
		}, key)
	}
	setEnabled(false, "stop-before-first-firing")
	db, err := persistencefixture.OpenExistingSQL(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := protocolLifecycleContext(t.Context())
	first := time.Now().UTC().Truncate(time.Minute).Add(-25 * time.Hour)
	second := first.Add(24 * time.Hour)
	scan := func(due time.Time, key string) (state, runID, cwd string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, "UPDATE schedules SET next_run_at = ? WHERE id = ?", due.UnixMilli(), saved.Id); err != nil {
			t.Fatal(err)
		}
		scanned := managedServiceChange(t, r, protocol.TopicPluginDataChanged)
		setEnabled(true, key)
		requireManagedServiceChange(t, scanned)
		if err := db.QueryRowContext(ctx, `SELECT state, run_id, cwd FROM schedule_firings WHERE schedule_id = ? AND due_at = ?`, saved.Id, due.UnixMilli()).Scan(&state, &runID, &cwd); err != nil {
			t.Fatalf("missing firing at %v: %v", due, err)
		}
		return state, runID, cwd
	}
	state, rejected, captured := scan(first, "scan-captured-unavailable-workspace")
	if state != "refused" || captured != saved.Cwd {
		t.Fatalf("unavailable captured workspace left its firing in state %q for %q", state, captured)
	}
	if _, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: rejected}); !errors.Is(err, protocol.ErrRunNotFound) {
		t.Fatalf("refused firing produced a Run: %v", err)
	}
	var reason string
	if err := db.QueryRowContext(ctx, `SELECT refusal FROM schedule_firings WHERE run_id = ?`, rejected).Scan(&reason); err != nil || !strings.Contains(reason, saved.Cwd) {
		t.Fatalf("original refusal evidence = %q, %v", reason, err)
	}
	updated := r.must(delivery.PluginsCall, scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
		Id: saved.Id, ExpectedRevision: readSchedulePage(r, protocol.PageQuery{}).Data[0].Revision, Cwd: &newWorkspace,
	}), "repair-schedule-workspace").(*protocol.CallPluginResponse)
	if updated.Failure != nil {
		t.Fatal(updated.Failure)
	}
	setEnabled(false, "stop-before-next-firing")
	state, accepted, captured := scan(second, "scan-next-firing-with-repaired-workspace")
	canonical, err := filepath.EvalSymlinks(newWorkspace)
	if err != nil || state != "accepted" || captured != canonical || accepted == rejected {
		t.Fatalf("next firing = %q, %q in %q, want a new accepted Run in %q, path error %v", state, accepted, captured, canonical, err)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, accepted)
	run, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: accepted})
	if err != nil || run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
		t.Fatalf("repaired occurrence did not run: %+v, %v", run, err)
	}
}

func testAutomaticScheduleDispatch(t *testing.T, source, serverName string, restart bool) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := &protocol.MCPServerID{
		Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID},
		Name:   serverName,
	}
	r.poMCPTools(server, scheduleToolsReady)
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Automatic schedule project"}, "create-project").(*protocol.Project)
	activity := func() *protocol.ProjectBackgroundActivity {
		return r.must(delivery.ProjectsGetBackground, protocol.GetProjectRequest{ProjectID: project.ID}, "").(*protocol.ProjectBackgroundActivity)
	}
	policy := activity().Policy
	if restart {
		policy.Paused = true
		policy = *r.must(delivery.ProjectsSetBackground, protocol.SetProjectBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, "pause-project").(*protocol.ProjectBackgroundPolicy)
	}
	create := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Enabled: true, ProjectId: &project.ID, Title: "Scheduled project check",
		Instructions: "Complete the original scheduled work.", Cron: "0 0 1 1 *",
		TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath,
	})
	saved := readScheduleCreate(r, create, "create-schedule")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID}, "stop-before-due")
	db, err := persistencefixture.OpenExistingSQL(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx := protocolLifecycleContext(t.Context())
	due := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	if _, err := db.ExecContext(ctx, "UPDATE schedules SET next_run_at = ? WHERE id = ?", due.UnixMilli(), saved.Id); err != nil {
		t.Fatal(err)
	}
	activate := func(key string) {
		t.Helper()
		scanned := managedServiceChange(t, r, protocol.TopicPluginDataChanged)
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, key)
		requireManagedServiceChange(t, scanned)
	}
	activate("scan-due-occurrence")

	var runID, sessionID, capturedProject string
	if err := db.QueryRowContext(ctx, `SELECT run_id, session_id, project_id
		FROM schedule_firings WHERE schedule_id = ? AND due_at = ?`, saved.Id, due.UnixMilli()).Scan(&runID, &sessionID, &capturedProject); err != nil {
		t.Fatal(err)
	}
	if capturedProject != project.ID {
		t.Fatalf("occurrence captured Project %q, want %q", capturedProject, project.ID)
	}
	if restart {
		if _, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: runID}); !errors.Is(err, protocol.ErrRunNotFound) {
			t.Fatalf("the paused Project should retain an unadmitted occurrence, got %v", err)
		}
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID}, "stop-with-pending-occurrence")
		policy.Paused = false
		r.must(delivery.ProjectsSetBackground, protocol.SetProjectBackgroundPolicyRequest{ProjectID: project.ID, Policy: policy}, "unpause-project")
		activate("reopen-with-pending-occurrence")
	}
	admitted := activity()
	if admitted.Admitted != 1 || len(admitted.Recent) != 1 {
		t.Fatalf("automatic dispatch admitted %d Runs to the captured Project, want one", admitted.Admitted)
	}
	entry := admitted.Recent[0]
	occurrenceID := fmt.Sprintf("%s:%d", saved.Id, due.UnixMilli())
	if entry.RunID != runID || entry.SessionID != sessionID || entry.Source.Name != "schedule" ||
		entry.Source.InstallationID != installed.ID || entry.Source.Release != installed.Selected.Digest || entry.Source.Contribution != create.Route.Contribution ||
		entry.Source.ID != saved.Id || entry.Source.Version != occurrenceID || entry.Source.ProjectID != capturedProject {
		t.Fatalf("automatic dispatch changed its captured occurrence: %+v", entry)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, runID)
	finished, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: runID})
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("captured scheduled Run did not complete: %+v, %v", finished, err)
	}
	page := readSchedulePage(r, protocol.PageQuery{})
	if len(page.Data) != 1 || page.Data[0].Id != saved.Id || page.Data[0].LatestRun == nil || page.Data[0].NextRunAt == nil {
		t.Fatalf("schedule did not retain its firing acceptance: %+v", page)
	}
	result := page.Data[0].LatestRun
	if result == nil || result.RunId != runID || result.SessionId != sessionID {
		t.Fatalf("catalog result does not identify the accepted cron occurrence: %+v", result)
	}
	if next, err := time.Parse(time.RFC3339Nano, string(*page.Data[0].NextRunAt)); err != nil || !next.After(due) {
		t.Fatalf("schedule did not advance past its accepted occurrence: %v, %v", next, err)
	}
}
