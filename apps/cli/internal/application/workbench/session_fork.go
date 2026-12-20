package workbench

import (
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const pendingForkRecordPrefix = "session-fork/"

type PendingSessionFork struct {
	Preview   protocol.Preview         `json:"preview"`
	Request   conversation.ForkSession `json:"request"`
	CommandID authoring.CommandID      `json:"commandId"`
	Replay    authoring.ReplayGuard    `json:"replay"`
}

func (p PendingSessionFork) validate() error {
	if err := p.Request.Validate(); err != nil {
		return err
	}
	if err := p.CommandID.Validate(); err != nil {
		return err
	}
	if err := protocol.ValidateWireTree(p.Preview); err != nil {
		return err
	}
	return p.Replay.Validate()
}

func (p PendingSessionFork) recordKey() (string, error) {
	input, err := json.Marshal(p.Request)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%x", pendingForkRecordPrefix, sha256.Sum256(input)), nil
}

func (s *Store) ReserveSessionFork(proposed PendingSessionFork) (PendingSessionFork, error) {
	if err := proposed.validate(); err != nil {
		return PendingSessionFork{}, err
	}
	key, err := proposed.recordKey()
	if err != nil {
		return PendingSessionFork{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, found, err := s.loadPendingFork(key, proposed.Request)
	if err != nil || found {
		return current, err
	}
	record, err := encodeRecord(key, proposed)
	if err != nil {
		return PendingSessionFork{}, err
	}
	if err := s.commit(record); err != nil {
		return PendingSessionFork{}, err
	}
	return proposed, nil
}

func (s *Store) SettleSessionFork(pending PendingSessionFork) error {
	key, err := pending.recordKey()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var current PendingSessionFork
	if err := s.load(key, &current); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if current.CommandID != pending.CommandID {
		return errors.New("session fork acknowledgement does not match the retained command")
	}
	return s.commit(RecordChange{Key: key})
}

func (s *Store) PendingSessionFork(request conversation.ForkSession) (PendingSessionFork, bool, error) {
	key, err := (PendingSessionFork{Request: request}).recordKey()
	if err != nil {
		return PendingSessionFork{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadPendingFork(key, request)
}
func (s *Store) loadPendingFork(key string, request conversation.ForkSession) (PendingSessionFork, bool, error) {
	var current PendingSessionFork
	if err := s.load(key, &current); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return current, false, nil
		}
		return current, false, err
	}
	if current.Request != request {
		return current, false, errors.New("session fork record does not match the requested input")
	}
	return current, true, current.validate()
}
