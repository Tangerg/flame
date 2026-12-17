package workbench

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var ErrUnavailable = errors.New("CLI workbench is unavailable")

const (
	maxStashes           = 100
	maxRecentWorkspaces  = 50
	stashIDEntropyBytes  = 8
	workspacesName       = "workspaces"
	stashesName          = "stashes"
	sessionDeletionsName = "session-deletions"
)

type Stash struct {
	ID        string            `json:"id"`
	CreatedAt time.Time         `json:"createdAt"`
	Message   authoring.Message `json:"message"`
	Selection *DraftSelection   `json:"selection,omitzero"`
}

type Draft struct {
	authoring.Message
	Selection *DraftSelection `json:"selection,omitzero"`
}

func (d Draft) Clone() Draft {
	d.Message = d.Message.Clone()
	if d.Selection != nil {
		d.Selection = new(*d.Selection)
	}
	return d
}

func (d Draft) Equal(other Draft) bool {
	if !d.Message.Equal(other.Message) {
		return false
	}
	if d.Selection == nil || other.Selection == nil {
		return d.Selection == other.Selection
	}
	return *d.Selection == *other.Selection
}

func (d Draft) Validate() error {
	if p := d.Selection; p != nil && min(p.Anchor.Line, p.Anchor.Byte, p.Cursor.Line, p.Cursor.Byte) < 0 {
		return errors.New("negative draft selection position")
	}
	return d.Message.ValidateDraft()
}

func (s Stash) Draft() Draft {
	return Draft{Message: s.Message, Selection: s.Selection}
}

// Draft positions address the editor text, including inline file labels.
// Equal endpoints describe a caret. A draft without a position opens at the end.
type DraftSelection struct {
	Anchor DraftPoint `json:"anchor"`
	Cursor DraftPoint `json:"cursor"`
	// A soft wrap can share one byte offset between a row end and the next row start.
	PreferRowEnd bool `json:"preferRowEnd,omitzero"`
}

type DraftPoint struct {
	Line int `json:"line"`
	Byte int `json:"byte"`
}

func (s Stash) Validate() error {
	identity, err := hex.DecodeString(s.ID)
	if err != nil || len(identity) != stashIDEntropyBytes || hex.EncodeToString(identity) != s.ID {
		return errors.New("stash identity is not canonical")
	}
	if s.CreatedAt.IsZero() {
		return errors.New("stash creation time is empty")
	}
	if err := s.Draft().Validate(); err != nil {
		return fmt.Errorf("stash prompt: %w", err)
	}
	return nil
}

type Workspace struct {
	Path       string    `json:"path"`
	LastOpened time.Time `json:"lastOpened"`
}

func (w Workspace) Validate() error {
	if err := protocol.ValidateWireTree((protocol.WorkspaceRef{Path: w.Path})); err != nil {
		return fmt.Errorf("workspace reference: %w", err)
	}
	if w.LastOpened.IsZero() {
		return errors.New("workspace last-opened time is empty")
	}
	return nil
}

type Store struct {
	mu                sync.Mutex
	persistence       Persistence
	history           []authoring.Message
	sessions          map[string]sessionAuthoring
	stashes           []Stash
	workspaces        []Workspace
	queue             Queue
	sessionDeletions  map[string]PendingSessionDeletion
	installedCommands map[string]PendingInstalledCommand
	closed            bool
	closeErr          error
}

func Open(storage Persistence) (*Store, error) {
	if storage == nil {
		return nil, errors.New("workbench persistence is not configured")
	}
	store := &Store{
		persistence:       storage,
		sessions:          make(map[string]sessionAuthoring),
		sessionDeletions:  make(map[string]PendingSessionDeletion),
		installedCommands: make(map[string]PendingInstalledCommand),
	}
	store.queue = Queue{store: store}
	if err := store.loadState(); err != nil {
		return nil, errors.Join(err, storage.Close())
	}
	return store, nil
}

func (s *Store) Queue() *Queue { return &s.queue }

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	s.closeErr = s.persistence.Close()
	return s.closeErr
}

func (s *Store) Draft(sessionID string) (Draft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	draft := s.sessions[sessionID].draft
	return draft.Clone(), !draft.IsEmpty()
}

func (s *Store) SaveDraft(sessionID string, draft Draft) error {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	if update.draft.Equal(draft) {
		return nil
	}
	update.draft = draft.Clone()
	return s.commitSessions([]sessionUpdate{update})
}

func (s *Store) newStash(draft Draft) (Stash, error) {
	var identity [stashIDEntropyBytes]byte
	rand.Read(identity[:])
	id := hex.EncodeToString(identity[:])
	if slices.ContainsFunc(s.stashes, func(stash Stash) bool { return stash.ID == id }) {
		return Stash{}, fmt.Errorf("stash identity %q is already in use", id)
	}
	stash := Stash{ID: id, CreatedAt: time.Now().UTC(), Message: draft.Message, Selection: draft.Selection}
	if err := stash.Validate(); err != nil {
		return Stash{}, err
	}
	return stash, nil
}

func (s *Store) StashDraft(sessionID string, draft Draft) (Stash, error) {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return Stash{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	stash, err := s.newStash(draft)
	if err != nil {
		return Stash{}, err
	}
	next := retainedStashes(append(slices.Clone(s.stashes), stash))
	record, err := encodeRecord(stashesName, next)
	if err != nil {
		return Stash{}, err
	}
	update := s.sessionUpdate(sessionID)
	update.draft = Draft{}
	if err := s.commitSessions([]sessionUpdate{update}, record); err != nil {
		return Stash{}, err
	}
	s.stashes = next
	return cloneStash(stash), nil
}

func (s *Store) StashCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.stashes)
}

func (s *Store) Stashes() []Stash {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Stash, len(s.stashes))
	for i, stash := range slices.Backward(s.stashes) {
		out[len(s.stashes)-1-i] = cloneStash(stash)
	}
	return out
}

// PopStash commits the recovered draft and removes its stash together. Like
// StashDraft, the caller owns the visible draft, which can be ahead of autosave.
func (s *Store) PopStash(sessionID string) (Stash, bool, error) {
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return Stash{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.stashes) == 0 {
		return Stash{}, false, nil
	}
	last := len(s.stashes) - 1
	remaining := s.stashes[:last]
	record, err := encodeRecord(stashesName, remaining)
	if err != nil {
		return Stash{}, false, err
	}
	stash := s.stashes[last]
	update := s.sessionUpdate(sessionID)
	update.draft = stash.Draft()
	if err := s.commitSessions([]sessionUpdate{update}, record); err != nil {
		return Stash{}, false, err
	}
	s.stashes = slices.Delete(s.stashes, last, last+1)
	return cloneStash(stash), true, nil
}

func (s *Store) DeleteStash(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := slices.DeleteFunc(slices.Clone(s.stashes), func(stash Stash) bool { return stash.ID == id })
	if len(next) == len(s.stashes) {
		return false, nil
	}
	if err := s.save(stashesName, next, func() { s.stashes = next }); err != nil {
		return false, err
	}

	return true, nil
}

func (s *Store) Workspaces() []Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.workspaces)
}

func validateStashes(stashes []Stash) error {
	return validateDistinct("stash", stashes, func(stash Stash) string { return stash.ID })
}

func validateWorkspaces(workspaces []Workspace) error {
	return validateDistinct("workspace", workspaces, func(workspace Workspace) string { return workspace.Path })
}

func validateDistinct[T interface{ Validate() error }](noun string, records []T, identity func(T) string) error {
	seen := make(map[string]struct{}, len(records))
	for index, record := range records {
		if err := record.Validate(); err != nil {
			return fmt.Errorf("%s %d: %w", noun, index+1, err)
		}
		key := identity(record)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%s %d repeats %q", noun, index+1, key)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func retainedStashes(stashes []Stash) []Stash {
	stashes = stashes[max(0, len(stashes)-maxStashes):]
	out := make([]Stash, len(stashes))
	for i, stash := range stashes {
		out[i] = cloneStash(stash)
	}
	return out
}

func cloneStash(stash Stash) Stash {
	draft := stash.Draft().Clone()
	stash.Message, stash.Selection = draft.Message, draft.Selection
	return stash
}
