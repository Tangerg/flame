package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	annotatingComponent = sqljson.New[extension.AnnotationSource]("component").OrNull()
	annotatedPosition   = sqljson.New[framevalue.JSON]("position")
	annotationContent   = sqljson.New[framevalue.JSON]("content")
)

type annotationStore struct{ db *database }

func (s *annotationStore) Append(ctx context.Context, e annotation.Entry, ifAbsent bool) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		if err := e.Validate(); err != nil {
			return err
		}
		if ifAbsent {
			if err := s.requireAbsent(ctx, e); err != nil {
				return err
			}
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
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO session_annotations (`+annotationColumns+`)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
			e.CommandID, e.Source.InstallationID, e.Source.Release, e.Source.Contribution, e.Source.ContractReference, e.Source.ContractDigest,
			e.Subject.SessionID, e.Subject.RunID, e.Subject.ItemID, e.Subject.HistoryID, e.Subject.Digest,
			annotatingComponent.Of(e.Component), annotatedPosition.Of(e.Position), annotationContent.Of(e.Content), e.CreatedAt.UnixNano(), sql.NullString{String: e.SupersedesID, Valid: e.SupersedesID != ""})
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

func (s *annotationStore) requireAbsent(ctx context.Context, e annotation.Entry) error {
	rows, err := s.db.connection(ctx).QueryContext(ctx, selectAnnotations+`
		WHERE item_id = ? AND position = ? AND NOT EXISTS (
			SELECT 1 FROM session_annotations newer WHERE newer.supersedes_id = session_annotations.command_id
		)`, e.Subject.ItemID, annotatedPosition.Of(e.Position))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		current, err := scanAnnotation(rows)
		if err != nil {
			return err
		}
		if e.SameSubjectAndParties(current) {
			return annotation.ErrConflict
		}
	}
	return rows.Err()
}

const (
	annotationColumns = `command_id,installation,release,contribution,contract,contract_digest,
		session_id,run_id,item_id,history_id,digest,component,position,content,created_at_ns,supersedes_id`
	selectAnnotations          = `SELECT ` + annotationColumns + ` FROM session_annotations`
	sessionAnnotationPredicate = `session_id = ?1`
)

func scanAnnotation(row interface{ Scan(...any) error }) (annotation.Entry, error) {
	var e annotation.Entry
	var createdAt int64
	var supersedes sql.NullString
	if err := row.Scan(&e.CommandID, &e.Source.InstallationID, &e.Source.Release, &e.Source.Contribution, &e.Source.ContractReference, &e.Source.ContractDigest,
		&e.Subject.SessionID, &e.Subject.RunID, &e.Subject.ItemID, &e.Subject.HistoryID, &e.Subject.Digest,
		annotatingComponent.Into(&e.Component), annotatedPosition.Into(&e.Position), annotationContent.Into(&e.Content), &createdAt, &supersedes); err != nil {
		return annotation.Entry{}, fmt.Errorf("persistence: read annotation %s: %w", e.CommandID, err)
	}
	e.CreatedAt, e.SupersedesID = time.Unix(0, createdAt).UTC(), supersedes.String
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
