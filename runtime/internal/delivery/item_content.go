package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	itemContentPrefix = "item."
	toolResultPart    = -1
	completeBodyPart  = -2
)

// References authenticate a source and its bytes. They never grant access
// to a detached copy after the item's history has been replaced.
type itemSource struct {
	protocol.SessionKey
	ItemID string `json:"itemId"`
	Part   int    `json:"part"`
	Digest string `json:"digest"`
}

func (s *Handler) itemSignature(ctx context.Context, encoded []byte) []byte {
	mac := hmac.New(sha256.New, s.views.actionKey[:])
	mac.Write([]byte(operation.ScopedKey(ctx, "item.content\x00"+s.scope)))
	mac.Write(encoded)
	return mac.Sum(nil)
}

func (s *Handler) itemReference(ctx context.Context, key protocol.SessionKey, id string, part int, data []byte, mediaType, name string) (*protocol.Content, error) {
	digest := protocol.ContentDigest(data)
	encoded, err := json.Marshal(itemSource{SessionKey: key, ItemID: id, Part: part, Digest: digest})
	if err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(append(encoded, s.itemSignature(ctx, encoded)...))
	purpose := "result"
	if part >= 0 {
		purpose = "attachment"
	}
	return &protocol.Content{Ref: itemContentPrefix + token, SHA256: digest, Bytes: strconv.Itoa(len(data)), Purpose: purpose, MediaType: mediaType, Name: name}, nil
}

func (s *Handler) readItemContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	var empty operation.StagedContent
	if len(ref) > 4096 {
		return empty, ErrContentGone
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(ref, itemContentPrefix))
	if err != nil || len(raw) <= sha256.Size {
		return empty, ErrContentGone
	}
	encoded := raw[:len(raw)-sha256.Size]
	if !hmac.Equal(s.itemSignature(ctx, encoded), raw[len(encoded):]) {
		return empty, ErrContentGone
	}
	var source itemSource
	if err := json.Unmarshal(encoded, &source, json.RejectUnknownMembers(true)); err != nil {
		return empty, ErrContentGone
	}
	id, err := identity.ParseSession(source.SessionID)
	if err != nil {
		return empty, ErrContentGone
	}
	itemID, err := identity.ParseItem(source.ItemID)
	if err != nil {
		return empty, ErrContentGone
	}
	value := operation.StagedContent{Ref: ref, Purpose: "result", SHA256: source.Digest}
	item, found, err := s.queries.Item(ctx, id, source.HistoryID, itemID, true)
	if err != nil && !errors.Is(err, sessions.ErrItemNotCommitted) {
		if errors.Is(err, session.ErrNotFound) || errors.Is(err, sessions.ErrHistoryChanged) {
			return empty, ErrContentGone
		}
		return empty, err
	}
	switch {
	case source.Part >= 0:
		var blocks []transcript.ContentBlock
		if found {
			switch body := item.Body().(type) {
			case transcript.UserMessageBody:
				blocks = body.Content
			case transcript.AgentMessageBody:
				blocks = body.Content
			}
		} else if errors.Is(err, sessions.ErrItemNotCommitted) {
			input, err := s.queries.Input(ctx, id, source.HistoryID, itemID)
			if err != nil {
				if errors.Is(err, sessions.ErrInputUnavailable) || errors.Is(err, session.ErrNotFound) || errors.Is(err, sessions.ErrHistoryChanged) {
					return empty, ErrContentGone
				}
				return empty, err
			}
			blocks = input.Blocks
		}
		if source.Part >= len(blocks) {
			return empty, ErrContentGone
		}
		block := blocks[source.Part]
		if block.Kind != transcript.ImageContent && block.Kind != transcript.AttachmentContent {
			return empty, ErrContentGone
		}
		value.Purpose = "attachment"
		value.Data, value.MediaType, value.Name = block.Bytes, block.MediaType, block.Name
	case found && source.Part == toolResultPart:
		call, ok := item.ToolCall()
		if !ok || call.Invocation.Result == nil {
			return empty, ErrContentGone
		}
		value.Data, value.MediaType = toolResultBytes(*call.Invocation.Result)
	case found && source.Part == completeBodyPart:
		presented, err := s.publicItem(ctx, item)
		if err != nil {
			return empty, err
		}
		value.MediaType = "application/json"
		value.Data, err = json.Marshal(presented.Body, json.Deterministic(true))
		if err != nil {
			return empty, err
		}
	default:
		return empty, ErrContentGone
	}
	if protocol.ContentDigest(value.Data) != value.SHA256 {
		return empty, ErrContentGone
	}
	return value, nil
}
