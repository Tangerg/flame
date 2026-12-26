package workbench

import (
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type PendingRollback struct {
	mutation.Command `json:"command"`
	Request          conversation.RollbackSession `json:"request"`
}

func checkRollback(sessionID string, rollback PendingRollback) error {
	if rollback.Request.SessionID != sessionID {
		return errors.New("rollback belongs to another session")
	}
	return errors.Join(rollback.Command.Validate(), rollback.Request.Validate())
}

func (s *Store) PendingRollback(sessionID string) (PendingRollback, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rollback, sent := s.rollbacks.rows[sessionID]
	return rollback, sent
}

func (s *Store) StageRollback(rollback PendingRollback) error {
	return s.update(func(c *change) error {
		if _, waiting := s.restorations.rows[rollback.Request.SessionID]; waiting {
			return errors.New("open the session again to get back what its last rollback removed")
		}
		return s.rollbacks.stage(c, rollback.Request.SessionID, rollback)
	})
}

// ConfirmRollback keeps what the rollback gave back until the session is opened
// again.
func (s *Store) ConfirmRollback(sessionID string, id mutation.CommandID, restored conversation.RollbackRestoration) error {
	return s.update(func(c *change) error {
		if _, sent := s.rollbacks.retire(c, sessionID, id); !sent {
			return nil
		}
		return s.restorations.put(c, sessionID, restored)
	})
}

func (s *Store) RetireRollback(sessionID string, id mutation.CommandID) error {
	return s.update(func(c *change) error {
		s.rollbacks.retire(c, sessionID, id)
		return nil
	})
}
