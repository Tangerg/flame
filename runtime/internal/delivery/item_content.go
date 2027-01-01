package delivery

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const itemContentPrefix = "item."

type itemField string

const (
	inputAttachment itemField = "input"
	agentAttachment itemField = "message"
	toolContent     itemField = "content"
	toolDetails     itemField = "details"
	completeBody    itemField = "body"
)

// References authenticate a source and its bytes. They never grant access
// to a detached copy after the item's history has been replaced.
type itemSource struct {
	protocol.SessionKey
	ItemID string    `json:"itemId"`
	Field  itemField `json:"field"`
	Part   int       `json:"part,omitzero"`
	Digest string    `json:"digest"`
}

func (h *handler) itemReference(ctx context.Context, source itemSource, meta protocol.Content, data []byte) (*protocol.Content, error) {
	meta.SHA256, meta.Bytes = protocol.ContentDigest(data), strconv.Itoa(len(data))
	source.Digest = meta.SHA256
	var err error
	meta.Ref, err = h.signReference(ctx, itemContentPrefix, source)
	if err != nil {
		return nil, err
	}
	return &meta, nil
}

func (h *handler) readItemContent(ctx context.Context, ref string) (operation.StagedContent, error) {
	var empty operation.StagedContent
	var source itemSource
	if !h.openReference(ctx, itemContentPrefix, ref, &source) || !componentHistory(ctx, source.SessionKey, source.ItemID) {
		return empty, protocol.ErrContentGone
	}
	id, err := identity.ParseSession(source.SessionID)
	if err != nil {
		return empty, protocol.ErrContentGone
	}
	itemID, err := identity.ParseItem(source.ItemID)
	if err != nil {
		return empty, protocol.ErrContentGone
	}
	value, err := h.loadItemContent(ctx, source, id, itemID)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) || errors.Is(err, sessions.ErrHistoryChanged) ||
			errors.Is(err, sessions.ErrInputUnavailable) || errors.Is(err, sessions.ErrItemNotCommitted) {
			return empty, protocol.ErrContentGone
		}
		return empty, err
	}
	if protocol.ContentDigest(value.Data) != source.Digest {
		return empty, protocol.ErrContentGone
	}
	value.Ref, value.SHA256 = ref, source.Digest
	return value, nil
}

func (h *handler) loadItemContent(ctx context.Context, source itemSource, id identity.SessionID, itemID identity.ItemID) (operation.StagedContent, error) {
	var empty operation.StagedContent
	if source.Field == inputAttachment {
		input, err := h.Queries.Input(ctx, id, source.HistoryID, itemID)
		if err != nil {
			return empty, err
		}
		return source.attachment(input.Body.Content)
	}
	item, found, err := h.Queries.Item(ctx, id, source.HistoryID, itemID)
	if err != nil {
		return empty, err
	}
	if !found {
		return empty, protocol.ErrContentGone
	}
	value := operation.StagedContent{Purpose: string(protocol.ContentResult)}
	switch source.Field {
	case toolContent, toolDetails:
		call, _ := item.ToolCall()
		var recorded bool
		if value.Data, value.MediaType, recorded = source.recordedResult(call.Invocation.Result); !recorded {
			return empty, protocol.ErrContentGone
		}
	case agentAttachment:
		message, _ := item.BodyView().(transcript.AgentMessageBody)
		attachment, err := source.attachment(message.Content)
		// The message is an immutable view. Input reads above already own their bytes.
		attachment.Data = bytes.Clone(attachment.Data)
		return attachment, err
	case completeBody:
		presented, err := h.items().publicItem(ctx, item)
		if err != nil {
			return empty, err
		}
		value.MediaType = "application/json"
		value.Data, err = json.Marshal(presented.Body, json.Deterministic(true))
		if err != nil {
			return empty, err
		}
	default:
		return empty, protocol.ErrContentGone
	}
	return value, nil
}

func (source itemSource) attachment(blocks []transcript.ContentBlock) (operation.StagedContent, error) {
	if source.Part < 0 || source.Part >= len(blocks) {
		return operation.StagedContent{}, protocol.ErrContentGone
	}
	block := blocks[source.Part]
	if block.Kind != transcript.ImageContent && block.Kind != transcript.AttachmentContent {
		return operation.StagedContent{}, protocol.ErrContentGone
	}
	return operation.StagedContent{
		Purpose: string(protocol.ContentAttachment), MediaType: block.MediaType, Name: block.Name, Data: block.Bytes,
	}, nil
}

// recordedResult is a whole result or the one part of it that a reference names.
func (source itemSource) recordedResult(result *tool.Result) (data []byte, mediaType string, recorded bool) {
	if result == nil {
		return nil, "", false
	}
	output := result.View()
	if source.Field == toolDetails {
		return bytes.Clone(output.Details), "application/json", len(output.Details) != 0
	}
	parts, part := output.Content, source.Part
	if part < 0 || part >= len(parts) {
		return nil, "", false
	}
	data, mediaType = resultPartBytes(parts[part])
	if parts[part].Media != nil {
		data = bytes.Clone(data)
	}
	return data, mediaType, true
}
