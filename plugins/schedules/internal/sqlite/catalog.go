package sqlite

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	catalogNamespace = "schedules-created-ms"
	catalogOrder     = "created_at DESC, id DESC"
	maxCatalogPage   = 100

	newestFiring = " ORDER BY fired_at DESC, rowid DESC LIMIT 1)"
	// The newest ended firing matters only if it was refused.
	catalogQuery = `SELECT ` + scheduleColumns + `, started.session_id, started.run_id, started.fired_at, refused.refusal, refused.fired_at
		FROM schedules
		LEFT JOIN firings AS started ON started.version = (SELECT version FROM firings WHERE schedule_id = schedules.id AND run_id IS NOT NULL` + newestFiring + `
		LEFT JOIN firings AS refused ON refused.refusal IS NOT NULL
			AND refused.version = (SELECT version FROM firings WHERE schedule_id = schedules.id AND capture IS NULL` + newestFiring
)

func (s *ScheduleStore) Page(ctx context.Context, projectID, cursor string, requested pagination.RequestedLimit) (pagination.Page[schedule.Listing], error) {
	var empty pagination.Page[schedule.Listing]
	var scope, predicates []string
	var args []any
	if projectID != "" {
		project, err := identity.ParseProject(projectID)
		if err != nil {
			return empty, schedule.ErrInvalidProject.Wrap(err)
		}
		scope = []string{project.String()}
		predicates = append(predicates, "project_id = ?")
		args = append(args, project.String())
	}
	key, err := pagination.Decode(cursor, catalogNamespace, scope)
	if err != nil {
		return empty, err
	}
	limit, err := requested.Resolve(maxCatalogPage)
	if err != nil {
		return empty, err
	}
	if len(key) != 0 {
		if len(key) != 2 || schedule.ValidateID(key[1]) != nil {
			return empty, pagination.ErrInvalidCursor
		}
		millis, err := strconv.ParseInt(key[0], 10, 64)
		if err != nil {
			return empty, pagination.ErrInvalidCursor
		}
		predicates = append(predicates, "(created_at, id) < (?, ?)")
		args = append(args, millis, key[1])
	}
	statement := catalogQuery
	if len(predicates) != 0 {
		statement += " WHERE " + strings.Join(predicates, " AND ")
	}
	rows, err := query(ctx, s.db, "list schedules", scanListing, statement+" ORDER BY "+catalogOrder+" LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return empty, err
	}
	return pagination.PageOf(rows, limit, catalogNamespace, scope, func(value schedule.Listing) []string {
		return []string{strconv.FormatInt(value.CreatedAt.UnixMilli(), 10), value.ID}
	})
}

func scanListing(scan scan) (schedule.Listing, error) {
	var sessionID, runID, refusal sql.NullString
	var startedAt, refusedAt sql.NullInt64
	scheduled, err := scanSchedule(func(columns ...any) error {
		return scan(append(columns, &sessionID, &runID, &startedAt, &refusal, &refusedAt)...)
	})
	if err != nil {
		return schedule.Listing{}, err
	}
	listing := schedule.Listing{Snapshot: scheduled.Snapshot()}
	if runID.Valid {
		listing.LatestRun = schedule.StartedRun{
			RunReference: schedule.RunReference{SessionID: sessionID.String, RunID: runID.String}, FiredAt: time.UnixMilli(startedAt.Int64).UTC(),
		}
	}
	reason, err := decodeStored[protocol.FailureData](refusal)
	if reason != nil && err == nil {
		listing.LatestRefusal = schedule.RefusedRun{Code: reason.Code, Message: reason.Message, FiredAt: time.UnixMilli(refusedAt.Int64).UTC()}
	}
	return listing, err
}
