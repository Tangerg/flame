package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var errChildRunStartReservationConflict = errors.New("persistence: child run start reservation conflict")

var childRunReservation = sqljson.New[runs.ChildRunStartReservation]("reservation")

func childRunStartReservationsSchema() string {
	return `CREATE TABLE IF NOT EXISTS child_run_start_reservations (
		` + childRunReservation.Definition() + `,
		member_id TEXT GENERATED ALWAYS AS (json_extract(reservation, '$.memberId')) STORED NOT NULL UNIQUE,
		run_id TEXT GENERATED ALWAYS AS (json_extract(reservation, '$.runId')) STORED NOT NULL UNIQUE,
		session_id TEXT GENERATED ALWAYS AS (json_extract(reservation, '$.sessionId')) STORED NOT NULL,
		root_run_id TEXT GENERATED ALWAYS AS (json_extract(reservation, '$.rootRunId')) STORED NOT NULL,
		outcome TEXT CHECK (` + oneOf("outcome", runs.ChildRunStarted, runs.ChildRunStartAborted) + `),
		FOREIGN KEY(root_run_id,session_id) REFERENCES runs(run_id,session_id) ON DELETE CASCADE
	)`
}

// Rows survive conclusion so publications stay idempotent without guessing from
// absence.
type ChildRunStartReservationStore struct{ db *database }

func newChildRunStartReservationStore(db *database) *ChildRunStartReservationStore {
	return &ChildRunStartReservationStore{db: db}
}

func (c *ChildRunStartReservationStore) Reserve(ctx context.Context, reservation runs.ChildRunStartReservation) error {
	if err := reservation.Validate(); err != nil {
		return err
	}
	return c.db.write(ctx, func(ctx context.Context) error {
		if _, err := c.db.connection(ctx).ExecContext(ctx, `INSERT INTO child_run_start_reservations(reservation) VALUES (?)
			ON CONFLICT(member_id) DO NOTHING`, childRunReservation.Of(reservation)); err != nil {
			return fmt.Errorf("persistence: reserve child run start: %w", err)
		}
		_, _, err := c.outcome(ctx, reservation)
		return err
	})
}

func (c *ChildRunStartReservationStore) Conclude(ctx context.Context, reservation runs.ChildRunStartReservation, outcome runs.ChildRunStartOutcome) (changed bool, err error) {
	return scopedValue(ctx, c.db.write, func(ctx context.Context) (bool, error) {
		stored, reserved, err := c.outcome(ctx, reservation)
		switch {
		case err != nil:
			return false, err
		case stored == outcome:
			return false, nil
		case !reserved, stored != "":
			return false, errChildRunStartReservationConflict
		}
		if _, err := c.db.connection(ctx).ExecContext(ctx, `UPDATE child_run_start_reservations SET outcome = ? WHERE member_id = ?`,
			outcome, reservation.MemberID); err != nil {
			return false, fmt.Errorf("persistence: conclude child run start reservation: %w", err)
		}
		return true, nil
	})
}

// outcome is empty while the reservation is open. A member that is reserved for
// something else is a conflict.
func (c *ChildRunStartReservationStore) outcome(ctx context.Context, reservation runs.ChildRunStartReservation) (runs.ChildRunStartOutcome, bool, error) {
	return scopedPair(ctx, c.db.read, func(ctx context.Context) (runs.ChildRunStartOutcome, bool, error) {
		var outcome runs.ChildRunStartOutcome
		var same bool
		err := c.db.connection(ctx).QueryRowContext(ctx, `SELECT COALESCE(outcome, ''), reservation = ? FROM child_run_start_reservations WHERE member_id = ?`,
			childRunReservation.Of(reservation), reservation.MemberID).Scan(&outcome, &same)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("persistence: read child run start reservation: %w", err)
		}
		if !same {
			return "", false, errChildRunStartReservationConflict
		}
		return outcome, true, nil
	})
}
