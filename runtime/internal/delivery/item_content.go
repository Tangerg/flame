package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"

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

func (s *Handler) itemReference(ctx context.Context, key protocol.SessionKey, id string, part int, data []byte, mediaType, name string) (*protocol.Content, error) {
	digest := protocol.ContentDigest(data)
	token, err := s.signReference(ctx, itemContentPrefix, itemSource{SessionKey: key, ItemID: id, Part: part, Digest: digest})
	if err != nil {
		return nil, err
	}
	purpose := protocol.ContentResult
	if part >= 0 {
		purpose = protocol.ContentAttachment
	}
	return &protocol.Content{Ref: token, SHA256: digest, Bytes: strconv.Itoa(len(data)), Purpose: purpose, MediaType: mediaType, Name: name}, nil
}

func (s *Handler) readItemContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	var empty operation.StagedContent
	var source itemSource
	if !s.openReference(ctx, itemContentPrefix, ref, &source) || !componentSession(ctx, source.SessionID) {
		return empty, ErrContentGone
	}
	if b, ok := operation.ComponentFrom(ctx); ok && b.Effective.SessionID != "" && (b.Effective.HistoryID != source.HistoryID || b.Effective.ItemID != "" && b.Effective.ItemID != source.ItemID) {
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
	item, found, err := s.queries.Item(ctx, id, source.HistoryID, itemID)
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
		presented, err := s.items().publicItem(ctx, item)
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
