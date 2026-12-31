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
	catalogNamespace = "schedules-newest"
	maxCatalogPage   = 100

	// A clock correction or a delayed reply cannot promote an older firing.
	// Only show a refusal if it is the newest ended firing.
	catalogQuery = `SELECT ` + scheduleColumns + `, schedules.seq,
			started.session_id, started.run_id, started.fired_at, refused.refusal, refused.fired_at
		FROM schedules
		LEFT JOIN firings AS started ON started.seq = (
			SELECT max(seq) FROM firings WHERE schedule_id = schedules.id AND run_id IS NOT NULL)
		LEFT JOIN firings AS refused ON refused.refusal IS NOT NULL AND refused.seq = (
			SELECT max(seq) FROM firings WHERE schedule_id = schedules.id AND capture IS NULL)`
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
		if len(key) != 1 {
			return empty, pagination.ErrInvalidCursor
		}
		seq, err := strconv.ParseInt(key[0], 10, 64)
		if err != nil || seq <= 0 {
			return empty, pagination.ErrInvalidCursor
		}
		predicates = append(predicates, "schedules.seq < ?")
		args = append(args, seq)
	}
	statement := catalogQuery
	if len(predicates) != 0 {
		statement += " WHERE " + strings.Join(predicates, " AND ")
	}
	statement += " ORDER BY schedules.seq DESC LIMIT ?"
	var page pagination.Page[schedule.Listing]
	var position int64
	err = s.each(ctx, "list schedules", statement, append(args, limit+1), func(row scan) error {
		if len(page.Rows) == limit {
			next, err := pagination.Encode(catalogNamespace, scope, []string{strconv.FormatInt(position, 10)})
			page.NextCursor = next
			return err
		}
		entry, err := scanListing(row, &position)
		if err != nil {
			return err
		}
		page.Rows = append(page.Rows, entry)
		return nil
	})
	if err != nil {
		return empty, err
	}
	return page, nil
}

func scanListing(scan scan, position *int64) (schedule.Listing, error) {
	var sessionID, runID sql.NullString
	var startedAt, refusedAt sql.NullInt64
	var reason *protocol.FailureData
	scheduled, err := scanSchedule(func(columns ...any) error {
		return scan(append(columns, position, &sessionID, &runID, &startedAt, firingRefusal.Into(&reason), &refusedAt)...)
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
	if reason != nil {
		listing.LatestRefusal = schedule.RefusedRun{Code: reason.Code, Message: reason.Message, FiredAt: time.UnixMilli(refusedAt.Int64).UTC()}
	}
	return listing, nil
}
