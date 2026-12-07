package sqlite

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	catalogNamespace = "schedules-created-ms"
	catalogOrder     = "created_at DESC, id DESC"
	maxCatalogPage   = 100
)

func (s *ScheduleStore) ListPage(ctx context.Context, projectID, cursor string, requested pagination.RequestedLimit) (pagination.Page[schedule.Schedule], error) {
	var empty pagination.Page[schedule.Schedule]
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
	rows, err := s.query(ctx, "read schedule catalog", query, append(args, limit+1)...)
	if err != nil {
		return empty, err
	}
	return pagination.PageOf(rows, limit, catalogNamespace, scope, func(value schedule.Schedule) []string {
		return []string{strconv.FormatInt(value.CreatedAt().UnixMilli(), 10), value.ID()}
	})
}
