package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
		if e.SupersedesID != "" {
			previous, err := scanAnnotation(s.db.connection(ctx).QueryRowContext(ctx, selectAnnotations+` WHERE command_id = ?`, e.SupersedesID))
			if errors.Is(err, sql.ErrNoRows) || err == nil && !e.Supersedes(previous) {
				return annotation.ErrConflict
			}
			if err != nil {
				return err
			}
		}
		component, err := encodeStoredJSON(e.Component)
		if err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO session_annotations (`+annotationColumns+`)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
			e.CommandID, e.Source.InstallationID, e.Source.Release, e.Source.Contribution, e.Source.ContractReference, e.Source.ContractDigest,
			e.Subject.SessionID, e.Subject.RunID, e.Subject.ItemID, e.Subject.HistoryID, e.Subject.Digest,
			string(component), e.Position.String(), e.Content.String(), e.CreatedAt.UnixNano(), sql.NullString{String: e.SupersedesID, Valid: e.SupersedesID != ""})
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

const (
	annotationColumns = `command_id,installation,release,contribution,contract,contract_digest,
		session_id,run_id,item_id,history_id,digest,component,position,content,created_at_ns,supersedes_id`
	selectAnnotations          = `SELECT ` + annotationColumns + ` FROM session_annotations`
	sessionAnnotationPredicate = `session_id = ?1`
)

func scanAnnotation(row interface{ Scan(...any) error }) (annotation.Entry, error) {
	var e annotation.Entry
	var component, position, content []byte
	var createdAt int64
	var supersedes sql.NullString
	if err := row.Scan(&e.CommandID, &e.Source.InstallationID, &e.Source.Release, &e.Source.Contribution, &e.Source.ContractReference, &e.Source.ContractDigest,
		&e.Subject.SessionID, &e.Subject.RunID, &e.Subject.ItemID, &e.Subject.HistoryID, &e.Subject.Digest,
		&component, &position, &content, &createdAt, &supersedes); err != nil {
		return annotation.Entry{}, err
	}
	e.CreatedAt, e.SupersedesID = time.Unix(0, createdAt).UTC(), supersedes.String
	var positionErr, contentErr error
	e.Position, positionErr = framevalue.ParseJSON(position)
	e.Content, contentErr = framevalue.ParseJSON(content)
	if err := errors.Join(decodeStoredJSON(component, &e.Component), positionErr, contentErr); err != nil {
		return annotation.Entry{}, fmt.Errorf("sqlite: decode annotation %s: %w", e.CommandID, err)
	}
	return e, e.Validate()
}

func (s *annotationStore) ListSession(ctx context.Context, sessionID identity.SessionID) ([]annotation.Entry, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]annotation.Entry, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, selectAnnotations+` WHERE `+sessionAnnotationPredicate+` ORDER BY created_at_ns,command_id`, sessionID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		entries := make([]annotation.Entry, 0)
		for rows.Next() {
			entry, err := scanAnnotation(rows)
			if err != nil {
				return nil, err
			}
			entries = append(entries, entry)
		}
		return entries, rows.Err()
	})
}
