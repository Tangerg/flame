package persistence

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s *SessionStores) ReadExport(ctx context.Context, id identity.SessionID, history string) (out sessions.ExportSnapshot, err error) {
	err = s.readSnapshot(ctx, func(ctx context.Context) error {
		info, err := s.readInfo(ctx, id)
		if err != nil {
			return err
		}
		if info.HistoryID != history {
			return sessions.ErrHistoryChanged
		}
		if info.Maintenance != nil || info.ActiveRoot != nil {
			return run.ErrSessionBusy
		}
		out.Info = info
		if out.Messages, err = s.history.Read(ctx, id); err != nil {
			return err
		}
		if out.Runs, err = s.runs.History(ctx, id); err != nil {
			return err
		}
		if out.ToolResults, err = s.toolResults.List(ctx, id); err != nil {
			return err
		}
		if out.UnappliedInputs, err = s.listInputs(ctx, unappliedInputSelect, id); err != nil {
			return err
		}
		filter := sessions.ItemFilter{SessionID: id, HistoryID: history, IncludeChildren: true, Order: transcript.OldestFirst}
		_, err = s.transcript.walkItems(ctx, storedTranscriptColumns+", NULL", filter, sessions.ItemPosition{}, sessions.UnlimitedItems, func(row sessions.ItemRecord) (sessions.ItemStep, error) {
			out.Items = append(out.Items, row)
			return sessions.TakeItem, nil
		})
		return err
	})
	return out, err
}

func (s *SessionStores) checkRestoreBasis(ctx context.Context, id identity.SessionID, expected sessions.HistoryBasis) error {
	info, err := s.readInfo(ctx, id)
	if errors.Is(err, session.ErrNotFound) {
		if expected.HistoryID == "" {
			return nil
		}
		return sessions.ErrRestoreChanged
	}
	if err != nil {
		return err
	}
	current, err := info.RemovableBasis()
	if err != nil {
		return err
	}
	if current != expected {
		return sessions.ErrRestoreChanged
	}
	return nil
}

func (s *SessionStores) CheckIdentities(ctx context.Context, h sessions.HistorySnapshot) error {
	return s.readSnapshot(ctx, func(ctx context.Context) error {
		conn := s.db.connection(ctx)
		check := func(query string, id string, conflict error) error {
			var found bool
			if err := conn.QueryRowContext(ctx, query, id, h.Session.ID()).Scan(&found); err != nil {
				return err
			}
			if found {
				return conflict
			}
			return nil
		}
		for _, r := range h.Runs {
			if err := check("SELECT EXISTS(SELECT 1 FROM runs WHERE run_id=?1 AND session_id<>?2)", r.ID().String(), run.ErrIdentityConflict); err != nil {
				return err
			}
		}
		const item = `SELECT EXISTS(SELECT 1 FROM history_items WHERE item_id=?1 AND session_id<>?2
   UNION ALL SELECT 1 FROM session_inputs WHERE item_id=?1 AND session_id<>?2)`
		for _, row := range h.Items {
			if err := check(item, row.ID().String(), transcript.ErrIdentityConflict); err != nil {
				return err
			}
		}
		for _, input := range h.Inputs {
			if input.AppliedAt.IsZero() {
				if err := check(item, input.ItemID.String(), transcript.ErrIdentityConflict); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
