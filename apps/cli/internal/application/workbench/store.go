// Package workbench keeps what one terminal must not lose: what the user wrote
// and has not sent, and the commands whose end decides what becomes of it.
package workbench

import (
	"errors"
	"sync"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Store belongs to one terminal. Whatever an operation changes is stored
// together or not at all.
type Store struct {
	// Writers serialize through commit. Readers continue to see the previous
	// snapshot during I/O and share the lock only with publication.
	writer  sync.Mutex
	mu      sync.Mutex
	storage Storage
	closed  bool

	drafts       table[Draft]
	queues       table[[]authoring.Prompt]
	starts       outbox[PendingStart]
	steers       table[[]Steer]
	answers      outbox[PendingAnswers]
	rollbacks    outbox[PendingRollback]
	restorations table[conversation.RollbackRestoration]
	history      sequence[authoring.Message]
	stashes      sequence[stashedDraft]
	workspaces   table[workspaceVisit]

	// claims are the waiting prompts that this process works on.
	claims map[authoring.PromptID]promptClaim
}

func newStore(storage Storage) *Store {
	return &Store{
		storage:   storage,
		drafts:    newTable("drafts", checkDraft),
		queues:    newTable("queues", checkQueue),
		starts:    outbox[PendingStart]{newTable("starts", checkStart), "start"},
		steers:    newTable("steers", checkSteers),
		answers:   outbox[PendingAnswers]{newTable("answers", checkAnswers), "set of answers"},
		rollbacks: outbox[PendingRollback]{newTable("rollbacks", checkRollback), "session rollback"},
		restorations: newTable("restorations", func(sessionID string, restored conversation.RollbackRestoration) error {
			return errors.Join(protocol.ValidateSessionID(sessionID), restored.Validate())
		}),
		history:    sequence[authoring.Message]{table: newTable("history", func(_ string, prompt authoring.Message) error { return prompt.ValidateDraft() })},
		stashes:    sequence[stashedDraft]{table: newTable("stashes", checkStash)},
		workspaces: newTable("workspaces", checkVisit),
		claims:     make(map[authoring.PromptID]promptClaim),
	}
}

func (s *Store) tables() []storedTable {
	return []storedTable{
		&s.drafts, &s.queues, &s.starts, &s.steers, &s.answers, &s.rollbacks, &s.restorations, &s.history, &s.stashes, &s.workspaces,
	}
}

// Tables are the documents that a Storage has to keep.
func Tables() []Table {
	var definitions []Table
	for _, each := range newStore(nil).tables() {
		definitions = append(definitions, each.definition())
	}
	return definitions
}

// Open owns the storage, also when it fails.
func Open(storage Storage) (*Store, error) {
	store := newStore(storage)
	for _, each := range store.tables() {
		if err := each.load(storage); err != nil {
			return nil, errors.Join(err, storage.Close())
		}
	}
	return store, nil
}

func (s *Store) Close() error {
	s.writer.Lock()
	defer s.writer.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.storage.Close()
}

func (s *Store) update(edit func(*change) error) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	if s.closed {
		return errors.New("workbench is closed")
	}
	var next change
	if err := edit(&next); err != nil {
		return err
	}
	if len(next.rows) != 0 {
		if err := s.storage.Commit(next.rows...); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, publish := range next.published {
		publish()
	}
	return nil
}

func (s *Store) read[T any](get func() T) T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return get()
}

// ForgetSession removes everything about a session that is gone.
func (s *Store) ForgetSession(sessionID string) error {
	return s.update(func(c *change) error {
		s.forget(c, sessionID)
		return nil
	})
}

func (s *Store) forget(c *change, sessionID string) {
	s.drafts.remove(c, sessionID)
	s.queues.remove(c, sessionID)
	s.starts.remove(c, sessionID)
	s.steers.remove(c, sessionID)
	s.answers.remove(c, sessionID)
	s.rollbacks.remove(c, sessionID)
	s.restorations.remove(c, sessionID)
}
