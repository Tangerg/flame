package workbench

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// PendingSteer is a message that was sent to a working Run.
type PendingSteer struct {
	mutation.Command `json:"command"`
	Target           authoring.SteerTarget `json:"target"`
	Message          authoring.Message     `json:"message"`
	Uploaded         []protocol.InputBlock `json:"uploaded,omitempty"`
}

func (p PendingSteer) Request() authoring.SteerRun {
	return authoring.SteerRun{SteerTarget: p.Target, Input: p.Message.Input(p.Uploaded)}
}

func (s PendingSteer) Key() protocol.SessionKey {
	return protocol.SessionKey{SessionID: s.Target.SessionID, HistoryID: s.Target.HistoryID}
}

// Steer stays with its author until the Run reads it or returns it.
// The command receipt identifies the user Item. Only the Runtime knows
// whether the Run has read that Item.
type Steer struct {
	PendingSteer `json:"request"`
	UserItemID   string `json:"userItemId,omitempty"`
}

func checkSteers(sessionID string, steers []Steer) error {
	if len(steers) == 0 {
		return errors.New("no steering instructions")
	}
	seen := make(map[mutation.CommandID]bool)
	for i, steer := range steers {
		if steer.Target.SessionID != sessionID {
			return errors.New("message belongs to another session")
		}
		if seen[steer.ID] {
			return errors.New("repeated steering command")
		}
		seen[steer.ID] = true
		if steer.UserItemID != "" || i != len(steers)-1 {
			if err := protocol.ValidateItemID(steer.UserItemID); err != nil {
				return err
			}
		}
		if err := errors.Join(steer.Command.Validate(), steer.Target.Validate(), steer.Message.ValidateForSend(), steer.Message.ValidateInput(steer.Uploaded)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Steers(sessionID string) []Steer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.steers.rows[sessionID])
}

// Only the last instruction can still be waiting for a command receipt.
func pendingSteer(steers []Steer) (PendingSteer, bool) {
	if n := len(steers); n > 0 && steers[n-1].UserItemID == "" {
		return steers[n-1].PendingSteer, true
	}
	return PendingSteer{}, false
}

func (s *Store) PendingSteer(sessionID string) (PendingSteer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return pendingSteer(s.steers.rows[sessionID])
}

// StageSteer takes over what the user wrote in the session, so its draft ends.
func (s *Store) StageSteer(steer PendingSteer) error {
	return s.update(func(c *change) error {
		id := steer.Target.SessionID
		steers := s.steers.rows[id]
		if _, pending := pendingSteer(steers); pending {
			return errors.New("another message to the run is already pending")
		}
		s.drafts.remove(c, id)
		return s.steers.put(c, id, append(slices.Clone(steers), Steer{PendingSteer: steer}))
	})
}

// AcknowledgeSteer records an accepted instruction in history. A retired
// Run has no Item left to follow.
func (s *Store) AcknowledgeSteer(sessionID string, id mutation.CommandID, userItemID string) error {
	return s.update(func(c *change) error {
		steers := s.steers.rows[sessionID]
		pending, found := pendingSteer(steers)
		if !found || pending.ID != id {
			return nil
		}
		if err := s.remember(c, pending.Message); err != nil {
			return err
		}
		if userItemID == "" {
			return s.putSteers(c, sessionID, steers[:len(steers)-1])
		}
		next := slices.Clone(steers)
		next[len(next)-1].UserItemID = userItemID
		return s.putSteers(c, sessionID, next)
	})
}

func (s *Store) putSteers(c *change, sessionID string, steers []Steer) error {
	if len(steers) == 0 {
		s.steers.remove(c, sessionID)
		return nil
	}
	return s.steers.put(c, sessionID, steers)
}

func (s *Store) removeSteers(c *change, sessionID string, finished []Steer) error {
	steers := s.steers.rows[sessionID]
	remaining := slices.DeleteFunc(slices.Clone(steers), func(steer Steer) bool {
		return slices.ContainsFunc(finished, func(item Steer) bool { return item.ID == steer.ID })
	})
	if len(steers)-len(remaining) != len(finished) {
		return errors.New("the steering instructions have changed")
	}
	return s.putSteers(c, sessionID, remaining)
}

// FinishSteers retires read instructions or returns unanswered ones to
// the draft in the same commit.
func (s *Store) FinishSteers(sessionID string, finished []Steer, draft *authoring.Message) error {
	return s.update(func(c *change) error {
		if err := s.removeSteers(c, sessionID, finished); err != nil {
			return err
		}
		if pending, ok := pendingSteer(finished); ok {
			if err := s.remember(c, pending.Message); err != nil {
				return err
			}
		}
		if draft != nil {
			return s.saveDraft(c, sessionID, Draft{Message: *draft})
		}
		return nil
	})
}
