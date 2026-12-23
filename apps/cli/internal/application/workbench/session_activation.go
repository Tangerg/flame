package workbench

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type SessionActivation struct {
	SessionID     string
	WorkspacePath string
	InitialDraft  authoring.Message
	source        *sessionActivationSource
}

type sessionActivationSource struct {
	sessionID string
	remaining Draft
	retired   bool
	sealed    bool
}

func (a SessionActivation) TransferringDraftFrom(sessionID string, remaining Draft) SessionActivation {
	a.source = &sessionActivationSource{sessionID: sessionID, remaining: remaining.Clone()}
	return a
}

func (a SessionActivation) ReplacingDeletedSession(sessionID string) SessionActivation {
	a.source = &sessionActivationSource{sessionID: sessionID, retired: true}
	return a
}

// LeavingSealedSession moves out everything that the source can no longer send.
// Queued prompts followed a conversation that the new session has not seen, so
// they join the draft for review instead of starting by themselves.
func (a SessionActivation) LeavingSealedSession(sessionID string) SessionActivation {
	a.source = &sessionActivationSource{sessionID: sessionID, sealed: true}
	return a
}

type ActivatedSession struct {
	Draft            Draft
	Rollback         *SessionRollbackRecovery
	DiscardedPrompts int
}

func (s *Store) ActivateSession(input SessionActivation) (ActivatedSession, error) {
	if err := protocol.ValidateSessionID(input.SessionID); err != nil {
		return ActivatedSession{}, err
	}
	source := input.source
	if source != nil {
		if err := protocol.ValidateSessionID(source.sessionID); err != nil {
			return ActivatedSession{}, fmt.Errorf("session activation source: %w", err)
		}
		if source.sessionID == input.SessionID {
			return ActivatedSession{}, errors.New("session activation source and destination are the same session")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, pending := s.sessionDeletions[input.SessionID]; pending {
		return ActivatedSession{}, errors.New("session deletion acknowledgement is still pending")
	}
	workspace := Workspace{Path: input.WorkspacePath, LastOpened: time.Now().UTC()}
	if err := workspace.Validate(); err != nil {
		return ActivatedSession{}, err
	}
	workspaces := slices.DeleteFunc(slices.Clone(s.workspaces), func(item Workspace) bool { return item.Path == workspace.Path })
	workspaces = slices.Insert(workspaces, 0, workspace)
	workspaces = workspaces[:min(len(workspaces), maxRecentWorkspaces)]
	workspaceRecord, err := encodeRecord(workspacesName, workspaces)
	if err != nil {
		return ActivatedSession{}, err
	}
	records := []RecordChange{workspaceRecord}
	destination := s.sessionUpdate(input.SessionID)
	previousDraft := destination.draft
	var updates []sessionUpdate
	var deletions map[string]PendingSessionDeletion
	var activated ActivatedSession
	if source != nil {
		origin := s.sessionUpdate(source.sessionID)
		waiting := len(origin.runs)
		if source.sealed {
			waiting = firstWaitingPrompt(origin.runs)
		}
		for _, pending := range origin.runs[waiting:] {
			destination.draft, err = mergeSessionDraft(destination.draft, Draft{Message: pending.Command.Message})
			if err != nil {
				return ActivatedSession{}, fmt.Errorf("merge queued prompt: %w", err)
			}
		}
		moved := waiting < len(origin.runs)
		origin.runs = slices.Clone(origin.runs[:waiting])
		// Moving the caret while a session loads must not transfer the source text.
		if !origin.draft.Message.Equal(source.remaining.Message) {
			destination.draft, err = mergeSessionDraft(destination.draft, origin.draft)
			if err != nil {
				return ActivatedSession{}, fmt.Errorf("merge transferred draft: %w", err)
			}
			origin.draft = source.remaining
			moved = true
		}
		if moved && !source.retired {
			updates = append(updates, origin)
		}
		if source.retired {
			activated.DiscardedPrompts = len(origin.runs)
			updates = append(updates, sessionUpdate{sessionID: source.sessionID})
			if _, recorded := s.sessionDeletions[source.sessionID]; recorded {
				var record RecordChange
				deletions, record, err = s.withoutSessionDeletion(source.sessionID)
				if err != nil {
					return ActivatedSession{}, err
				}
				records = append(records, record)
			}
		}
	}
	destination.draft, err = mergeSessionDraft(destination.draft, Draft{Message: input.InitialDraft})
	if err != nil {
		return ActivatedSession{}, err
	}
	activated.Rollback, err = destination.recoverRollbackDraft()
	if err != nil {
		return ActivatedSession{}, err
	}
	if !previousDraft.Equal(destination.draft) || activated.Rollback != nil {
		updates = append(updates, destination)
	}
	if err := s.commitSessions(updates, records...); err != nil {
		return ActivatedSession{}, err
	}
	s.workspaces = workspaces
	if deletions != nil {
		s.sessionDeletions = deletions
	}
	activated.Draft = destination.draft.Clone()
	return activated, nil
}

func (u *sessionUpdate) recoverRollbackDraft() (*SessionRollbackRecovery, error) {
	if u.rollback == nil || u.rollback.Restoration == nil {
		return nil, nil
	}
	rollback := u.rollback.Restoration
	merged, err := mergeSessionDraft(Draft{Message: rollback.Opening}, u.draft)
	if err != nil {
		return nil, err
	}
	recovery := &SessionRollbackRecovery{
		DroppedCount: rollback.DroppedCount,
		Attachments:  len(rollback.Opening.Attachments),
		Merged:       !u.draft.IsEmpty() && !u.draft.Message.Equal(merged.Message),
	}
	u.draft, u.rollback = merged, nil
	return recovery, nil
}

func mergeSessionDraft(existing, incoming Draft) (Draft, error) {
	if err := validateSessionDraft(existing); err != nil {
		return Draft{}, fmt.Errorf("existing %w", err)
	}
	if err := validateSessionDraft(incoming); err != nil {
		return Draft{}, fmt.Errorf("incoming %w", err)
	}
	if existing.IsEmpty() {
		return incoming.Clone(), nil
	}
	if incoming.IsEmpty() {
		return existing.Clone(), nil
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
	byID := make(map[string]authoring.Attachment, len(merged.Attachments)+len(incoming.Attachments))
	byPath := make(map[string]authoring.Attachment, len(merged.Attachments)+len(incoming.Attachments))
	for _, item := range merged.Attachments {
		byID[item.ID] = item.Attachment
		byPath[item.SourceKey()] = item.Attachment
	}
	for _, item := range incoming.Attachments {
		if current, found := byID[item.ID]; found {
			if current != item.Attachment {
				return Draft{}, fmt.Errorf("session drafts conflict on attachment id %q", item.ID)
			}
			continue
		}
		if current, found := byPath[item.SourceKey()]; found {
			if current != item.Attachment {
				return Draft{}, fmt.Errorf("session drafts conflict on attachment path %q", item.Path)
			}
			continue
		}
		item.Offset += baseOffset
		merged.Attachments = append(merged.Attachments, item)
		byID[item.ID] = item.Attachment
		byPath[item.SourceKey()] = item.Attachment
	}
	slices.SortStableFunc(merged.Attachments, func(a, b authoring.PlacedAttachment) int { return a.Offset - b.Offset })
	// Positions only belong to the document that supplied them.
	if !merged.Message.Equal(existing.Message) {
		merged.Selection = nil
	}
	return merged, nil
}
