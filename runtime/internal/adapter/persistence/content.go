package persistence

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

func (i *idempotencyStore) removeExpired(ctx context.Context, now time.Time) error {
	_, err := i.db.connection(ctx).ExecContext(ctx, `DELETE FROM staged_content WHERE expires_at <= ?`, now.UnixMilli())
	return err
}

// Only committed deadlines drive collection. A publication may signal inside
// a larger transaction. Entering the writer here waits for commit or rollback.
func (b *Bundle) ExpireStagedContent(ctx context.Context) {
	for ctx.Err() == nil {
		var next sql.NullInt64
		err := b.Transactor(ctx, func(ctx context.Context) error {
			if err := b.Idempotency.removeExpired(ctx, time.Now()); err != nil {
				return err
			}
			return b.db.connection(ctx).QueryRowContext(ctx, `SELECT MIN(expires_at) FROM staged_content`).Scan(&next)
		})
		var deadline <-chan time.Time
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			slog.WarnContext(ctx, "staged content cleanup failed", telemetry.Error(err))
			deadline = time.After(time.Minute)
		case next.Valid:
			deadline = time.After(time.Until(time.UnixMilli(next.Int64)))
		}
		select {
		case <-ctx.Done():
			return
		case <-b.Idempotency.earlierExpiry:
		case <-deadline:
		}
	}
}

func (i *idempotencyStore) PublishContent(ctx context.Context, scope operation.ContentScope, now time.Time, contents ...operation.StagedContent) error {
	return i.db.write(ctx, func(ctx context.Context) error {
		conn := i.db.connection(ctx)
		if scope.SessionID != "" || scope.HistoryID != "" {
			var current bool
			if err := conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=? AND history_id=?)`, scope.SessionID, scope.HistoryID).Scan(&current); err != nil {
				return err
			}
			if !current {
				return sessions.ErrHistoryChanged
			}
		}
		if err := i.removeExpired(ctx, now); err != nil {
			return err
		}
		var used int64
		var first sql.NullInt64
		if err := conn.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(data)),0), MIN(expires_at) FROM staged_content`).Scan(&used, &first); err != nil {
			return err
		}
		earlier := false
		for _, c := range contents {
			if c.Purpose == operation.PageBlock {
				result, err := conn.ExecContext(ctx, `UPDATE staged_content SET expires_at = MAX(expires_at, ?)
					WHERE ref=? AND principal=? AND session_id IS NULLIF(?,'') AND purpose=? AND sha256=?`,
					c.ExpiresAt.UnixMilli(), c.Ref, scope.Principal, scope.SessionID, c.Purpose, c.SHA256)
				if err != nil {
					return err
				}
				renewed, err := result.RowsAffected()
				if err != nil {
					return err
				}
				if renewed != 0 {
					continue
				}
			}
			used += int64(len(c.Data))
			if used > operation.StagingCapacity {
				return operation.ErrStagingFull
			}
			_, err := conn.ExecContext(ctx, `INSERT INTO staged_content(session_id,principal,ref,purpose,media_type,name,sha256,expires_at,data)
				VALUES(NULLIF(?,''),?,?,?,?,?,?,?,COALESCE(?, X''))`,
				scope.SessionID, scope.Principal, c.Ref, c.Purpose, c.MediaType, c.Name, c.SHA256, c.ExpiresAt.UnixMilli(), c.Data)
			if err != nil {
				return err
			}
			if !first.Valid || c.ExpiresAt.UnixMilli() < first.Int64 {
				earlier = true
			}
		}
		if earlier {
			select {
			case i.earlierExpiry <- struct{}{}:
			default:
			}
		}
		return nil
	})
}

const availableContent = "ref=? AND principal=? AND expires_at>?"

func (i *idempotencyStore) ContentAvailable(ctx context.Context, ref string, now time.Time) (bool, error) {
	var available bool
	err := i.db.read(ctx, func(ctx context.Context) error {
		return i.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM staged_content WHERE `+availableContent+`)`, ref, operation.ContentOwner(ctx), now.UnixMilli()).Scan(&available)
	})
	return available, err
}

func (i *idempotencyStore) ReadContent(ctx context.Context, ref string, now time.Time) (operation.StagedContent, bool, error) {
	return scopedPair(ctx, i.db.read, func(ctx context.Context) (operation.StagedContent, bool, error) {
		var c operation.StagedContent
		var expiry int64
		err := i.db.connection(ctx).QueryRowContext(ctx, `SELECT ref,purpose,media_type,name,sha256,expires_at,data FROM staged_content WHERE `+availableContent,
			ref, operation.ContentOwner(ctx), now.UnixMilli()).Scan(&c.Ref, &c.Purpose, &c.MediaType, &c.Name, &c.SHA256, &expiry, &c.Data)
		if errors.Is(err, sql.ErrNoRows) {
			return c, false, nil
		}
		if err != nil {
			return c, false, err
		}
		c.ExpiresAt = time.UnixMilli(expiry).UTC()
		return c, true, nil
	})
}
