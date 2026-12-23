package persistence

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/operation"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

const (
	idempotencyPendingResponse     = "pending_response"
	idempotencyResponse            = "response"
	idempotencyRunAcceptance       = "run_acceptance"
	idempotencyPlugin              = "plugin"
	idempotencyExpired             = "expired"
	idempotencyCancellationRefusal = "cancellation_refusal"
)

type idempotencyStore struct {
	operation.CommandChanges
	db            *database
	earlierExpiry chan struct{}
	identity      operation.StoreIdentity
	actionKey     [32]byte
}

func (i *idempotencyStore) ActionKey() [32]byte { return i.actionKey }

func (i *idempotencyStore) StoreIdentity() operation.StoreIdentity { return i.identity }

func openIdempotencyStore(ctx context.Context, db *database) (*idempotencyStore, error) {
	return scopedValue(ctx, db.read, func(ctx context.Context) (*idempotencyStore, error) {
		var store operation.StoreIdentity
		var key []byte
		if err := db.connection(ctx).QueryRowContext(ctx, `SELECT store_id, generation, action_key FROM runtime_identity WHERE id = 1`).Scan(&store.ID, &store.Generation, &key); err != nil {
			return nil, fmt.Errorf("sqlite: read store identity: %w", err)
		}
		if err := store.Validate(); err != nil {
			return nil, fmt.Errorf("sqlite: invalid store identity: %w", err)
		}
		if len(key) != 32 {
			return nil, errors.New("sqlite: invalid action signing key")
		}
		return &idempotencyStore{db: db, identity: store, actionKey: [32]byte(key), earlierExpiry: make(chan struct{}, 1)}, nil
	})
}

func (i *idempotencyStore) Transact(ctx context.Context, write func(context.Context) error) error {
	return i.db.write(ctx, write)
}

var expiringRecordKinds = []any{idempotencyResponse, idempotencyCancellationRefusal}

func expiredRecord(kind string, expiry sql.NullInt64) bool {
	return kind == idempotencyExpired || (expiry.Valid && slices.Contains(expiringRecordKinds, any(kind)) && expiry.Int64 <= time.Now().UnixMilli())
}

func (i *idempotencyStore) Lookup(ctx context.Context, key, fingerprint string) (operation.ReplayRecord, bool, error) {
	return scopedPair(ctx, i.db.read, func(ctx context.Context) (operation.ReplayRecord, bool, error) {
		row := i.db.connection(ctx).QueryRowContext(ctx, `SELECT kind, fingerprint, payload, expires_at FROM idempotency_records WHERE key = ?`, key)
		return readReplayRecord(row, key, fingerprint)
	})
}

func (i *idempotencyStore) PendingExternal(ctx context.Context) ([]operation.ReplayRecord, error) {
	return scopedValue(ctx, i.db.read, func(tx context.Context) ([]operation.ReplayRecord, error) {
		rows, err := i.db.connection(tx).QueryContext(tx, `SELECT key,fingerprint,payload FROM idempotency_records WHERE settlement_owner=? AND kind=? ORDER BY decided_at,key`, operation.PlanSettlement, idempotencyPendingResponse)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var pending []operation.ReplayRecord
		for rows.Next() {
			var record operation.ReplayRecord
			if err := rows.Scan(&record.Key, &record.Fingerprint, &record.Settlement); err != nil {
				return nil, err
			}
			pending = append(pending, record)
		}
		return pending, rows.Err()
	})
}

func readReplayRecord(row *framesqlite.Row, key, fingerprint string) (operation.ReplayRecord, bool, error) {
	record := operation.ReplayRecord{Key: key}
	var kind string
	var payload []byte
	var expiry sql.NullInt64
	err := row.Scan(&kind, &record.Fingerprint, &payload, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return operation.ReplayRecord{}, false, nil
	}
	if err != nil {
		return operation.ReplayRecord{}, false, err
	}
	if expiredRecord(kind, expiry) || kind == idempotencyPlugin || record.Fingerprint != fingerprint {
		return operation.ReplayRecord{}, false, frame.ErrConflict
	}
	switch kind {
	case idempotencyResponse:
		record.Payload = payload
	case idempotencyPendingResponse:
		record.Settlement = payload
	case idempotencyCancellationRefusal:
		record.Refusal = cancellationRefusal(payload).cause()
	case idempotencyRunAcceptance:
	default:
		return operation.ReplayRecord{}, false, fmt.Errorf("sqlite: unknown idempotency record kind %q", kind)
	}
	return record, true, nil
}

// The pool runs at MaxOpenConns(1), so opening an independent transaction while a
// caller's transaction is live would deadlock. A pending reservation never expires
// on wall time: releasing it could re-execute a mutation that committed before a
// crash.
func (i *idempotencyStore) Claim(ctx context.Context, claim operation.ReplayClaim, settlement operation.SettlementOwner) (record operation.ReplayRecord, claimed bool, err error) {
	if claim.Key == "" || claim.Fingerprint == "" {
		return operation.ReplayRecord{}, false, errors.New("sqlite: an idempotency claim requires its key and fingerprint")
	}
	now := time.Now().UTC()
	err = i.db.write(ctx, func(ctx context.Context) error {
		db := i.db.connection(ctx)
		// A delayed copy must never turn into a second write after its reply expires.
		if _, execContextErr := db.ExecContext(ctx, `UPDATE idempotency_records
			SET kind = ?, fingerprint = '', method = '', request_id = '', decided_at = 0, payload = NULL, expires_at = NULL
			WHERE kind IN (`+placeholders(len(expiringRecordKinds))+`) AND expires_at <= ?`,
			slices.Concat([]any{idempotencyExpired}, expiringRecordKinds, []any{now.UnixMilli()})...); execContextErr != nil {
			return fmt.Errorf("sqlite: prune idempotency records: %w", execContextErr)
		}
		kind, payload, owner := idempotencyPendingResponse, []byte{}, claim.RunID
		refusal, err := i.refuseLateCancellation(ctx, claim.RunID)
		if err != nil {
			return err
		}
		if refusal != "" {
			kind, payload, owner = idempotencyCancellationRefusal, []byte(refusal), identity.RunID{}
		}
		origin := operation.OriginatingCommand(ctx)
		res, execContextErr := db.ExecContext(ctx, `INSERT INTO idempotency_records(
				key, kind, fingerprint, payload, expires_at, material_run_id, method, request_id, decided_at,settlement_owner
			) VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?,?)
			ON CONFLICT(key) DO NOTHING`, claim.Key, kind, claim.Fingerprint, payload,
			now.Add(operation.ReplayRetention).UnixMilli(), owner, origin.Method, origin.RequestID, now.UnixMilli(), settlement)
		if execContextErr != nil {
			return fmt.Errorf("sqlite: insert idempotency claim: %w", execContextErr)
		}
		changed, execContextErr := res.RowsAffected()
		if execContextErr != nil {
			return fmt.Errorf("sqlite: inspect idempotency claim: %w", execContextErr)
		}
		if changed != 0 && kind == idempotencyPendingResponse {
			record, claimed = operation.ReplayRecord{Key: claim.Key, Fingerprint: claim.Fingerprint}, true
			return nil
		}
		row := db.QueryRowContext(ctx, `SELECT kind, fingerprint, payload, expires_at FROM idempotency_records WHERE key = ?`, claim.Key)
		stored, found, err := readReplayRecord(row, claim.Key, claim.Fingerprint)
		if err != nil {
			return fmt.Errorf("sqlite: read idempotency claim: %w", err)
		}
		if !found {
			return operation.ErrClaimLost
		}
		record, claimed = stored, false
		return nil
	})
	if err != nil {
		return operation.ReplayRecord{}, false, err
	}
	return record, claimed, nil
}

func (i *idempotencyStore) StageSettlement(ctx context.Context, record operation.ReplayRecord) error {
	if len(record.Settlement) == 0 || len(record.Payload) != 0 {
		return errors.New("sqlite: a staged settlement requires its unfinished work")
	}
	return i.db.write(ctx, func(ctx context.Context) error {
		result, err := i.db.connection(ctx).ExecContext(ctx, `UPDATE idempotency_records
		  SET payload = ? WHERE key = ? AND fingerprint = ? AND kind = ? AND length(payload) = 0`,
			record.Settlement, record.Key, record.Fingerprint, idempotencyPendingResponse)
		if err != nil {
			return fmt.Errorf("sqlite: stage idempotency settlement: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect idempotency settlement: %w", err)
		}
		if changed != 1 {
			return operation.ErrClaimLost
		}
		return nil
	})
}

func (i *idempotencyStore) Complete(ctx context.Context, record operation.ReplayRecord) (operation.ReplayRecord, error) {
	if len(record.Payload) == 0 || record.Refusal != nil {
		return operation.ReplayRecord{}, errors.New("sqlite: an idempotency completion requires its encoded outcome")
	}
	var settled operation.ReplayRecord
	err := i.db.write(ctx, func(ctx context.Context) error {
		now := time.Now().UTC()
		expected := record.Settlement
		if expected == nil {
			expected = []byte{}
		}
		res, err := i.db.connection(ctx).ExecContext(ctx, `UPDATE idempotency_records
		 SET kind = ?, payload = ?, decided_at = CASE WHEN settlement_owner = 'local' THEN ? ELSE decided_at END, expires_at = ?, material_run_id = NULL
		 WHERE key = ? AND fingerprint = ? AND kind = ? AND payload = ?`,
			idempotencyResponse, record.Payload, now.UnixMilli(), now.Add(operation.ReplayRetention).UnixMilli(),
			record.Key, record.Fingerprint, idempotencyPendingResponse, expected)
		if err != nil {
			return fmt.Errorf("sqlite: complete idempotency claim: %w", err)
		}
		changed, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect idempotency completion: %w", err)
		}
		if changed != 0 {
			settled = operation.ReplayRecord{Key: record.Key, Fingerprint: record.Fingerprint, Payload: record.Payload}
			return nil
		}
		row := i.db.connection(ctx).QueryRowContext(ctx, `SELECT kind, fingerprint, payload, expires_at FROM idempotency_records
			WHERE key = ? AND kind IN (`+placeholders(len(expiringRecordKinds))+`) AND expires_at > ?`,
			slices.Concat([]any{record.Key}, expiringRecordKinds, []any{now.UnixMilli()})...)
		prior, found, err := readReplayRecord(row, record.Key, record.Fingerprint)
		if err != nil {
			return fmt.Errorf("sqlite: inspect completed idempotency claim: %w", err)
		}
		if !found {
			return operation.ErrClaimLost
		}
		if prior.Refusal != nil && len(record.Settlement) != 0 ||
			prior.Refusal == nil && !bytes.Equal(prior.Payload, record.Payload) {
			return operation.ErrOutcomeConflict
		}
		settled = prior
		return nil
	})
	if err != nil {
		return operation.ReplayRecord{}, err
	}
	return settled, nil
}
