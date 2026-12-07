package persistence

import (
	"context"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type annotationStore struct{ db *database }

func (s *annotationStore) Append(ctx context.Context, e annotation.Entry) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		if err := e.Validate(); err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO session_annotations
		(command_id,installation,release,contribution,contract,session_id,run_id,item_id,content,created_at_ns)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(command_id) DO UPDATE SET command_id=excluded.command_id
		WHERE (installation,release,contribution,contract,session_id,run_id,item_id,content)=
		      (excluded.installation,excluded.release,excluded.contribution,excluded.contract,excluded.session_id,excluded.run_id,excluded.item_id,excluded.content)`, e.CommandID, e.Source.InstallationID, e.Source.Release, e.Source.Contribution, e.Source.ContractReference, e.Subject.SessionID, e.Subject.RunID, e.Subject.ItemID, e.Content.String(), e.CreatedAt.UnixNano())
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err == nil && n == 0 {
			return annotation.ErrConflict
		}
		return err
	})
}

const sessionAnnotationPredicate = `session_id = ?1
	OR run_id IN (SELECT run_id FROM runs WHERE session_id = ?1)
	OR item_id IN (SELECT item_id FROM history_items WHERE session_id = ?1)`

func (s *annotationStore) ListSession(ctx context.Context, sessionID identity.SessionID) ([]annotation.Entry, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]annotation.Entry, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT command_id,installation,release,contribution,contract,
	session_id,run_id,item_id,content,created_at_ns FROM session_annotations WHERE `+sessionAnnotationPredicate+` ORDER BY created_at_ns,command_id`, sessionID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		entries := make([]annotation.Entry, 0)
		for rows.Next() {
			var e annotation.Entry
			var content []byte
			var ns int64
			if err := rows.Scan(&e.CommandID, &e.Source.InstallationID, &e.Source.Release, &e.Source.Contribution, &e.Source.ContractReference, &e.Subject.SessionID, &e.Subject.RunID, &e.Subject.ItemID, &content, &ns); err != nil {
				return nil, err
			}
			e.CreatedAt = time.Unix(0, ns).UTC()
			e.Content, err = framevalue.ParseJSON(content)
			if err != nil {
				return nil, err
			}
			if err := e.Validate(); err != nil {
				return nil, err
			}
			entries = append(entries, e)
		}
		return entries, rows.Err()
	})
}
