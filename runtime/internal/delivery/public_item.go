package delivery

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type itemProjection struct {
	reference func(context.Context, protocol.SessionKey, string, int, []byte, string, string) (*protocol.Content, error)
	children  bool
}

func (s *Handler) items() itemProjection {
	return itemProjection{reference: s.itemReference, children: true}
}
func (s itemProjection) blocks(ctx context.Context, key protocol.SessionKey, id string, parts []transcript.ContentBlock) ([]protocol.Block, error) {
	blocks := make([]protocol.Block, 0, len(parts))
	for index, part := range parts {
		switch part.Kind {
		case transcript.TextContent:
			blocks = append(blocks, protocol.Block{Kind: protocol.BlockText, Text: part.Text})
		case transcript.ImageContent, transcript.AttachmentContent:
			ref, err := s.reference(ctx, key, id, index, part.Bytes, part.MediaType, part.Name)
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
		return protocol.Block{Kind: protocol.BlockRestricted, Reason: "reference_unavailable"}
	}
	return protocol.Block{Kind: protocol.BlockLink, URL: raw, Label: cmp.Or(label, raw)}
}

func itemKey(row sessions.ItemRecord) protocol.SessionKey {
	return protocol.SessionKey{SessionID: row.SessionID().String(), HistoryID: row.HistoryID}
}

func (s itemProjection) publicItem(ctx context.Context, row sessions.ItemRecord) (protocol.Item, error) {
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
		body.Blocks, err = s.blocks(ctx, out.SessionKey, out.ID, stored.Content)
	case transcript.AgentMessageBody:
		out.Kind, body.Type = protocol.ItemAssistant, protocol.BodyMessage
		body.Phase = messagePhases.mustWire(cmp.Or(stored.Phase, transcript.MessageCommentary))
		body.Blocks, err = s.blocks(ctx, out.SessionKey, out.ID, stored.Content)
	case transcript.ToolCallBody:
		out.Kind = protocol.ItemTool
		out.FinishedAt = stored.FinishedAt
		if failure := stored.Failure; failure != nil {
			out.State = protocol.ItemFailed
			if failure.Kind == tool.FailureCanceled || failure.Kind == tool.FailureChildRunCanceled || (stored.Approval != nil && stored.Approval.Decision() == approval.Deny) {
				out.State = protocol.ItemCanceled
			}
			code := toolFailureKinds.mustWire(failure.Kind)
			body.Problem = &protocol.FailureData{Code: code, Message: cmp.Or(failure.Detail, code), Recovery: protocol.RecoverReview}
		}
		inv := stored.Invocation
		if inv.Source == (tool.Ref{}) {
			out.Body = protocol.ItemBody{Type: protocol.BodyRestricted, Reason: "unknown_tool"}
			break
		}
		body.Type = protocol.BodyTool
		body.Tool = new(presentToolID(inv.Source, inv.SourceFingerprint))
		body.Title = cmp.Or(inv.Title, inv.Name)
		// Keep the submitted arguments as evidence. The target identifies the reviewed operation.
		effective := inv.Input.Arguments()
		if stored.Approval != nil {
			effective = stored.Approval.EffectiveArguments(effective)
		}
		body.Target = new(toolTarget(inv.Source, inv.Name, effective))
		if _, rejected := inv.Input.Rejected(); !rejected {
			body.Arguments = jsontext.Value(inv.Input.Arguments().Canonical())
		}
		body.ChildIDs = []string{}
		if s.children {
			for _, child := range row.Children {
				body.ChildIDs = append(body.ChildIDs, child.String())
			}
		}
		body.Effects = itemEffects(row.Effects, row.EffectsAt)
		if inv.Result != nil {
			body.Result, body.Structured, body.ResultRef, err = s.resultContent(ctx, out.SessionKey, out.ID, *inv.Result)
		}
	case transcript.QuestionBody:
		prompt := stored.Question
		out.Kind, body.Type = protocol.ItemQuestion, protocol.BodyPrompt
		if review := prompt.Review; review != nil {
			out.Kind, body.Prompt = protocol.ItemPlanReview, review.Prompt
			state, restoreErr := plan.Restore(review.Proposal)
			if restoreErr != nil {
				return out, restoreErr
			}
			ref, refErr := presentPlanRef(out.SessionID, state)
			if refErr != nil {
				return out, refErr
			}
			body.Plan = &ref
		} else {
			prompts := make([]string, len(prompt.Fields))
			for i, field := range prompt.Fields {
				prompts[i] = field.Prompt
			}
			body.Prompt = strings.Join(prompts, "\n")
			for i, field := range questionFields(prompt) {
				if field.Sensitive || len(prompt.Answers) <= i || len(prompt.Answers[i]) == 0 {
					continue
				}
				body.Result = append(body.Result, protocol.Block{Kind: protocol.BlockText, Text: field.Label + " · " + strings.Join(prompt.Answers[i], ", ")})
			}
		}
		switch stamp := row.Decision(); stamp.By {
		case "":
			out.State = protocol.ItemOpen
		case transcript.ResolutionOwnerUser:
			out.FinishedAt = stamp.At
		default:
			out.State, out.FinishedAt = protocol.ItemCanceled, stamp.At
		}
	case transcript.CompactionBody:
		out.Kind = protocol.ItemCompaction
		body.Type, body.ThroughItemID, body.Summary, body.Reason = protocol.BodyCompaction, row.ThroughItemID.String(), stored.Summary, "context_limit"
	default:
		return out, fmt.Errorf("delivery: item %q is not public", out.ID)
	}
	if out.State == protocol.ItemOpen {
		out.FinishedAt = time.Time{}
	}
	if body.Type == protocol.BodyPrompt || body.Type == protocol.BodyTool {
		body.Decisions = []protocol.Resolution{}
		if row.Decision().By != "" {
			body.Decisions = append(body.Decisions, presentResolution(row.Item))
		}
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
		copy := *value
		copy.Ref = ""
		copy.ExpiresAt = time.Time{}
		return &copy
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
		body.Tool, body.Arguments, body.Decisions = b.Tool, b.Arguments, b.Decisions
		body.Result, body.Structured, body.ResultRef = blocks(b.Result), b.Structured, stable(b.ResultRef)
		body.Problem = b.Problem
	case protocol.BodyPrompt:
		body.Prompt, body.Plan, body.Decisions, body.Result = b.Prompt, b.Plan, b.Decisions, blocks(b.Result)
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

func toolTarget(ref tool.Ref, name string, args tool.Arguments) string {
	if ref.MatchField() != tool.MatchArguments {
		if target, err := ref.ApprovalSubject(args); err == nil {
			return target
		}
	}
	return name
}

func toolResultBytes(result tool.Result) ([]byte, string) {
	if result.IsText() {
		return []byte(result.Any().(string)), "text/plain; charset=utf-8"
	}
	return []byte(result.Canonical()), "application/json"
}

func excerpt(data []byte, limit int) string {
	end := min(len(data), limit)
	for end > 0 && end < len(data) && !utf8.RuneStart(data[end]) {
		end--
	}
	return string(data[:end])
}

func (s itemProjection) resultContent(ctx context.Context, key protocol.SessionKey, id string, result tool.Result) ([]protocol.Block, jsontext.Value, *protocol.Content, error) {
	data, mediaType := toolResultBytes(result)
	if len(data) <= 32<<10 {
		if result.IsText() {
			return []protocol.Block{{Kind: protocol.BlockText, Text: string(data)}}, nil, nil, nil
		}
		return []protocol.Block{}, jsontext.Value(data), nil, nil
	}
	ref, err := s.reference(ctx, key, id, toolResultPart, data, mediaType, "")
	if err != nil {
		return nil, nil, nil, err
	}
	if result.IsText() {
		return []protocol.Block{{Kind: protocol.BlockExcerpt, Text: excerpt(data, 1024), Content: ref}}, nil, nil, nil
	}
	return []protocol.Block{}, nil, ref, nil
}

func (s *Handler) resultRecord(ctx context.Context, row sessions.ItemRecord) (protocol.ResultRecord, error) {
	call, ok := row.ToolCall()
	inv := call.Invocation
	if !ok || inv.Result == nil || inv.Source == (tool.Ref{}) {
		return protocol.ResultRecord{}, protocol.ErrResultUnavailable
	}
	record := protocol.ResultRecord{SessionKey: itemKey(row), ItemID: row.ID().String(), Tool: presentToolID(inv.Source, inv.SourceFingerprint), Effects: itemEffects(row.Effects, row.EffectsAt)}
	var err error
	record.Blocks, record.Structured, record.Content, err = s.items().resultContent(ctx, record.SessionKey, record.ItemID, *inv.Result)
	return record, err
}
