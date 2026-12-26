package workbench

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Draft struct {
	authoring.Message
	Selection *DraftSelection `json:"selection,omitzero"`
}

// Draft positions address the editor text, including inline file labels.
// Equal endpoints describe a caret. A draft without a position opens at the end.
type DraftSelection struct {
	Anchor DraftPoint `json:"anchor"`
	Cursor DraftPoint `json:"cursor"`
	// A soft wrap can share one byte offset between a row end and the next row start.
	PreferRowEnd bool `json:"preferRowEnd"`
}

type DraftPoint struct {
	Line int `json:"line"`
	Byte int `json:"byte"`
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

func checkDraft(sessionID string, draft Draft) error {
	return errors.Join(protocol.ValidateSessionID(sessionID), draft.Validate())
}

func (s *Store) Draft(sessionID string) (Draft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	draft, found := s.drafts.rows[sessionID]
	return draft, found
}

func (s *Store) SaveDraft(sessionID string, draft Draft) error {
	return s.update(func(c *change) error { return s.saveDraft(c, sessionID, draft) })
}

func (s *Store) saveDraft(c *change, sessionID string, draft Draft) error {
	switch {
	case draft.IsEmpty():
		s.drafts.remove(c, sessionID)
		return nil
	case draft.Equal(s.drafts.rows[sessionID]):
		return nil
	}
	return s.drafts.put(c, sessionID, draft)
}

// mergeDrafts keeps the text of both. A file that both carry stays once.
func mergeDrafts(existing, incoming Draft) (Draft, error) {
	if existing.IsEmpty() {
		return incoming, nil
	}
	if incoming.IsEmpty() {
		return existing, nil
	}
	merged := existing.Clone()
	baseOffset := 0
	switch {
	case merged.Text == "":
		merged.Text = incoming.Text
	case incoming.Text == "", merged.Text == incoming.Text:
	default:
		baseOffset = len(merged.Text) + 2
		merged.Text += "\n\n" + incoming.Text
	}
	for _, file := range incoming.Attachments {
		at := slices.IndexFunc(existing.Attachments, func(other authoring.PlacedAttachment) bool {
			return other.ID == file.ID || other.SourceKey() == file.SourceKey()
		})
		if at >= 0 {
			if existing.Attachments[at].Attachment != file.Attachment {
				return Draft{}, fmt.Errorf("session drafts hold different versions of the attachment %q", file.Name)
			}
			continue
		}
		file.Offset += baseOffset
		merged.Attachments = append(merged.Attachments, file)
	}
	slices.SortStableFunc(merged.Attachments, func(a, b authoring.PlacedAttachment) int { return cmp.Compare(a.Offset, b.Offset) })
	// Positions only belong to the document that supplied them.
	if !merged.Message.Equal(existing.Message) {
		merged.Selection = nil
	}
	return merged, nil
}

// Stash is a draft that the user has put aside.
type Stash struct {
	ID        string
	CreatedAt time.Time
	Draft
}

type stashedDraft struct {
	CreatedAt time.Time `json:"createdAt"`
	Draft     Draft     `json:"draft"`
}

func checkStash(_ string, stash stashedDraft) error {
	if stash.CreatedAt.IsZero() {
		return errors.New("stash creation time is empty")
	}
	return stash.Draft.Validate()
}

func (s *Store) stash(id string) Stash {
	stash := s.stashes.rows[id]
	return Stash{ID: id, CreatedAt: stash.CreatedAt, Draft: stash.Draft}
}

// StashDraft puts the visible draft aside, which can be ahead of the saved one.
func (s *Store) StashDraft(sessionID string, draft Draft) error {
	return s.update(func(c *change) error {
		if _, err := s.stashes.add(c, stashedDraft{CreatedAt: time.Now().UTC(), Draft: draft}); err != nil {
			return err
		}
		s.drafts.remove(c, sessionID)
		return nil
	})
}

func (s *Store) StashCount() int { return s.read(func() int { return len(s.stashes.keys) }) }

// Stashes returns the newest first.
func (s *Store) Stashes() []Stash {
	return s.read(func() []Stash {
		stashes := make([]Stash, 0, len(s.stashes.keys))
		for _, id := range slices.Backward(s.stashes.keys) {
			stashes = append(stashes, s.stash(id))
		}
		return stashes
	})
}

// PopStash makes the newest stash the draft of the session.
func (s *Store) PopStash(sessionID string) (Draft, bool, error) {
	var popped Draft
	found := false
	err := s.update(func(c *change) error {
		if len(s.stashes.keys) == 0 {
			return nil
		}
		id := s.stashes.keys[len(s.stashes.keys)-1]
		popped, found = s.stashes.rows[id].Draft, true
		s.stashes.drop(c, id)
		return s.saveDraft(c, sessionID, popped)
	})
	return popped, found && err == nil, err
}

func (s *Store) DeleteStash(id string) (bool, error) {
	found := false
	err := s.update(func(c *change) error {
		if _, found = s.stashes.rows[id]; found {
			s.stashes.drop(c, id)
		}
		return nil
	})
	return found && err == nil, err
}
