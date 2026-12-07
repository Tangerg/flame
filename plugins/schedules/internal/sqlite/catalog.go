package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	catalogNamespace = "schedules-created-ms"
	catalogOrder     = "created_at DESC, id DESC"
	maxCatalogPage   = 100
)

func (s *ScheduleStore) ListPage(ctx context.Context, projectID, cursor string, requested pagination.RequestedLimit) (pagination.Page[scheduling.CatalogEntry], error) {
	var empty pagination.Page[scheduling.CatalogEntry]
	var scope, predicates []string
	var args []any
	if projectID != "" {
		project, err := identity.ParseProject(projectID)
		if err != nil {
			return empty, fmt.Errorf("%w: %w", schedule.ErrInvalidProject, err)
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
	query := "SELECT " + scheduleColumns + " FROM schedules"
	if len(predicates) != 0 {
		query += " WHERE " + strings.Join(predicates, " AND ")
	}
	query += " ORDER BY " + catalogOrder + " LIMIT ?"
	rows, err := s.readCatalog(ctx, query, append(args, limit+1)...)
	if err != nil {
		return empty, err
	}
	return pagination.PageOf(rows, limit, catalogNamespace, scope, func(value scheduling.CatalogEntry) []string {
		return []string{strconv.FormatInt(value.Definition.CreatedAt().UnixMilli(), 10), value.Definition.ID()}
	})
}

func (s *ScheduleStore) readCatalog(ctx context.Context, pageQuery string, args ...any) ([]scheduling.CatalogEntry, error) {
	var entries []scheduling.CatalogEntry
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		// The definition already owns the latest accepted time. Resolve its original firing
		// in the same read, preferring the cron capture when two accepted times coincide.
		rows, err := s.db.Executor(ctx).QueryContext(ctx, `WITH page AS (`+pageQuery+`)
			SELECT page.*, COALESCE(occurrence.session_id, json_extract(manual.captured_request_json, '$.sessionId')),
			       COALESCE(occurrence.run_id, manual.run_id)
			FROM page
			LEFT JOIN schedule_firings occurrence ON occurrence.run_id = (
				SELECT run_id FROM schedule_firings
				WHERE schedule_id = page.id AND fired_at = page.last_run_at AND `+acceptedFiring+`
				ORDER BY run_id DESC LIMIT 1)
			LEFT JOIN manual_firings manual ON occurrence.run_id IS NULL AND manual.run_id = (
				SELECT run_id FROM manual_firings
				WHERE `+manualScheduleID+` = page.id AND `+manualFiredMillis+` = page.last_run_at AND `+acceptedFiring+`
				ORDER BY run_id DESC LIMIT 1)
			ORDER BY page.created_at DESC, page.id DESC`, args...)
		if err != nil {
			return fmt.Errorf("sqlite: read schedule catalog: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var sessionID, runID sql.NullString
			definition, err := scanSchedule(func(dest ...any) error {
				return rows.Scan(append(dest, &sessionID, &runID)...)
			})
			if err != nil {
				return fmt.Errorf("sqlite: scan schedule catalog: %w", err)
			}
			entry := scheduling.CatalogEntry{Definition: definition}
			if sessionID.Valid && runID.Valid {
				entry.LatestRun = &scheduling.RunReference{SessionID: sessionID.String, RunID: runID.String}
			}
			entries = append(entries, entry)
		}
		return rows.Err()
	})
	return entries, err
}
