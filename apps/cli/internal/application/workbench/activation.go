package workbench

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// SessionActivation shows a session in the terminal.
type SessionActivation struct {
	SessionID     string
	WorkspacePath string
	InitialDraft  authoring.Message
	source        *activationSource
}

type activationSource struct {
	sessionID string
	remaining Draft
	deleted   bool
}

func (a SessionActivation) TransferringDraftFrom(sessionID string, remaining Draft) SessionActivation {
	a.source = &activationSource{sessionID: sessionID, remaining: remaining}
	return a
}

func (a SessionActivation) ReplacingDeletedSession(sessionID string) SessionActivation {
	a.source = &activationSource{sessionID: sessionID, deleted: true}
	return a
}

type ActivatedSession struct {
	Draft            Draft
	Rollback         *RecoveredRollback
	DiscardedPrompts int
}

// RecoveredRollback tells what the last rollback of the session did.
type RecoveredRollback struct {
	DroppedCount int
	Attachments  int
	// Merged reports that the draft holds more than what the rollback gave back.
	Merged bool
}

func (s *Store) ActivateSession(input SessionActivation) (ActivatedSession, error) {
	var activated ActivatedSession
	err := s.update(func(c *change) error {
		if err := protocol.ValidateSessionID(input.SessionID); err != nil {
			return err
		}
		if err := s.visit(c, input.WorkspacePath); err != nil {
			return err
		}
		draft := s.drafts.rows[input.SessionID]
		if source := input.source; source != nil {
			if source.sessionID == input.SessionID {
				return errors.New("session activation source and destination are the same session")
			}
			left := s.drafts.rows[source.sessionID]
			// Moving the caret while a session loads must not transfer the source text.
			if !left.Message.Equal(source.remaining.Message) {
				merged, err := mergeDrafts(draft, left)
				if err != nil {
					return fmt.Errorf("merge transferred draft: %w", err)
				}
				draft = merged
				if !source.deleted {
					if err := s.saveDraft(c, source.sessionID, source.remaining); err != nil {
						return err
					}
				}
			}
			if source.deleted {
				activated.DiscardedPrompts = len(s.queues.rows[source.sessionID])
				if _, sent := s.starts.rows[source.sessionID]; sent {
					activated.DiscardedPrompts++
				}
				s.forget(c, source.sessionID)
			}
		}
		draft, err := mergeDrafts(draft, Draft{Message: input.InitialDraft})
		if err != nil {
			return err
		}
		if restored, waiting := s.restorations.rows[input.SessionID]; waiting {
			merged, err := mergeDrafts(Draft{Message: restored.Opening}, draft)
			if err != nil {
				return err
			}
			activated.Rollback = &RecoveredRollback{
				DroppedCount: restored.DroppedCount,
				Attachments:  len(restored.Opening.Attachments),
				Merged:       !draft.IsEmpty() && !draft.Message.Equal(merged.Message),
			}
			draft = merged
			s.restorations.remove(c, input.SessionID)
		}
		activated.Draft = draft
		return s.saveDraft(c, input.SessionID, draft)
	})
	if err != nil {
		return ActivatedSession{}, err
	}
	return activated, nil
}
