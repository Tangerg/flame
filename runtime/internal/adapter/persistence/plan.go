package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type PlanStore struct{ db *database }

func newPlanStore(db *database) *PlanStore {
	return &PlanStore{db: db}
}

func (p *PlanStore) List(ctx context.Context, sessionID identity.SessionID) ([]plan.Step, error) {
	state, err := p.State(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return state.Document().Steps, nil
}

func (p *PlanStore) State(ctx context.Context, sessionID identity.SessionID) (plan.Current, error) {
	return p.Version(ctx, sessionID, 0)
}

func (p *PlanStore) Version(ctx context.Context, sessionID identity.SessionID, requested uint64) (plan.Current, error) {
	return scopedValue(ctx, p.db.read, func(ctx context.Context) (plan.Current, error) {
		if err := validateResource("read Session Plan", sessionID); err != nil {
			return plan.Current{}, err
		}
		var (
			stored    planDocumentRow
			revision  uint64
			updatedNs int64
		)
		query := `SELECT p.document,doc.content,p.revision,p.updated_at FROM plan_revisions p
           JOIN sessions s ON s.id=p.session_id AND s.history_id=p.history_id
           LEFT JOIN plan_documents doc ON doc.digest=p.document WHERE p.session_id=?`
		args := []any{sessionID}
		if requested != 0 {
			query += " AND p.revision=?"
			args = append(args, requested)
		}
		query += " ORDER BY p.revision DESC LIMIT 1"
		err := p.db.connection(ctx).QueryRowContext(ctx, query, args...).Scan(&stored.digest, &stored.content, &revision, &updatedNs)
		if errors.Is(err, sql.ErrNoRows) {
			return plan.Current{}, nil
		}
		if err != nil {
			return plan.Current{}, fmt.Errorf("sqlite: read Plan: %w", err)
		}
		document, err := stored.decode()
		if err != nil {
			return plan.Current{}, err
		}
		state, err := plan.Restore(plan.Snapshot{Document: document, Revision: revision, UpdatedAt: time.Unix(0, updatedNs).UTC()})
		if err != nil {
			return plan.Current{}, fmt.Errorf("sqlite: restore Plan: %w", err)
		}
		current, err := plan.CurrentOf(state)
		if err != nil {
			return plan.Current{}, fmt.Errorf("sqlite: own Plan state: %w", err)
		}
		return current, nil
	})
}

// planDocumentRow is NULL where the history holds no Plan.
type planDocumentRow struct{ digest, content sql.NullString }

type planDocumentContent struct {
	Author plugin.BindingChoice `json:"author"`
	Steps  []planworkflow.Step  `json:"steps"`
}

func (r planDocumentRow) decode() (plan.Document, error) {
	if !r.digest.Valid {
		return plan.Document{}, nil
	}
	if framevalue.Hash([]byte(r.content.String)).String() != r.digest.String {
		return plan.Document{}, errors.New("sqlite: immutable Plan document digest mismatch")
	}
	var content planDocumentContent
	if err := decodeStoredJSON([]byte(r.content.String), &content); err != nil {
		return plan.Document{}, fmt.Errorf("sqlite: decode Plan: %w", err)
	}
	document := plan.Document{Author: content.Author, Steps: plan.StepsOf(planworkflow.Proposal{Steps: content.Steps})}
	if err := document.Validate(); err != nil {
		return plan.Document{}, fmt.Errorf("sqlite: validate Plan: %w", err)
	}
	return document, nil
}

func (p *PlanStore) Save(ctx context.Context, sessionID identity.SessionID, change plan.Replacement) error {
	if err := change.Validate(); err != nil {
		return err
	}
	if err := validateResource("save Session Plan", sessionID); err != nil {
		return err
	}
	return p.db.write(ctx, func(ctx context.Context) error {
		replacement := change.State()
		digest, err := p.storeDocument(ctx, replacement.Document())
		if err != nil {
			return err
		}
		expected := change.ExpectedVersion()
		prior, _ := expected.Revision()
		result, err := p.db.connection(ctx).ExecContext(ctx, `INSERT INTO plan_revisions(session_id,history_id,document,revision,updated_at)
          SELECT id, history_id, ?,?,? FROM sessions
          WHERE id=? AND COALESCE((SELECT MAX(revision) FROM plan_revisions WHERE session_id=sessions.id),0)=?`, digest, replacement.Revision(), replacement.UpdatedAt().UnixNano(), sessionID, prior)
		if err != nil {
			return fmt.Errorf("sqlite: save Plan: %w", err)
		}
		written, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect Plan save: %w", err)
		}
		if written != 1 {
			return fmt.Errorf("sqlite: expected Plan %s: %w", expected, plan.ErrRevisionConflict)
		}
		return nil
	})
}

func (p *PlanStore) storeDocument(ctx context.Context, document plan.Document) (sql.NullString, error) {
	if !document.Authored() {
		return sql.NullString{}, nil
	}
	content, err := encodeStoredJSON(planDocumentContent{Author: document.Author, Steps: plan.ProposalOf(document.Steps).Steps})
	if err != nil {
		return sql.NullString{}, fmt.Errorf("sqlite: encode Plan: %w", err)
	}
	digest := framevalue.Hash(content).String()
	if _, err := p.db.connection(ctx).ExecContext(ctx, `INSERT INTO plan_documents(digest, content) VALUES (?, ?) ON CONFLICT(digest) DO NOTHING`, digest, string(content)); err != nil {
		return sql.NullString{}, fmt.Errorf("sqlite: store immutable Plan: %w", err)
	}
	return sql.NullString{String: digest, Valid: true}, nil
}

// discardUnreferencedPlan removes a Plan's text with the last revision or Run
// boundary that names it.
func discardUnreferencedPlan(table string) string {
	return fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS discard_unreferenced_plan_of_%[1]s
		AFTER DELETE ON %[1]s WHEN OLD.document IS NOT NULL
		BEGIN
			DELETE FROM plan_documents WHERE digest=OLD.document
				AND NOT EXISTS(SELECT 1 FROM plan_revisions WHERE document=OLD.document)
				AND NOT EXISTS(SELECT 1 FROM plan_boundaries WHERE document=OLD.document);
		END`, table)
}

func (p *PlanStore) CaptureBoundary(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) error {
	return p.db.write(ctx, func(ctx context.Context) error {
		if err := validateResource("capture Plan boundary", sessionID); err != nil {
			return err
		}
		if err := validateResource("capture Plan boundary", runID); err != nil {
			return err
		}
		if _, err := p.db.connection(ctx).ExecContext(ctx, `INSERT INTO plan_boundaries(run_id,document)
			VALUES (?,(SELECT document FROM session_plans WHERE session_id=?))`, runID, sessionID); err != nil {
			return fmt.Errorf("sqlite: capture Plan boundary for Run %q: %w", runID, err)
		}
		return nil
	})
}

func (p *PlanStore) Boundary(ctx context.Context, runID identity.RunID) (plan.Document, bool, error) {
	return scopedPair(ctx, p.db.read, func(ctx context.Context) (plan.Document, bool, error) {
		if err := validateResource("read Plan boundary", runID); err != nil {
			return plan.Document{}, false, err
		}
		var stored planDocumentRow
		err := p.db.connection(ctx).QueryRowContext(ctx, `SELECT b.document, doc.content
			FROM plan_boundaries b LEFT JOIN plan_documents doc ON doc.digest = b.document WHERE b.run_id = ?`,
			runID).Scan(&stored.digest, &stored.content)
		if errors.Is(err, sql.ErrNoRows) {
			return plan.Document{}, false, nil
		}
		if err != nil {
			return plan.Document{}, false, fmt.Errorf("sqlite: read Plan boundary for Run %q: %w", runID, err)
		}
		document, err := stored.decode()
		return document, err == nil, err
	})
}

func (p *PlanStore) ListBoundaries(ctx context.Context, sessionID identity.SessionID) ([]sessions.RunPlanBoundary, error) {
	return scopedValue(ctx, p.db.read, func(ctx context.Context) ([]sessions.RunPlanBoundary, error) {
		if err := validateResource("read Plan boundaries", sessionID); err != nil {
			return nil, err
		}
		rows, err := p.db.connection(ctx).QueryContext(ctx, `SELECT b.run_id, b.document, doc.content
			FROM plan_boundaries b JOIN runs r ON r.run_id = b.run_id
			LEFT JOIN plan_documents doc ON doc.digest = b.document
			WHERE r.session_id = ? ORDER BY b.run_id`, sessionID)
		if err != nil {
			return nil, fmt.Errorf("sqlite: read Plan boundaries: %w", err)
		}
		defer rows.Close()
		var boundaries []sessions.RunPlanBoundary
		for rows.Next() {
			var id identity.RunID
			var stored planDocumentRow
			if err := rows.Scan(&id, &stored.digest, &stored.content); err != nil {
				return nil, fmt.Errorf("sqlite: scan Plan boundary: %w", err)
			}
			document, err := stored.decode()
			if err != nil {
				return nil, fmt.Errorf("sqlite: read Plan boundary for Run %q: %w", id, err)
			}
			boundaries = append(boundaries, sessions.RunPlanBoundary{RunID: id, Document: document})
		}
		return boundaries, rows.Err()
	})
}

func (p *PlanStore) RestoreBoundaries(ctx context.Context, boundaries []sessions.RunPlanBoundary) error {
	if len(boundaries) == 0 {
		return nil
	}
	return p.db.write(ctx, func(ctx context.Context) error {
		for _, boundary := range boundaries {
			digest, err := p.storeDocument(ctx, boundary.Document)
			if err != nil {
				return err
			}
			if _, err := p.db.connection(ctx).ExecContext(ctx, `INSERT INTO plan_boundaries(run_id, document) VALUES (?, ?)`,
				boundary.RunID, digest); err != nil {
				return fmt.Errorf("sqlite: store Plan boundary for Run %q: %w", boundary.RunID, err)
			}
		}
		return nil
	})
}
