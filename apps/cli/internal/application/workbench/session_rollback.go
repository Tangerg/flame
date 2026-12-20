package workbench

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type PendingSessionRollback struct {
	CommandID   authoring.CommandID               `json:"commandId"`
	SessionID   string                            `json:"sessionId"`
	ToRunID     string                            `json:"toRunId,omitzero"`
	Scope       protocol.RollbackScope            `json:"scope"`
	Preview     protocol.Preview                  `json:"preview"`
	Removed     int                               `json:"removed"`
	StagedAt    time.Time                         `json:"stagedAt"`
	Replay      authoring.ReplayGuard             `json:"replay"`
	Restoration *conversation.RollbackRestoration `json:"restoration,omitzero"`
}

func (p PendingSessionRollback) Validate() error {
	request := p.Request()
	if err := request.Validate(); err != nil {
		return err
	}
	if request.CommandID == "" {
		return errors.New("session rollback command id is empty")
	}
	if p.StagedAt.IsZero() {
		return errors.New("session rollback staging time is empty")
	}
	if err := p.Replay.Validate(); err != nil {
		return err
	}
	if !p.Replay.Protected() || !p.Replay.Until().After(p.StagedAt) {
		return errors.New("session rollback replay guarantee is incomplete")
	}
	if p.Restoration != nil {
		return p.Restoration.ValidateFor(request.RollbackTarget)
	}
	return nil
}

func (p PendingSessionRollback) Request() conversation.RollbackSession {
	return conversation.RollbackSession{
		RollbackTarget: conversation.RollbackTarget{SessionID: p.SessionID, ToRunID: p.ToRunID, Scope: p.Scope},
		CommandID:      p.CommandID,
		Preview:        p.Preview, Removed: p.Removed,
	}
}

func (p PendingSessionRollback) clone() PendingSessionRollback {
	if p.Restoration != nil {
		p.Restoration = new(*p.Restoration)
		p.Restoration.Opening = p.Restoration.Opening.Clone()
	}
	return p
}

func pendingSessionRollbackEqual(left, right PendingSessionRollback) bool {
	return left.Restoration == nil && right.Restoration == nil &&
		left.Request() == right.Request() && left.StagedAt.Equal(right.StagedAt) && left.Replay == right.Replay
}

type SessionRollbackRecovery struct {
	DroppedCount int
	Attachments  int
	Merged       bool
}

func (s *Store) PendingSessionRollback(sessionID string) (PendingSessionRollback, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := s.sessions[sessionID].rollback
	if pending == nil {
		return PendingSessionRollback{}, false
	}
	return pending.clone(), true
}

func (s *Store) StageSessionRollback(pending PendingSessionRollback) error {
	if err := pending.Validate(); err != nil {
		return err
	}
	if pending.Restoration != nil {
		return errors.New("a new session rollback already carries a restoration")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(pending.SessionID)
	if current := update.rollback; current != nil {
		if pendingSessionRollbackEqual(*current, pending) {
			return nil
		}
		return errors.New("another session rollback is already pending")
	}
	update.rollback = &pending
	return s.commitSessions([]sessionUpdate{update})
}

func (s *Store) ConfirmSessionRollback(sessionID string, commandID authoring.CommandID, restoration conversation.RollbackRestoration) error {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	pending := update.rollback
	if pending == nil || pending.CommandID != commandID {
		return errors.New("session rollback journal does not match the confirmed command")
	}
	if pending.Restoration != nil {
		if pending.Restoration.DraftID != restoration.DraftID || pending.Restoration.DroppedCount != restoration.DroppedCount || !pending.Restoration.Opening.Equal(restoration.Opening) {
			return errors.New("session rollback already carries another restoration")
		}
		return nil
	}
	confirmed := *pending
	restoration.Opening = restoration.Opening.Clone()
	confirmed.Restoration = &restoration
	if err := confirmed.Validate(); err != nil {
		return err
	}
	update.rollback = &confirmed
	return s.commitSessions([]sessionUpdate{update})
}

func (s *Store) RejectSessionRollback(sessionID string, commandID authoring.CommandID) error {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	pending := update.rollback
	if pending == nil {
		return nil
	}
	if pending.Restoration != nil || pending.CommandID != commandID {
		return errors.New("session rollback journal does not match the rejected command")
	}
	update.rollback = nil
	return s.commitSessions([]sessionUpdate{update})
}
