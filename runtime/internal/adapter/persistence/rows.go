package persistence

import (
	"context"
	"database/sql"
	"fmt"
)

type scanRow interface {
	Scan(dest ...any) error
}

func (db *database) eachRow(ctx context.Context, query string, args []any, visit func(scanRow) error) error {
	rows, err := db.connection(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := visit(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func rowsAffected(result sql.Result) (bool, error) {
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("persistence: rows affected: %w", err)
	}
	return count == 1, nil
}
