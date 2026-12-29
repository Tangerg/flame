package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ModeStore struct{ db *database }

func newModeStore(db *database) *ModeStore {
	return &ModeStore{db: db}
}

func approvalDefaultModeSchema() string {
	modes := approval.DefaultModes()
	names := make([]string, len(modes))
	for i, mode := range modes {
		names[i] = string(mode)
	}
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS approval_policy (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			mode TEXT CHECK (mode IN ('%s')),
			mode_version TEXT NOT NULL DEFAULT (lower(hex(randomblob(16))))
		)`, strings.Join(names, "', '"))
}

func (s *ModeStore) Policy(ctx context.Context, id identity.SessionID) (approvals.Policy, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (approvals.Policy, error) {
		var value approvals.Policy
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT coalesce(p.mode,''), p.mode_version,
			coalesce(s.plan_only,0), coalesce(s.history_id || '.' || s.plan_mode_version,'')
			FROM approval_policy p LEFT JOIN sessions s ON s.id=?
			WHERE p.id=1 AND (?='' OR s.id IS NOT NULL)`, id, id).
			Scan(&value.Mode, &value.Version, &value.PlanOnly, &value.PlanVersion)
		if errors.Is(err, sql.ErrNoRows) && !id.IsZero() {
			return approvals.Policy{}, session.ErrNotFound
		}
		if err != nil {
			return approvals.Policy{}, fmt.Errorf("persistence: read approval policy: %w", err)
		}
		return value, nil
	})
}

// InPlanMode is false for a Session that is not recorded yet: one that opens
// with its first Run resolves its Tools before both are committed.
func (s *ModeStore) InPlanMode(ctx context.Context, id identity.SessionID) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (held bool, err error) {
		err = s.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=? AND plan_only)`, id).Scan(&held)
		if err != nil {
			return false, fmt.Errorf("persistence: read session plan mode: %w", err)
		}
		return held, nil
	})
}

func (s *ModeStore) SetDefaultMode(ctx context.Context, mode approval.Mode) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE approval_policy
			SET mode=?, mode_version=lower(hex(randomblob(16))) WHERE id=1`, mode)
		if err != nil {
			return fmt.Errorf("persistence: save default approval mode: %w", err)
		}
		return nil
	})
}

// A plan-only restriction belongs to the Session, independently of whether a
// Plan document exists. Preserve its generation across both entry and exit.
func (s *ModeStore) setPlanMode(ctx context.Context, id identity.SessionID, enabled bool, approved *uint64) (bool, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (bool, error) {
		if err := validateResource("change session plan mode", id); err != nil {
			return false, err
		}
		statement := `UPDATE sessions SET plan_only=?,plan_mode_version=lower(hex(randomblob(16)))
			WHERE id=? AND plan_only<>?`
		args := []any{enabled, id, enabled}
		if approved != nil {
			statement += ` AND EXISTS(SELECT 1 FROM session_plans WHERE session_id=sessions.id AND revision=?)`
			args = append(args, *approved)
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, statement, args...)
		if err != nil {
			return false, fmt.Errorf("persistence: change session plan mode: %w", err)
		}
		return rowChanged(result, "change session plan mode")
	})
}

func (s *ModeStore) StartPlanMode(ctx context.Context, id identity.SessionID) (bool, error) {
	return s.setPlanMode(ctx, id, true, nil)
}

func (s *ModeStore) EndPlanMode(ctx context.Context, id identity.SessionID, revision uint64) (bool, error) {
	return s.setPlanMode(ctx, id, false, &revision)
}

func (s *ModeStore) ClearPlanMode(ctx context.Context, id identity.SessionID) (bool, error) {
	return s.setPlanMode(ctx, id, false, nil)
}

func rowChanged(result sql.Result, operation string) (bool, error) {
	changed, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("persistence: %s: %w", operation, err)
	}
	return changed == 1, nil
}
