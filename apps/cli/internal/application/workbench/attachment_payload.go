package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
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
	blocks  []protocol.ContentBlock
	digest  attachmentDigest
	encoded []byte
}

func (s *Store) PrepareAttachments(ctx context.Context, message authoring.Message, attachments []protocol.ContentBlock) (*PreparedAttachments, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if err := message.ValidateAttachmentContent(attachments); err != nil {
		return nil, err
	}
	if len(attachments) == 0 {
		return nil, nil
	}
	prepared := &PreparedAttachments{owner: s, message: message.Clone(), blocks: slices.Clone(attachments)}
	encoded, err := json.Marshal(prepared.blocks, stateJSONOptions)
	if err != nil {
		return nil, fmt.Errorf("encode prepared attachments: %w", err)
	}
	if int64(len(encoded)) > maximumAttachmentRecordBytes {
		return nil, errors.New("encoded attachments exceed the attachment budget")
	}
	prepared.digest = attachmentDigest(fmt.Sprintf("%x", sha256.Sum256(encoded)))
	prepared.encoded = encoded
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return prepared, nil
}

func (p *PreparedAttachments) bind(s *Store, message authoring.Message) ([]protocol.ContentBlock, attachmentDigest, error) {
	if p == nil {
		return nil, "", message.ValidateAttachmentContent(nil)
	}
	if p.owner != s || !p.message.Equal(message) {
		return nil, "", errors.New("prepared attachments belong to another store or message")
	}
	return slices.Clone(p.blocks), p.digest, nil
}

func (p *PreparedAttachments) records(key string) []RecordChange {
	if p == nil || p.encoded == nil {
		return nil
	}
	return []RecordChange{{Key: key, Body: p.encoded}}
}

func (s *Store) readAttachments(key string, digest attachmentDigest) ([]protocol.ContentBlock, error) {
	if digest == "" {
		return nil, nil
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
	var attachments []protocol.ContentBlock
	if err := decodeStateJSON(encoded, &attachments); err != nil {
		return nil, fmt.Errorf("%w: decode content: %w", authoring.ErrCommandInputUnavailable, err)
	}
	if len(attachments) == 0 {
		return nil, fmt.Errorf("%w: content is empty", authoring.ErrCommandInputUnavailable)
	}
	return attachments, nil
}

func (p PendingRun) ReplayCommand() (authoring.StartRun, error) {
	if p.Dispatch == nil {
		return authoring.StartRun{}, errors.New("queued run has no replayable dispatch")
	}
	if p.Dispatch.attachmentFailure != nil {
		return authoring.StartRun{}, p.Dispatch.attachmentFailure
	}
	input, err := p.Command.Message.InputWithAttachments(p.Dispatch.attachments)
	if err != nil {
		return authoring.StartRun{}, err
	}
	return authoring.StartRun{RunStartParameters: p.Command.RunStartParameters.Clone(), Input: input}, nil
}

func (p PendingSteer) ReplayCommand() (authoring.SteerRun, error) {
	if p.attachmentFailure != nil {
		return authoring.SteerRun{}, p.attachmentFailure
	}
	input, err := p.draft.Message.InputWithAttachments(p.attachments)
	if err != nil {
		return authoring.SteerRun{}, err
	}
	return authoring.SteerRun{SteerTarget: p.draft.SteerTarget, Input: input}, nil
}
