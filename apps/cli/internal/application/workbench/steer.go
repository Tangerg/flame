package workbench

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type PendingSteer struct {
	attachmentDigest attachmentDigest
	sessionID        string
	draft            authoring.SteerDraft
	stagedAt         time.Time
	replay           authoring.ReplayGuard
}

type pendingSteerRecord struct {
	AttachmentDigest attachmentDigest      `json:"attachmentDigest,omitzero"`
	SessionID        string                `json:"sessionId"`
	Draft            authoring.SteerDraft  `json:"draft"`
	StagedAt         time.Time             `json:"stagedAt"`
	Replay           authoring.ReplayGuard `json:"replay"`
}

func NewPendingSteer(
	sessionID string,
	draft authoring.SteerDraft,
	stagedAt time.Time,
	replayGuard authoring.ReplayGuard,
) (PendingSteer, error) {
	pending := PendingSteer{
		sessionID: sessionID,
		draft:     draft.Clone(),
		stagedAt:  stagedAt.UTC(),
		replay:    replayGuard,
	}
	if err := pending.Validate(); err != nil {
		return PendingSteer{}, err
	}
	return pending, nil
}

func (p PendingSteer) Validate() error {
	if err := p.attachmentDigest.validate(); err != nil {
		return err
	}
	if err := protocol.ValidateSessionID(p.sessionID); err != nil {
		return fmt.Errorf("pending steer: %w", err)
	}
	if err := p.draft.Validate(); err != nil {
		return err
	}
	if p.draft.CommandID == "" {
		return errors.New("pending steer command id is empty")
	}
	if p.stagedAt.IsZero() {
		return errors.New("pending steer staging time is empty")
	}
	if err := p.replay.Validate(); err != nil {
		return err
	}
	if p.replay.Protected() && !p.replay.Until().After(p.stagedAt) {
		return errors.New("pending steer replay guarantee is incomplete")
	}
	return nil
}

func (p PendingSteer) validateSession(sessionID string) error {
	if p.sessionID != sessionID {
		return errors.New("pending steer belongs to another session")
	}
	return p.Validate()
}

func (p PendingSteer) clone() PendingSteer {
	p.draft = p.draft.Clone()
	return p
}

func pendingSteerEqual(left, right PendingSteer) bool {
	return left.sessionID == right.sessionID && left.draft.SteerTarget == right.draft.SteerTarget &&
		left.draft.Message.Equal(right.draft.Message) && left.attachmentDigest == right.attachmentDigest &&
		left.stagedAt.Equal(right.stagedAt) && left.replay == right.replay
}

func (p PendingSteer) record() pendingSteerRecord {
	return pendingSteerRecord{
		AttachmentDigest: p.attachmentDigest,
		SessionID:        p.sessionID, Draft: p.draft.Clone(), StagedAt: p.stagedAt, Replay: p.replay,
	}
}

func restorePendingSteer(record pendingSteerRecord) (PendingSteer, error) {
	pending, err := NewPendingSteer(record.SessionID, record.Draft, record.StagedAt, record.Replay)
	pending.attachmentDigest = record.AttachmentDigest
	return pending, err
}

func (p PendingSteer) SessionID() string              { return p.sessionID }
func (p PendingSteer) CommandID() authoring.CommandID { return p.draft.CommandID }
func (p PendingSteer) Target() authoring.SteerTarget  { return p.draft.SteerTarget }
func (p PendingSteer) Message() authoring.Message     { return p.draft.Message.Clone() }
func (p PendingSteer) StagedAt() time.Time            { return p.stagedAt }
func (p PendingSteer) Replay() authoring.ReplayGuard  { return p.replay }

func (s *Store) PendingSteer(sessionID string) (PendingSteer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := s.sessions[sessionID].steer
	if pending == nil {
		return PendingSteer{}, false
	}
	return pending.clone(), true
}

func (s *Store) StagePendingSteer(pending PendingSteer, sourceDraft authoring.Message, input *PreparedAttachments) (PendingSteer, error) {
	pending = pending.clone()
	key := attachmentRecordKey(pending.sessionID, steerAttachments, pending.draft.CommandID)
	digest, changes, err := input.bind(s, pending.draft.Message, key)
	if err != nil {
		return PendingSteer{}, err
	}
	pending.attachmentDigest = digest
	if !slices.EqualFunc(sourceDraft.Attachments, pending.draft.Message.Attachments, func(a, b authoring.PlacedAttachment) bool { return a.Attachment == b.Attachment }) {
		return PendingSteer{}, errors.New("pending steer does not own the source draft attachments")
	}
	if err := sourceDraft.ValidateDraft(); err != nil {
		return PendingSteer{}, fmt.Errorf("pending steer source draft: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(pending.sessionID)
	if current := update.steer; current != nil {
		if pendingSteerEqual(*current, pending) {
			return current.clone(), nil
		}
		return PendingSteer{}, errors.New("another steer command is already pending")
	}
	if !update.draft.Message.Equal(sourceDraft) {
		return PendingSteer{}, errors.New("session draft changed before steer attachment transfer")
	}
	update.draft = Draft{}
	update.steer = &pending
	if err := s.commitSessions([]sessionUpdate{update}, changes...); err != nil {
		return PendingSteer{}, err
	}

	return pending.clone(), nil
}

func (a sessionAuthoring) requireSteer(commandID authoring.CommandID) (*PendingSteer, error) {
	if a.steer == nil || a.steer.draft.CommandID != commandID {
		return nil, errors.New("pending steer command identity changed")
	}
	return a.steer, nil
}

func (s *Store) AcknowledgePendingSteer(sessionID string, commandID authoring.CommandID) error {
	if err := commandID.Validate(); err != nil {
		return err
	}
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	pending, err := update.requireSteer(commandID)
	if err != nil {
		return err
	}

	update.steer = nil
	return s.recordPromptSettlement(update, pending.draft.Message)
}

// RejectPendingSteer retires the command with its files restored to the
// unsent draft. Only newly appended files need inserting in the live editor.
func (s *Store) RejectPendingSteer(
	sessionID string,
	commandID authoring.CommandID,
	currentDraft Draft,
) ([]authoring.PlacedAttachment, error) {
	if err := commandID.Validate(); err != nil {
		return nil, err
	}
	if err := protocol.ValidateSessionID(sessionID); err != nil {
		return nil, err
	}
	if err := validateSessionDraft(currentDraft); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	update := s.sessionUpdate(sessionID)
	pending, err := update.requireSteer(commandID)
	if err != nil {
		return nil, err
	}
	update.draft = mergeSteerAttachments(currentDraft, pending.draft.Message.Attachments)
	update.steer = nil
	if err := s.commitSessions([]sessionUpdate{update}); err != nil {
		return nil, err
	}
	return slices.Clone(update.draft.Attachments[len(currentDraft.Attachments):]), nil
}

func mergeSteerAttachments(current Draft, rejected []authoring.PlacedAttachment) Draft {
	current = current.Clone()
	seenIDs := make(map[string]struct{}, len(current.Attachments)+len(rejected))
	seenPaths := make(map[string]struct{}, len(current.Attachments)+len(rejected))
	for _, attachment := range current.Attachments {
		seenIDs[attachment.ID] = struct{}{}
		seenPaths[attachment.SourceKey()] = struct{}{}
	}
	for _, attachment := range rejected {
		if _, duplicate := seenIDs[attachment.ID]; duplicate {
			continue
		}
		if _, duplicate := seenPaths[attachment.SourceKey()]; duplicate {
			continue
		}
		attachment.Offset = len(current.Text)
		current.Attachments = append(current.Attachments, attachment)
		seenIDs[attachment.ID] = struct{}{}
		seenPaths[attachment.SourceKey()] = struct{}{}
	}
	return current
}
