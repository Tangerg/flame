package sqlite

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/exactint"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
)

const dueOrder = "next_run_at, id"

func Schema() []string {
	return []string{
		pluginstorage.RuntimeTargetSchema,
		// Open catalog cursors must stay ahead of all older definitions,
		// even if the newest definitions are deleted before another insert.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS schedules (
			seq INTEGER PRIMARY KEY AUTOINCREMENT,
			id TEXT NOT NULL UNIQUE,
			title TEXT NOT NULL,
			instructions TEXT NOT NULL,
			cwd TEXT NOT NULL,
			workspace_id TEXT NOT NULL CHECK((cwd = '') = (workspace_id = '')),
			project_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			reasoning_effort TEXT NOT NULL,
			cron TEXT NOT NULL,
			time_zone TEXT NOT NULL,
			next_run_at INTEGER,
			created_at INTEGER NOT NULL,
			revision INTEGER NOT NULL CHECK(revision BETWEEN %d AND %d)
		)`, exactint.First().Value(), exactint.Maximum),
		`CREATE INDEX IF NOT EXISTS schedules_project_catalog ON schedules(project_id)`,
		`CREATE INDEX IF NOT EXISTS schedules_due ON schedules(` + dueOrder + `) WHERE next_run_at IS NOT NULL`,
		// Withdrawing an automatic occurrence drops the right to start it.
		// The row stays until Runtime rules out or confirms a prior start.
		`CREATE TABLE IF NOT EXISTS firings (
			seq INTEGER PRIMARY KEY,
			version TEXT NOT NULL UNIQUE,
			runtime_target_id INTEGER NOT NULL DEFAULT 1 REFERENCES runtime_target(id),
			schedule_id TEXT NOT NULL,
			due_at INTEGER CHECK(due_at IS NULL OR version = schedule_id || ':' || due_at),
			fired_at INTEGER NOT NULL CHECK(due_at IS NULL OR fired_at >= due_at),
			` + firingCapture.Definition() + `,
			withdrawn_by TEXT REFERENCES commands(id) CHECK(withdrawn_by IS NULL OR due_at IS NOT NULL),
			session_id TEXT UNIQUE,
			run_id TEXT UNIQUE,
			` + firingRefusal.Definition() + `,
			CHECK((session_id IS NULL) = (run_id IS NULL)),
			CHECK((capture IS NOT NULL) + (withdrawn_by IS NOT NULL) + (run_id IS NOT NULL) + (refusal IS NOT NULL) = 1)
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS firings_withdrawn_by ON firings(withdrawn_by) WHERE withdrawn_by IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS firings_pending ON firings(seq) WHERE ` + unsettled,
		// An occurrence that has to wait holds back the next one, instead of
		// piling up with every tick.
		`CREATE UNIQUE INDEX IF NOT EXISTS firings_waiting_occurrence ON firings(schedule_id) WHERE ` + waitingOccurrence,
		`CREATE INDEX IF NOT EXISTS firings_ended ON firings(schedule_id) WHERE ` + ended,
		`CREATE INDEX IF NOT EXISTS firings_started ON firings(schedule_id) WHERE run_id IS NOT NULL`,
	}
}
