package workbench

import (
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (s *Store) PendingResume(sessionID string) (PendingResume, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := s.sessions[sessionID].resume
	if pending == nil {
		return PendingResume{}, false
	}
	return pending.clone(), true
}

func (s *Store) StagePendingResume(sessionID string, pending PendingResume) error {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	if err := pending.validate(); err != nil {
		return err
	}
	pending = pending.clone()
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	if current := update.resume; current != nil {
		if current.CommandID == pending.CommandID {
			if !current.equal(pending) {
				return errors.New("pending resume command identity already owns another decision")
			}
			return nil
		}
		return errors.New("another resume command is already pending")
	}
	update.resume = &pending
	return s.commitSessions([]sessionUpdate{update})
}

func (s *Store) RetirePendingResume(sessionID string, commandID authoring.CommandID) error {
	if err := commandID.Validate(); err != nil {
		return err
	}
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	if update.resume == nil || update.resume.CommandID != commandID {
		return errors.New("pending resume command identity changed")
	}
	update.resume = nil
	return s.commitSessions([]sessionUpdate{update})
}
