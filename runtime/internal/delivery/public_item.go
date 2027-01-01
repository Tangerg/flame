package delivery

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
)

type itemProjection struct {
	// reference addresses data, one part of an item. meta gives its purpose, media
	// type and name.
	reference func(ctx context.Context, key protocol.SessionKey, itemID string, part int, meta protocol.Content, data []byte) (*protocol.Content, error)
	children  bool
}

func (h *handler) items() itemProjection {
	return itemProjection{reference: h.itemReference, children: true}
}
func (p itemProjection) blocks(ctx context.Context, key protocol.SessionKey, id string, parts []transcript.ContentBlock) ([]protocol.Block, error) {
	blocks := make([]protocol.Block, 0, len(parts))
	for index, part := range parts {
		switch part.Kind {
		case transcript.TextContent:
			blocks = append(blocks, protocol.Block{Kind: protocol.BlockText, Text: part.Text})
		case transcript.ImageContent, transcript.AttachmentContent:
			ref, err := p.reference(ctx, key, id, index, protocol.Content{Purpose: protocol.ContentAttachment, MediaType: part.MediaType, Name: part.Name}, part.Bytes)
			if err != nil {
				return nil, err
			}
			kind := protocol.BlockAttachment
			if part.Kind == transcript.ImageContent {
				kind = protocol.BlockImage
			}
			blocks = append(blocks, protocol.Block{Kind: kind, Content: ref, Label: part.DisplayLabel()})
		case transcript.ReferenceContent:
			blocks = append(blocks, referenceBlock(part.Text, part.Label))
		default:
			return nil, fmt.Errorf("delivery: unhandled content kind %q", part.Kind)
		}
		for _, c := range part.Citations {
			blocks = append(blocks, referenceBlock(c.Source.Value, c.Title))
		}
	}
	return blocks, nil
}

func referenceBlock(raw, label string) protocol.Block {
	link, err := url.Parse(raw)
	if err != nil || (link.Scheme != "https" && link.Scheme != "http") || link.Hostname() == "" || link.User != nil {
		return protocol.Block{Kind: protocol.BlockRestricted}
	}
	return protocol.Block{Kind: protocol.BlockLink, URL: raw, Label: cmp.Or(label, raw)}
}

func itemKey(row sessions.ItemRecord) protocol.SessionKey {
	return protocol.SessionKey{SessionID: row.SessionID().String(), HistoryID: row.HistoryID}
}

func (p itemProjection) publicItem(ctx context.Context, row sessions.ItemRecord) (protocol.Item, error) {
	out := protocol.Item{
		SessionKey: itemKey(row), ID: row.ID().String(), RunID: row.RunID().String(),
		Ordinal: strconv.FormatInt(row.Position.Ordinal, 10), Revision: strconv.FormatInt(row.Revision, 10),
		State: protocol.ItemSettled, CreatedAt: row.OccurredAt(), FinishedAt: row.OccurredAt(),
	}
	switch row.Status() {
	case transcript.ItemRunning:
		out.State = protocol.ItemOpen
	case transcript.ItemIncomplete:
		out.State = protocol.ItemFailed
	}
	body := &out.Body
	var err error
	switch stored := row.Body().(type) {
	case transcript.UserMessageBody:
		out.Kind, body.Type = protocol.ItemUser, protocol.BodyMessage
		body.Delivery = new(presentDelivery(*row.Delivery))
		body.Blocks, err = p.blocks(ctx, out.SessionKey, out.ID, stored.Content)
	case transcript.AgentMessageBody:
		out.Kind, body.Type = protocol.ItemAssistant, protocol.BodyMessage
		body.Phase = messagePhases.mustWire(cmp.Or(stored.Phase, transcript.MessageCommentary))
		body.Blocks, err = p.blocks(ctx, out.SessionKey, out.ID, stored.Content)
	case transcript.ToolCallBody:
		out.Kind = protocol.ItemTool
		out.FinishedAt = stored.FinishedAt
		if failure := stored.Failure; failure != nil {
			out.State = protocol.ItemFailed
			if failure.Kind == tool.FailureCanceled || failure.Kind == tool.FailureChildRunCanceled || stored.Denied() {
				out.State = protocol.ItemCanceled
			}
			body.Problem = presentToolFailure(*failure)
		}
		inv := stored.Invocation
		if inv.Tool.IsZero() {
			out.Body = protocol.ItemBody{Type: protocol.BodyRestricted}
			break
		}
		body.Type = protocol.BodyTool
		body.Tool = new(presentToolID(inv.Tool))
		body.Title, body.Target = inv.Title, new(callTarget(stored))
		if _, rejected := inv.Input.Rejected(); !rejected {
			body.Arguments = jsontext.Value(inv.Input.Arguments().Canonical())
			// The receipt names files and counts changes but cannot reconstruct the reviewed lines.
			if stored.Approval != nil && inv.Tool.Ref.IsFileEdit() {
				if edited := stored.Approval.EditedArguments(); edited != nil {
					body.EditedArguments = jsontext.Value(edited.Canonical())
				}
			}
		}
		body.ChildIDs = []string{}
		if p.children {
			for _, child := range row.Children {
				body.ChildIDs = append(body.ChildIDs, child.String())
			}
		}
		body.Effects = []protocol.Effect{}
		if stored.OutcomeUnknown() {
			body.Effects = append(body.Effects, presentEffect(row.Item))
		}
		if inv.Result != nil {
			body.Result, body.Structured, body.ResultRef, err = p.resultContent(ctx, out.SessionKey, out.ID, *inv.Result)
		}
	case transcript.QuestionBody:
		if review := stored.Question.Review; review != nil {
			out.Kind, body.Type = protocol.ItemPlanReview, protocol.BodyPlanReview
			body.Plan = presentPlan(out.SessionID, review.Proposal)
		} else {
			out.Kind, body.Type = protocol.ItemQuestion, protocol.BodyQuestion
			body.Asker, body.Fields = stored.Question.Asker, stored.Question.Fields
		}
		out.FinishedAt = row.Decision().At
		if row.Status() == transcript.ItemIncomplete {
			out.State = protocol.ItemCanceled
		}
	case transcript.CompactionBody:
		out.Kind = protocol.ItemCompaction
		body.Type, body.ThroughItemID, body.Summary = protocol.BodyCompaction, row.ThroughItemID.String(), stored.Summary
	default:
		return out, fmt.Errorf("delivery: item %q is not public", out.ID)
	}
	if out.State == protocol.ItemOpen {
		out.FinishedAt = time.Time{}
	}
	if row.Decision().By != "" && body.Type != protocol.BodyRestricted {
		body.Resolution = new(presentResolution(row.Item))
	}
	if err == nil {
		out.EvidenceDigest, err = itemEvidenceDigest(out)
	}
	return out, err
}

func itemEvidenceDigest(item protocol.Item) (string, error) {
	if item.State == protocol.ItemOpen {
		return "", nil
	}
	// References may rotate. The underlying digest, not the access token,
	// identifies the observed bytes across restarts and disclosure scopes.
	body := protocol.ItemBody{Type: item.Body.Type}
	stable := func(value *protocol.Content) *protocol.Content {
		if value == nil {
			return nil
		}
		content := *value
		content.Ref = ""
		content.ExpiresAt = time.Time{}
		return &content
	}
	blocks := func(parts []protocol.Block) []protocol.Block {
		out := append([]protocol.Block(nil), parts...)
		for i, part := range out {
			out[i].Content = stable(part.Content)
		}
		return out
	}
	// An observation may only bind settled evidence. Delivery, effect
	// resolution, the set of child runs and presentation fields evolve
	// independently and cannot change the identity of an annotation.
	b := item.Body
	switch b.Type {
	case protocol.BodyMessage:
		body.Blocks, body.Phase = blocks(b.Blocks), b.Phase
	case protocol.BodyTool:
		// Resolution already binds the reviewed proposal by digest. Showing
		// its edited arguments must leave existing feedback attached.
		body.Tool, body.Arguments, body.Resolution = b.Tool, b.Arguments, b.Resolution
		body.Result, body.Structured, body.ResultRef = blocks(b.Result), b.Structured, stable(b.ResultRef)
		body.Problem = b.Problem
	case protocol.BodyQuestion:
		body.Asker, body.Fields, body.Resolution = b.Asker, b.Fields, b.Resolution
	case protocol.BodyPlanReview:
		body.Plan, body.Resolution = b.Plan, b.Resolution
	case protocol.BodyCompaction:
		body.ThroughItemID, body.Summary = b.ThroughItemID, b.Summary
	default:
		return "", nil
	}
	evidence := struct {
		SessionID, RunID, ItemID string
		Kind                     protocol.ItemKind
		State                    protocol.ItemState
		Body                     protocol.ItemBody
	}{item.SessionID, item.RunID, item.ID, item.Kind, item.State, body}
	data, err := json.Marshal(evidence, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	return protocol.ContentDigest(data), nil
}

// callTarget names the target of the operation that was reviewed. The submitted
// arguments stay as evidence.
func callTarget(call transcript.ToolCallBody) string {
	inv := call.Invocation
	effective := inv.Input.Arguments()
	if call.Approval != nil {
		effective = call.Approval.EffectiveArguments(effective)
	}
	return toolTarget(inv.Tool.Ref, inv.Name, effective)
}

func toolTarget(ref tool.Ref, name string, args tool.Arguments) string {
	if ref.MatchField() != tool.MatchArguments {
		if target, err := ref.ApprovalSubject(args); err == nil {
			return target
		}
	}
	return name
}

const (
	inlineResultBytes = 32 << 10
	textMediaType     = "text/plain; charset=utf-8"
)

func toolResultBytes(result tool.Result) ([]byte, string) {
	if result.IsText() {
		return []byte(result.Any().(string)), textMediaType
	}
	return []byte(result.Canonical()), "application/json"
}

// resultPartBytes is empty for media that a Tool only points to.
func resultPartBytes(part content.Block) ([]byte, string) {
	if part.Media == nil {
		return []byte(part.Text), textMediaType
	}
	return part.Media.Source.Bytes, cmp.Or(part.Media.MIME, "application/octet-stream")
}

func excerpt(data []byte, limit int) string {
	end := min(len(data), limit)
	for end > 0 && end < len(data) && !utf8.RuneStart(data[end]) {
		end--
	}
	return string(data[:end])
}

func (p itemProjection) resultContent(ctx context.Context, key protocol.SessionKey, id string, result tool.Result) ([]protocol.Block, jsontext.Value, *protocol.Content, error) {
	if parts := result.Content(); parts != nil {
		blocks := make([]protocol.Block, len(parts))
		for index, part := range parts {
			var err error
			if blocks[index], err = p.resultPart(ctx, key, id, index, part); err != nil {
				return nil, nil, nil, err
			}
		}
		return blocks, nil, nil, nil
	}
	data, mediaType := toolResultBytes(result)
	if result.IsText() {
		block, err := p.resultText(ctx, key, id, toolResultPart, data)
		return []protocol.Block{block}, nil, nil, err
	}
	if len(data) <= inlineResultBytes {
		return []protocol.Block{}, jsontext.Value(data), nil, nil
	}
	ref, err := p.reference(ctx, key, id, toolResultPart, protocol.Content{Purpose: protocol.ContentResult, MediaType: mediaType}, data)
	return []protocol.Block{}, nil, ref, err
}

func (p itemProjection) resultPart(ctx context.Context, key protocol.SessionKey, id string, index int, part content.Block) (protocol.Block, error) {
	data, mediaType := resultPartBytes(part)
	if part.Media == nil {
		return p.resultText(ctx, key, id, index, data)
	}
	if part.Media.Source.Kind != media.SourceBytes {
		return protocol.Block{Kind: protocol.BlockText, Text: flamemodel.DescribeMedia(part.Media)}, nil
	}
	kind := protocol.BlockAttachment
	if part.Media.Type().TopLevel() == media.TopLevelImage {
		kind = protocol.BlockImage
	}
	ref, err := p.reference(ctx, key, id, index, protocol.Content{Purpose: protocol.ContentResult, MediaType: mediaType}, data)
	return protocol.Block{Kind: kind, Content: ref, Label: part.Media.Name}, err
}

func (p itemProjection) resultText(ctx context.Context, key protocol.SessionKey, id string, part int, text []byte) (protocol.Block, error) {
	if len(text) <= inlineResultBytes {
		return protocol.Block{Kind: protocol.BlockText, Text: string(text)}, nil
	}
	ref, err := p.reference(ctx, key, id, part, protocol.Content{Purpose: protocol.ContentResult, MediaType: textMediaType}, text)
	return protocol.Block{Kind: protocol.BlockExcerpt, Text: excerpt(text, 1024), Content: ref}, err
}

func (h *handler) resultRecord(ctx context.Context, row sessions.ItemRecord) (protocol.ResultRecord, error) {
	call, ok := row.ToolCall()
	inv := call.Invocation
	if !ok || inv.Result == nil || inv.Tool.IsZero() {
		return protocol.ResultRecord{}, protocol.ErrResultUnavailable
	}
	record := protocol.ResultRecord{SessionKey: itemKey(row), ItemID: row.ID().String(), Tool: presentToolID(inv.Tool)}
	var err error
	record.Blocks, record.Structured, record.Content, err = h.items().resultContent(ctx, record.SessionKey, record.ItemID, *inv.Result)
	return record, err
}
