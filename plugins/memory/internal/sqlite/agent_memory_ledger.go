package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
)

func (a *AgentMemoryStore) AppendLedger(ctx context.Context, batch agentmemory.FactBatch) error {
	normalized, err := batch.Normalize()
	if err != nil {
		return err
	}
	if len(normalized.Facts) == 0 {
		return nil
	}
	day := normalized.CapturedAt.Format(time.DateOnly)
	return a.db.RunInTx(ctx, func(ctx context.Context) error {
		for _, fact := range normalized.Facts {
			_, err := a.db.Executor(ctx).ExecContext(ctx,
				`INSERT INTO agent_memory_ledger(
					project, day, session_id, fact, digest, captured_at
				) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(project, digest) DO NOTHING`,
				normalized.Project,
				day,
				normalized.SessionID,
				fact,
				contentDigest(fact),
				normalized.CapturedAt.UnixNano(),
			)
			if err != nil {
				return fmt.Errorf("sqlite: append agent memory ledger: %w", err)
			}
		}
		return nil
	})
}

func (a *AgentMemoryStore) Curation(ctx context.Context, project string, now time.Time) (*coordination.CurationInput, error) {
	var result *coordination.CurationInput
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		input := &coordination.CurationInput{Project: project}
		var updatedAt int64
		err := a.db.Executor(ctx).QueryRowContext(ctx,
			`SELECT watermark, updated_at FROM agent_memory_state WHERE project = ?`, project).
			Scan(&input.State.Watermark, &updatedAt)
		if err == nil {
			input.State.UpdatedAt = time.Unix(0, updatedAt).UTC()
			if err := input.State.Validate(); err != nil {
				return fmt.Errorf("sqlite: decode invalid agent memory state: %w", err)
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("sqlite: load agent memory state: %w", err)
		}
		if err := a.pendingLedger(ctx, input); err != nil {
			return err
		}
		if !input.Due(now) {
			return nil
		}
		if err := a.curationItems(ctx, input); err != nil {
			return err
		}
		result = input
		return nil
	})
	return result, err
}

func (a *AgentMemoryStore) pendingLedger(ctx context.Context, input *coordination.CurationInput) error {
	rows, err := a.db.Executor(ctx).QueryContext(ctx,
		`SELECT seq, day, fact, captured_at
		 FROM agent_memory_ledger
		 WHERE project = ? AND seq > ?
		 ORDER BY seq
		 LIMIT ?`, input.Project, input.State.Watermark, agentmemory.MaxLedgerFoldFacts)
	if err != nil {
		return fmt.Errorf("sqlite: list pending agent memory: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var fact agentmemory.LedgerFact
		var capturedAt int64
		if err := rows.Scan(&fact.Sequence, &fact.Day, &fact.Content, &capturedAt); err != nil {
			return fmt.Errorf("sqlite: scan pending agent memory: %w", err)
		}
		fact.CapturedAt = time.Unix(0, capturedAt).UTC()
		if err := fact.Validate(); err != nil {
			return fmt.Errorf("sqlite: decode invalid agent memory ledger fact %d: %w", fact.Sequence, err)
		}
		if !input.AddFact(fact) {
			break
		}
	}
	return rows.Err()
}

func (a *AgentMemoryStore) Publish(ctx context.Context, publication agentmemory.Publication) (bool, error) {
	state := publication.State()
	var published bool
	err := a.db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := a.db.Executor(ctx).ExecContext(ctx, `
			INSERT INTO agent_memory_state(project, watermark, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(project) DO UPDATE SET watermark = excluded.watermark, updated_at = excluded.updated_at
			WHERE agent_memory_state.watermark = ?`,
			publication.Project(), state.Watermark, state.UpdatedAt.UnixNano(), publication.ExpectedWatermark())
		if err != nil {
			return fmt.Errorf("sqlite: advance agent memory watermark: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect agent memory watermark: %w", err)
		}
		if changed == 0 {
			return nil
		}
		if err := a.publishItems(ctx, publication); err != nil {
			return err
		}
		published = true
		return nil
	})
	return published, err
}
