package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
)

type RoleStore struct {
	db    *database
	table string
	label string
}

func newRoleStore(db *database, table, label string) *RoleStore {
	return &RoleStore{db: db, table: table, label: label}
}

func (r *RoleStore) Load(ctx context.Context) (modelref.Role, bool, error) {
	setting, err := r.Read(ctx)
	return setting.Role, setting.Version != "" && setting.Version != r.table, err
}

func (r *RoleStore) Read(ctx context.Context) (modelref.RoleSetting, error) {
	return scopedValue(ctx, r.db.read, func(ctx context.Context) (modelref.RoleSetting, error) {
		query := fmt.Sprintf("SELECT provider, model, version FROM %s WHERE id = 1", r.table)
		var provider, model, version string
		err := r.db.connection(ctx).QueryRowContext(ctx, query).Scan(&provider, &model, &version)
		if errors.Is(err, sql.ErrNoRows) {
			return modelref.RoleSetting{Version: r.table}, nil
		}
		if err != nil {
			return modelref.RoleSetting{}, fmt.Errorf("sqlite: load %s: %w", r.label, err)
		}
		role, err := modelref.NewRole(provider, model)
		if err != nil {
			return modelref.RoleSetting{}, fmt.Errorf("sqlite: decode %s: %w", r.label, err)
		}
		return modelref.RoleSetting{Role: role, Version: version}, nil
	})
}

func (r *RoleStore) Seed(ctx context.Context, role modelref.Role) error {
	_, err := r.Replace(ctx, modelref.RoleSetting{Role: role, Version: r.table})
	return err
}

func (r *RoleStore) Replace(ctx context.Context, next modelref.RoleSetting) (modelref.RoleSetting, error) {
	return scopedValue(ctx, r.db.write, func(ctx context.Context) (modelref.RoleSetting, error) {
		var query string
		args := []any{next.Role.Provider(), next.Role.Model()}
		if next.Version == r.table {
			query = fmt.Sprintf(`INSERT INTO %s (id, provider, model, version)
				VALUES (1, ?, ?, lower(hex(randomblob(16)))) ON CONFLICT(id) DO NOTHING RETURNING version`, r.table)
		} else {
			query = fmt.Sprintf(`UPDATE %s SET provider=?, model=?, version=lower(hex(randomblob(16)))
				WHERE id=1 AND version=? RETURNING version`, r.table)
			args = append(args, next.Version)
		}
		err := r.db.connection(ctx).QueryRowContext(ctx, query, args...).Scan(&next.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return modelref.RoleSetting{}, modelref.ErrRoleChanged
		}
		if err != nil {
			return modelref.RoleSetting{}, fmt.Errorf("sqlite: save %s: %w", r.label, err)
		}
		return next, nil
	})
}
