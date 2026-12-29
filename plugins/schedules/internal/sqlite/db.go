package sqlite

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/exactint"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const dueOrder = "next_run_at, id"

func Open(ctx context.Context, path string) (framesqlite.Database, error) {
	return framesqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		pluginstorage.RuntimeTargetSchema,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS schedules (
			id TEXT PRIMARY KEY,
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
		`CREATE INDEX IF NOT EXISTS schedules_catalog ON schedules(` + catalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS schedules_project_catalog ON schedules(project_id, ` + catalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS schedules_due ON schedules(` + dueOrder + `) WHERE next_run_at IS NOT NULL`,
		// The end replaces the capture, so a firing cannot end twice. No firing
		// is captured before the database belongs to a Runtime store.
		`CREATE TABLE IF NOT EXISTS firings (
			version TEXT PRIMARY KEY,
			runtime_target_id INTEGER NOT NULL DEFAULT 1 REFERENCES runtime_target(id),
			schedule_id TEXT NOT NULL,
			due_at INTEGER CHECK(due_at IS NULL OR version = schedule_id || ':' || due_at),
			fired_at INTEGER NOT NULL CHECK(due_at IS NULL OR fired_at >= due_at),
			` + firingCapture.Definition() + `,
			session_id TEXT UNIQUE,
			run_id TEXT UNIQUE,
			` + firingRefusal.Definition() + `,
			CHECK((session_id IS NULL) = (run_id IS NULL)),
			CHECK((capture IS NOT NULL) + (run_id IS NOT NULL) + (refusal IS NOT NULL) = 1)
		)`,
		`CREATE INDEX IF NOT EXISTS firings_pending ON firings(fired_at) WHERE capture IS NOT NULL`,
		// An occurrence that has to wait holds back the next one, instead of
		// piling up with every tick.
		`CREATE UNIQUE INDEX IF NOT EXISTS firings_waiting_occurrence ON firings(schedule_id) WHERE ` + waitingOccurrence,
		`CREATE INDEX IF NOT EXISTS firings_ended ON firings(schedule_id, fired_at) WHERE capture IS NULL`,
		`CREATE INDEX IF NOT EXISTS firings_started ON firings(schedule_id, fired_at) WHERE run_id IS NOT NULL`,
	})
}
