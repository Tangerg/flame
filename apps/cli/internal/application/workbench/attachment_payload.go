package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A byte can expand to a six-byte JSON escape. A session record bounds the combined attachment metadata.
const maximumAttachmentRecordBytes = int64(len(`\u0000`)) * (authoring.MaxMessageAttachments*authoring.MaxAttachmentBytes + MaxStateRecordBytes)

type attachmentDigest string

func (d attachmentDigest) validate() error {
	if d == "" {
		return nil
	}
	decoded, err := hex.DecodeString(string(d))
	if err != nil || len(decoded) != sha256.Size || string(d) != strings.ToLower(string(d)) {
		return errors.New("attachment digest is invalid")
	}
	return nil
}

type attachmentOperation string

const (
	startAttachments attachmentOperation = "start"
	steerAttachments attachmentOperation = "steer"
)

func attachmentRecordKey(sessionID string, operation attachmentOperation, commandID authoring.CommandID) string {
	return "attachment/" + sessionID + "/" + string(operation) + "/" + string(commandID)
}

type PreparedAttachments struct {
	owner   *Store
	message authoring.Message
	digest  attachmentDigest
	encoded []byte
}

func (s *Store) PrepareAttachments(ctx context.Context, message authoring.Message, attachments []protocol.InputBlock) (*PreparedAttachments, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if err := message.ValidateAttachmentContent(attachments); err != nil {
		return nil, err
	}
	if len(attachments) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(attachments, stateJSONOptions)
	if err != nil {
		return nil, fmt.Errorf("encode prepared attachments: %w", err)
	}
	if int64(len(encoded)) > maximumAttachmentRecordBytes {
		return nil, errors.New("encoded attachments exceed the attachment budget")
	}
	digest := attachmentDigest(fmt.Sprintf("%x", sha256.Sum256(encoded)))
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return &PreparedAttachments{owner: s, message: message.Clone(), digest: digest, encoded: encoded}, nil
}

func (p *PreparedAttachments) bind(s *Store, message authoring.Message, key string) (attachmentDigest, []RecordChange, error) {
	if p == nil {
		return "", nil, message.ValidateAttachmentContent(nil)
	}
	if p.owner != s || !p.message.Equal(message) {
		return "", nil, errors.New("prepared attachments belong to another store or message")
	}
	return p.digest, []RecordChange{{Key: key, Body: p.encoded}}, nil
}

func (s *Store) replayInput(message authoring.Message, key string, digest attachmentDigest) ([]protocol.InputBlock, error) {
	if digest == "" {
		return message.InputWithAttachments(nil)
	}
	if err := digest.validate(); err != nil {
		return nil, err
	}
	encoded, err := s.persistence.Read(key, maximumAttachmentRecordBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %w", authoring.ErrCommandInputUnavailable, key, err)
	}
	if attachmentDigest(fmt.Sprintf("%x", sha256.Sum256(encoded))) != digest {
		return nil, fmt.Errorf("%w: content digest mismatch", authoring.ErrCommandInputUnavailable)
	}
	var attachments []protocol.InputBlock
	if err := decodeStateJSON(encoded, &attachments); err != nil {
		return nil, fmt.Errorf("%w: decode content: %w", authoring.ErrCommandInputUnavailable, err)
	}
	if len(attachments) == 0 {
		return nil, fmt.Errorf("%w: content is empty", authoring.ErrCommandInputUnavailable)
	}
	return message.InputWithAttachments(attachments)
}

func (s *Store) ReplayStart(sessionID string, commandID authoring.CommandID) (authoring.StartRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.dispatchReadyLocked(); err != nil {
		return authoring.StartRun{}, err
	}
	pending, err := s.queue.current(sessionID, commandID)
	if err != nil {
		return authoring.StartRun{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	return s.startCommand(pending)
}

func (s *Store) startCommand(p PendingRun) (authoring.StartRun, error) {
	if p.Dispatch == nil {
		return authoring.StartRun{}, errors.New("queued run has no replayable dispatch")
	}
	key := attachmentRecordKey(p.Command.QueueKey(), startAttachments, p.Command.CommandID)
	input, err := s.replayInput(p.Command.Message, key, p.Dispatch.AttachmentDigest)
	if err != nil {
		return authoring.StartRun{}, err
	}
	return authoring.StartRun{CommandID: p.Command.CommandID, Target: p.Dispatch.Target, Options: p.Command.Options.Clone(), Input: input}, nil
}

func (s *Store) ReplaySteer(sessionID string, commandID authoring.CommandID) (authoring.SteerRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.dispatchReadyLocked(); err != nil {
		return authoring.SteerRun{}, err
	}
	pending, err := s.sessions[sessionID].requireSteer(commandID)
	if err != nil {
		return authoring.SteerRun{}, fmt.Errorf("%w: %w", authoring.ErrCommandNotDispatched, err)
	}
	key := attachmentRecordKey(sessionID, steerAttachments, commandID)
	input, err := s.replayInput(pending.draft.Message, key, pending.attachmentDigest)
	if err != nil {
		return authoring.SteerRun{}, err
	}
	return authoring.SteerRun{SessionID: pending.SessionID(), SteerTarget: pending.draft.SteerTarget, Input: input}, nil
}
