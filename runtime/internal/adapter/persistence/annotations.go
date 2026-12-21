package persistence

import (
	"context"
	json "encoding/json/v2"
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
		author, err := json.Marshal(e.Author, json.Deterministic(true))
		if err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO session_annotations
        (command_id,installation,release,contribution,contract,session_id,run_id,item_id,content,created_at_ns,
        history_id,digest,contract_digest,author,position,supersedes_id)
        SELECT ?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12,?13,?14,?15,nullif(?16,'')
        WHERE ?16='' OR EXISTS (
        SELECT 1 FROM session_annotations
        WHERE command_id=?16 AND installation=?2 AND release=?3 AND contribution=?4 AND contract=?5
        AND session_id=?6 AND run_id=?7 AND item_id=?8 AND history_id=?11 AND digest=?12 AND contract_digest=?13 AND author=?14)
        ON CONFLICT DO NOTHING`, e.CommandID, e.Source.InstallationID, e.Source.Release, e.Source.Contribution, e.Source.ContractReference,
			e.Subject.SessionID, e.Subject.RunID, e.Subject.ItemID, e.Content.String(), e.CreatedAt.UnixNano(), e.Subject.HistoryID,
			e.Subject.Digest, e.Source.ContractDigest, string(author), e.Position.String(), e.SupersedesID)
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

const sessionAnnotationPredicate = `session_id = ?1`

func (s *annotationStore) ListSession(ctx context.Context, sessionID identity.SessionID) ([]annotation.Entry, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]annotation.Entry, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT command_id,installation,release,contribution,contract,
	session_id,run_id,item_id,content,created_at_ns,history_id,digest,contract_digest,author,position,coalesce(supersedes_id,'') FROM session_annotations WHERE `+sessionAnnotationPredicate+` ORDER BY created_at_ns,command_id`, sessionID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		entries := make([]annotation.Entry, 0)
		for rows.Next() {
			var e annotation.Entry
			var content, position, author []byte
			var ns int64
			if err := rows.Scan(&e.CommandID, &e.Source.InstallationID, &e.Source.Release, &e.Source.Contribution, &e.Source.ContractReference, &e.Subject.SessionID, &e.Subject.RunID, &e.Subject.ItemID, &content, &ns, &e.Subject.HistoryID, &e.Subject.Digest, &e.Source.ContractDigest, &author, &position, &e.SupersedesID); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(author, &e.Author, json.RejectUnknownMembers(true)); err != nil {
				return nil, err
			}
			e.CreatedAt = time.Unix(0, ns).UTC()
			e.Position, err = framevalue.ParseJSON(position)
			if err != nil {
				return nil, err
			}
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
