package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (i *idempotencyStore) InspectCommand(ctx context.Context, key string) (operation.CommandEvidence, bool, error) {
	return scopedPair(ctx, i.db.read, func(ctx context.Context) (operation.CommandEvidence, bool, error) {
		var result operation.CommandEvidence
		var kind, pluginID string
		var decided, accepted int64
		var expiry, retired sql.NullInt64
		var payload []byte
		err := i.db.connection(ctx).QueryRowContext(ctx, `SELECT c.kind,c.settlement_owner <> 'local',c.fingerprint,c.method,c.request_id,c.decided_at,c.expires_at,c.payload,
            COALESCE(c.operation,''),COALESCE(c.run_id,''),COALESCE(c.session_id,''),COALESCE(c.user_item_id,''),
            COALESCE(c.segment_id,''),c.material_run_id IS NULL,COALESCE(c.plugin_id,''),p.retired_at,
            COALESCE(c.admitted_history_id,''),COALESCE(i.seq,0),COALESCE(i.accepted_at,0)
            FROM idempotency_records c LEFT JOIN plugin_commands p ON c.plugin_id=p.id
            LEFT JOIN session_inputs i ON i.item_id=c.user_item_id AND i.run_id=c.material_run_id WHERE c.key=?`, key).Scan(
			&kind, &result.External, &result.Fingerprint, &result.Method, &result.RequestID, &decided, &expiry, &payload, &result.RunOperation, &result.RunID, &result.SessionID, &result.UserItemID,
			&result.SegmentID, &result.Removed, &pluginID, &retired, &result.HistoryID, &result.InputSequence, &accepted)
		if errors.Is(err, sql.ErrNoRows) {
			return result, false, nil
		}
		if err != nil {
			return result, false, err
		}
		if expiredRecord(kind, expiry) {
			return operation.CommandEvidence{Expired: true}, true, nil
		}
		result.DecidedAt = time.UnixMilli(decided).UTC()
		if result.InputSequence > 0 {
			result.InputAcceptedAt = time.Unix(0, accepted).UTC()
		}
		if retired.Valid {
			result.RetiredAt = time.UnixMilli(retired.Int64).UTC()
		}
		if expiry.Valid && kind != idempotencyPendingResponse {
			result.LookupUntil = time.UnixMilli(expiry.Int64).UTC()
		}
		switch kind {
		case idempotencyRunAcceptance:
			if result.Removed {
				break
			}
			switch runs.CommandOperation(result.RunOperation) {
			case runs.CommandResumeOpening:
				result.Answered, err = newTranscriptStore(i.db).listMatching(ctx, `h.session_id=? AND (h.payload ->> '$.decision.segmentId')=?`, result.SessionID, result.SegmentID)
			case runs.CommandCancellation:
				result.CancelTarget, err = i.cancelTarget(ctx, result.RunID)
			}
			if err != nil {
				return result, false, err
			}
		case idempotencyPlugin:
			// The original binding is the authority for both delivery and
			// observation. Never infer a source from today's installation.
			command, found, err := i.db.readPluginCommand(ctx, pluginID)
			if err != nil {
				return result, false, err
			}
			if !found {
				return result, false, errors.New("sqlite: plugin command has no binding record")
			}
			result.Plugin = command
		case idempotencyResponse:
			result.Payload = payload
		}
		return result, true, nil
	})
}

func (i *idempotencyStore) cancelTarget(ctx context.Context, id string) (rundomain.Run, error) {
	runID, err := identity.ParseRun(id)
	if err != nil {
		return rundomain.Run{}, err
	}
	target, found, err := newRunStore(i.db).Run(ctx, runID)
	if err == nil && !found {
		err = fmt.Errorf("sqlite: cancellation names missing Run %q", runID)
	}
	return target, err
}
