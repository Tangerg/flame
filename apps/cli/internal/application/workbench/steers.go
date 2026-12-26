package workbench

import (
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// PendingSteer is a message that was sent to a working Run.
type PendingSteer struct {
	mutation.Command `json:"command"`
	Target           authoring.SteerTarget `json:"target"`
	Message          authoring.Message     `json:"message"`
	Attachments      []protocol.InputBlock `json:"attachments"`
}

func (p PendingSteer) Request() authoring.SteerRun {
	return authoring.SteerRun{SteerTarget: p.Target, Input: p.Message.Input(p.Attachments)}
}

func checkSteer(sessionID string, steer PendingSteer) error {
	if steer.Target.SessionID != sessionID {
		return errors.New("message belongs to another session")
	}
	return errors.Join(steer.Command.Validate(), steer.Target.Validate(), steer.Message.ValidateForSend(), steer.Message.ValidateInput(steer.Attachments))
}

func (s *Store) PendingSteer(sessionID string) (PendingSteer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	steer, sent := s.steers.rows[sessionID]
	return steer, sent
}

// StageSteer takes over what the user wrote in the session, so its draft ends.
func (s *Store) StageSteer(steer PendingSteer) error {
	return s.update(func(c *change) error {
		s.drafts.remove(c, steer.Target.SessionID)
		return s.steers.stage(c, steer.Target.SessionID, steer)
	})
}

// AcknowledgeSteer ends a message that the Run has got. The history keeps it.
func (s *Store) AcknowledgeSteer(sessionID string, id mutation.CommandID) error {
	return s.update(func(c *change) error {
		if steer, sent := s.steers.retire(c, sessionID, id); sent {
			return s.remember(c, steer.Message)
		}
		return nil
	})
}
