package authoring

import "errors"

var (
	ErrEntryNotFound   = errors.New("prompt queue: entry not found")
	ErrMoveUnavailable = errors.New("prompt queue: move unavailable")
)

type QueueEntry struct {
	ID        QueueEntryID
	CommandID CommandID
	SessionID string
	Message   Message
	Options   RunOptions
	Held      bool
}

type QueueSnapshot struct {
	Entries     []QueueEntry
	Dispatching *QueueEntryID
}

// The first entry stays in the outbox until Runtime acknowledges dispatch.
func (s QueueSnapshot) Waiting() []QueueEntry {
	if s.Dispatching != nil && len(s.Entries) > 0 {
		return s.Entries[1:]
	}
	return s.Entries
}

func (s QueueSnapshot) Next() (QueueEntryID, bool) {
	waiting := s.Waiting()
	if len(waiting) == 0 || waiting[0].Held {
		return "", false
	}
	return waiting[0].ID, true
}
