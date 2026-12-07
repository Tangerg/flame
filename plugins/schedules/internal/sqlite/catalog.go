package sqlite

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	catalogNamespace = "schedules-created-ms"
	catalogOrder     = "created_at DESC, id DESC"
	maxCatalogPage   = 100
)

func (s *ScheduleStore) ListPage(ctx context.Context, cursor string, requested pagination.RequestedLimit) (pagination.Page[schedule.Schedule], error) {
	var empty pagination.Page[schedule.Schedule]
	key, err := pagination.Decode(cursor, catalogNamespace, nil)
	if err != nil {
		return empty, err
	}
	limit, err := requested.Resolve(maxCatalogPage)
	if err != nil {
		return empty, err
	}
	query := "SELECT " + scheduleColumns + " FROM schedules"
	var args []any
	if len(key) != 0 {
		if len(key) != 2 || schedule.ValidateID(key[1]) != nil {
			return empty, pagination.ErrInvalidCursor
		}
		millis, err := strconv.ParseInt(key[0], 10, 64)
		if err != nil {
			return empty, pagination.ErrInvalidCursor
		}
		query += " WHERE (created_at, id) < (?, ?)"
		args = append(args, millis, key[1])
	}
	query += " ORDER BY " + catalogOrder + " LIMIT ?"
	rows, err := s.query(ctx, "list schedules", query, append(args, limit+1)...)
	if err != nil {
		return empty, err
	}
	return pagination.PageOf(rows, limit, catalogNamespace, nil, func(value schedule.Schedule) []string {
		return []string{strconv.FormatInt(value.CreatedAt().UnixMilli(), 10), value.ID()}
	})
}
