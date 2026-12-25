package workbench

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	historyName       = "history"
	maxHistoryEntries = 1000
)

func (s *Store) History() []authoring.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	messages := make([]authoring.Message, len(s.history))
	for index, entry := range s.history {
		messages[index] = entry.Clone()
	}
	return messages
}

// LastPrompt is the newest entry of the history that all sessions share.
func (s *Store) LastPrompt() (authoring.Message, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.history) == 0 {
		return authoring.Message{}, false
	}
	return s.history[len(s.history)-1].Clone(), true
}

func (s *Store) MoveDraftToHistory(sessionID string, message authoring.Message) error {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	if err := message.ValidateDraft(); err != nil {
		return fmt.Errorf("move draft to history: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	update.draft = Draft{}
	return s.recordPromptSettlement(update, message)
}

func (s *Store) recordPromptSettlement(update sessionUpdate, message authoring.Message) error {
	if len(s.history) != 0 && s.history[len(s.history)-1].Equal(message) {
		return s.commitSessions([]sessionUpdate{update})
	}
	start := max(0, len(s.history)-maxHistoryEntries+1)
	candidates := append(slices.Clone(s.history[start:]), message.Clone())
	history, record, err := encodePromptHistory(candidates)
	if err != nil {
		return err
	}
	if err := s.commitSessions([]sessionUpdate{update}, record); err != nil {
		return err
	}
	s.history = history
	return nil
}

// The history is bounded by its stored bytes because JSON escaping can make
// even a short prompt occupy much more space than its text.
func encodePromptHistory(candidates []authoring.Message) ([]authoring.Message, RecordChange, error) {
	values := make([]jsontext.Value, 0, len(candidates))
	size := len("[]")
	for index := len(candidates) - 1; index >= 0; index-- {
		value, err := json.Marshal(candidates[index], stateJSONOptions)
		if err != nil {
			return nil, RecordChange{}, fmt.Errorf("encode prompt history entry: %w", err)
		}
		width := len(value)
		if len(values) != 0 {
			width += len(",")
		}
		if size+width > MaxStateRecordBytes {
			break
		}
		values = append(values, value)
		size += width
	}
	if len(values) == 0 {
		return nil, RecordChange{}, fmt.Errorf("prompt exceeds the %d-byte history limit", MaxStateRecordBytes)
	}
	slices.Reverse(values)
	record, err := encodeRecord(historyName, values)
	return slices.Delete(candidates, 0, len(candidates)-len(values)), record, err
}
