package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
)

func (i *idempotencyStore) PublishContent(ctx context.Context, owner string, c operation.StagedContent, now time.Time) error {
	return i.db.write(ctx, func(tx context.Context) error {
		conn := i.db.connection(tx)
		if c.SessionID != "" || c.HistoryID != "" {
			var current bool
			if err := conn.QueryRowContext(tx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=? AND history_id=?)`, c.SessionID, c.HistoryID).Scan(&current); err != nil {
				return err
			}
			if !current {
				return sessions.ErrHistoryChanged
			}
		}
		if _, err := conn.ExecContext(tx, `DELETE FROM staged_content WHERE expires_at <= ?`, now.UnixMilli()); err != nil {
			return err
		}
		var used int64
		if err := conn.QueryRowContext(tx, `SELECT COALESCE(SUM(length(data)),0) FROM staged_content`).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(c.Data)) > operation.StagingCapacity {
			return operation.ErrStagingFull
		}
		_, err := conn.ExecContext(tx, `INSERT INTO staged_content(session_id,principal,ref,purpose,media_type,name,sha256,expires_at,data) VALUES(NULLIF(?,''),?,?,?,?,?,?,?,?)`,
			c.SessionID, owner, c.Ref, c.Purpose, c.MediaType, c.Name, c.SHA256, c.ExpiresAt.UnixMilli(), c.Data)
		return err
	})
}

const availableContent = "ref=? AND principal=? AND expires_at>?"

func (i *idempotencyStore) ContentAvailable(ctx context.Context, ref string, now time.Time) (bool, error) {
	var available bool
	err := i.db.read(ctx, func(tx context.Context) error {
		return i.db.connection(tx).QueryRowContext(tx, `SELECT EXISTS(SELECT 1 FROM staged_content WHERE `+availableContent+`)`, ref, operation.ContentOwner(tx), now.UnixMilli()).Scan(&available)
	})
	return available, err
}

func (i *idempotencyStore) ReadContent(ctx context.Context, ref string, now time.Time) (operation.StagedContent, bool, error) {
	return scopedPair(ctx, i.db.read, func(tx context.Context) (operation.StagedContent, bool, error) {
		var c operation.StagedContent
		var expiry int64
		err := i.db.connection(tx).QueryRowContext(tx, `SELECT ref,purpose,media_type,name,sha256,expires_at,data FROM staged_content WHERE `+availableContent,
			ref, operation.ContentOwner(tx), now.UnixMilli()).Scan(&c.Ref, &c.Purpose, &c.MediaType, &c.Name, &c.SHA256, &expiry, &c.Data)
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
