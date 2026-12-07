package sqlite

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/exactint"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/sdk/go/sqlite"
)

const (
	firingPending  = "pending"
	firingAccepted = "accepted"
	firingRefused  = "refused"
)

const (
	pendingFiring   = "state = '" + firingPending + "'"
	acceptedFiring  = "state = '" + firingAccepted + "'"
	dueOrder        = "next_run_at, id"
	occurrenceOrder = "due_at, schedule_id"
)

const runtimeTargetReference = `runtime_target_id INTEGER NOT NULL DEFAULT 1 REFERENCES runtime_target(id)`

func Open(ctx context.Context, path string) (sqlite.Database, error) {
	firstExactInteger := exactint.First().Value()
	return sqlite.OpenSchema(ctx, path, []string{pluginstorage.CommandsSchema, pluginstorage.RuntimeTargetSchema, manualSchema,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS schedules (
			id          TEXT    PRIMARY KEY,
			title       TEXT    NOT NULL DEFAULT '',
			instructions      TEXT    NOT NULL,
			cwd         TEXT    NOT NULL DEFAULT '',
			project_id  TEXT    NOT NULL DEFAULT '',
			provider    TEXT    NOT NULL DEFAULT '',
			model       TEXT    NOT NULL DEFAULT '',
			reasoning_effort TEXT NOT NULL DEFAULT '',
			cron        TEXT    NOT NULL,
			time_zone   TEXT    NOT NULL,
			last_run_at INTEGER,
			next_run_at INTEGER,
			created_at  INTEGER NOT NULL,
			revision    INTEGER NOT NULL DEFAULT %d CHECK (revision BETWEEN %d AND %d)
		)`, firstExactInteger, firstExactInteger, exactint.Maximum),
		`CREATE INDEX IF NOT EXISTS idx_schedules_catalog ON schedules(` + catalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS idx_schedules_project_catalog ON schedules(project_id, ` + catalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS idx_schedules_due
			ON schedules(` + dueOrder + `) WHERE next_run_at IS NOT NULL`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS schedule_firings (
			`+runtimeTargetReference+`,
			schedule_id TEXT    NOT NULL,
			title       TEXT    NOT NULL DEFAULT '',
			instructions      TEXT    NOT NULL,
			cwd         TEXT    NOT NULL DEFAULT '',
			project_id  TEXT    NOT NULL DEFAULT '',
			provider    TEXT    NOT NULL DEFAULT '',
			model       TEXT    NOT NULL DEFAULT '',
			reasoning_effort TEXT NOT NULL DEFAULT '',
			due_at      INTEGER NOT NULL,
			fired_at    INTEGER NOT NULL,
			session_id  TEXT    NOT NULL UNIQUE,
			run_id      TEXT    NOT NULL UNIQUE,
			invocation_json TEXT NOT NULL CHECK(json_valid(invocation_json)),
			state       TEXT    NOT NULL CHECK(state IN ('%s', '%s', '%s')),
			refusal     TEXT,
			CHECK ((state = '%s') = (refusal IS NOT NULL)),
			PRIMARY KEY(schedule_id, due_at)
		)`, firingPending, firingAccepted, firingRefused, firingRefused),
		`CREATE TRIGGER IF NOT EXISTS immutable_schedule_invocation BEFORE UPDATE OF invocation_json ON schedule_firings
		 BEGIN SELECT RAISE(ABORT,'captured invocation is immutable'); END`,
		`CREATE TRIGGER IF NOT EXISTS immutable_manual_request BEFORE UPDATE OF run_id,captured_request_json ON manual_firings
		 BEGIN SELECT RAISE(ABORT,'captured request is immutable'); END`,
		`CREATE INDEX IF NOT EXISTS idx_manual_firings_pending ON manual_firings(run_id) WHERE ` + pendingFiring,
		`CREATE INDEX IF NOT EXISTS idx_manual_firings_accepted
			ON manual_firings(` + manualScheduleID + `, ` + manualFiredMillis + `, run_id DESC) WHERE ` + acceptedFiring,
		`CREATE INDEX IF NOT EXISTS idx_schedule_firings_accepted
			ON schedule_firings(schedule_id, fired_at, run_id DESC) WHERE ` + acceptedFiring,
		`CREATE INDEX IF NOT EXISTS idx_schedule_firings_pending
			ON schedule_firings(` + occurrenceOrder + `) WHERE ` + pendingFiring,
		// One pending occurrence prevents unavailable Run admission from accumulating a new firing on each cron tick.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_schedule_firings_schedule_pending
			ON schedule_firings(schedule_id) WHERE ` + pendingFiring,
	})
}
