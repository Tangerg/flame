package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"

	scoperun "github.com/Tangerg/scope/agent/run"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
)

var errResultPublicationConflict = errors.New("sqlite: result publication belongs to another Session or content")

func (s *ExecutorCheckpointStore) ExecutionResultCommitted(ctx context.Context, sessionID identity.SessionID, publication runs.ResultPublication) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		var owner identity.SessionID
		var stored string
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT session_id,digest FROM result_publications WHERE publication_id = ?`, publication.ID).Scan(&owner, &stored)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if owner != sessionID || stored != publication.Digest {
			return false, errResultPublicationConflict
		}
		return true, nil
	})
}

func (s *ExecutorCheckpointStore) LoadExecutionTree(ctx context.Context, sessionID identity.SessionID, rootID string) (runs.ExecutionTreeHead, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (runs.ExecutionTreeHead, bool, error) {
		head := runs.ExecutionTreeHead{SessionID: sessionID, RootID: rootID}
		var digest string
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT writer, sequence, commit_id, prepared_requests, prepared_digest FROM execution_trees WHERE session_id = ? AND root_id = ?`, sessionID, rootID).Scan(&head.Writer, &head.Sequence, &head.CommitID, &head.PreparedRequests, &digest)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.ExecutionTreeHead{}, false, nil
		}
		if err != nil {
			return runs.ExecutionTreeHead{}, false, err
		}
		if scoperun.ComputeDigest(head.PreparedRequests).String() != digest {
			return runs.ExecutionTreeHead{}, false, errors.New("sqlite: prepared execution requests differ from their digest")
		}
		return head, true, nil
	})
}

func (s *ExecutorCheckpointStore) ReadExecutionEntries(ctx context.Context, head runs.ExecutionTreeHead, after scoperun.LSN) ([]scoperun.Entry, error) {
	if uint64(after) >= head.Sequence {
		return nil, nil
	}
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]scoperun.Entry, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT c.commit_id, c.batch
            FROM execution_tree_commits c JOIN execution_trees t USING(root_id)
            WHERE t.session_id = ? AND c.root_id = ? AND c.sequence > ? AND c.sequence <= ?
            ORDER BY c.sequence`, head.SessionID, head.RootID, after, head.Sequence)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var entries []scoperun.Entry
		var commit string
		position := after
		for rows.Next() {
			var data []byte
			if err := rows.Scan(&commit, &data); err != nil {
				return nil, err
			}
			if scoperun.ComputeDigest(data).String() != commit {
				return nil, errors.New("sqlite: stored execution batch differs from its commit")
			}
			var batch scoperun.Batch
			if err := json.Unmarshal(data, &batch); err != nil {
				return nil, err
			}
			if batch.Root.String() != head.RootID {
				return nil, scoperun.ErrInvalidLog
			}
			for _, entry := range batch.Entries() {
				if entry.LSN <= after {
					continue
				}
				if entry.LSN != position+1 {
					return nil, scoperun.ErrInvalidLog
				}
				entries = append(entries, entry)
				position = entry.LSN
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if uint64(position) != head.Sequence || commit != head.CommitID {
			return nil, scoperun.ErrInvalidLog
		}
		return entries, nil
	})
}

func (s *ExecutorCheckpointStore) SaveExecutionTree(ctx context.Context, update runs.ExecutionTreeUpdate) error {
	if err := update.Validate(); err != nil {
		return err
	}
	next := update.Head
	return s.db.write(ctx, func(ctx context.Context) error {
		current, found, err := s.LoadExecutionTree(ctx, next.SessionID, next.RootID)
		if err != nil {
			return err
		}
		db := s.db.connection(ctx)
		var recorded bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM execution_tree_commits WHERE root_id = ? AND commit_id = ?)`, next.RootID, next.CommitID).Scan(&recorded); err != nil {
			return err
		}
		replayed, err := update.Admit(current, recorded)
		if err != nil || replayed {
			return err
		}
		digest := scoperun.ComputeDigest(next.PreparedRequests).String()
		if !found {
			_, err = db.ExecContext(ctx, `INSERT INTO execution_trees(root_id,session_id,writer,sequence,commit_id,prepared_requests,prepared_digest) VALUES(?,?,?,?,?,?,?)`, next.RootID, next.SessionID, next.Writer, next.Sequence, next.CommitID, next.PreparedRequests, digest)
		} else {
			_, err = db.ExecContext(ctx, `UPDATE execution_trees SET writer=?, sequence=?, commit_id=?, prepared_requests=?, prepared_digest=? WHERE root_id=? AND session_id=?`, next.Writer, next.Sequence, next.CommitID, next.PreparedRequests, digest, next.RootID, next.SessionID)
		}
		if err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO execution_tree_commits(root_id,sequence,commit_id,batch) VALUES(?,?,?,?)`, next.RootID, next.Sequence, next.CommitID, update.Batch)
		return err
	})
}
