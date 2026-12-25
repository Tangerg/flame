package runtimebinding

import (
	"bytes"
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ReadRunTranscript(ctx context.Context, key protocol.SessionKey, runID string) ([]conversation.Block, error) {
	request := protocol.ListItemsRequest{
		SessionKey: key, RunID: runID,
		IncludeChildren: new(false),
		Order:           protocol.ItemOrderAsc,
	}
	var blocks []conversation.Block
	for page, err := range r.itemPages(ctx, request) {
		if err != nil {
			return nil, err
		}
		for _, item := range page.Data {
			if item.RunID != runID {
				return nil, runtimeContractViolation("list items for run %q returned item %q from %q", runID, item.ID, item.RunID)
			}
			block, err := r.projectItem(ctx, item, nil)
			if err != nil {
				return nil, runtimeContractViolation("list run items: %v", err)
			}
			blocks = append(blocks, block)
		}
	}
	return blocks, nil
}

const openingPromptRuneLimit = 400

// ReadOpeningPrompts returns the start of the prompt that opened each root Run.
// A Run that Runtime opened by itself has none.
func (r *Connection) ReadOpeningPrompts(ctx context.Context, key protocol.SessionKey) (map[string]string, error) {
	request := protocol.ListItemsRequest{
		SessionKey: key, IncludeChildren: new(false), Kind: []protocol.ItemKind{protocol.ItemUser},
		PageQuery: protocol.PageQuery{Limit: new(conversation.MaximumPageRows)}, Order: protocol.ItemOrderDesc,
	}
	prompts := make(map[string]string)
	for page, err := range r.itemPages(ctx, request) {
		if err != nil {
			return nil, err
		}
		for _, item := range page.Data {
			if err := r.resolveItemBody(ctx, &item); err != nil {
				return nil, err
			}
			if delivery := item.Body.Delivery; delivery == nil || delivery.Origin != protocol.DeliveryOpening {
				continue
			}
			prompts[item.RunID] = truncateRunes(openingPrompt(item.Body.Blocks), openingPromptRuneLimit)
		}
	}
	return prompts, nil
}

func openingPrompt(blocks []protocol.Block) string {
	var prompt, files []string
	for _, block := range blocks {
		switch {
		case block.Kind == protocol.BlockText:
			prompt = append(prompt, block.Text)
		case block.Content != nil:
			files = append(files, "@"+cmp.Or(block.Label, block.Content.Name, string(block.Kind)))
		}
	}
	return cmp.Or(strings.TrimSpace(strings.Join(prompt, "\n\n")), strings.Join(files, " "))
}

func (r *Connection) RecentAssistantReplies(ctx context.Context, key protocol.SessionKey) iter.Seq2[conversation.Block, error] {
	request := protocol.ListItemsRequest{
		SessionKey: key, IncludeChildren: new(false), Kind: []protocol.ItemKind{protocol.ItemAssistant},
		Order: protocol.ItemOrderDesc,
	}
	return func(yield func(conversation.Block, error) bool) {
		for page, err := range r.itemPages(ctx, request) {
			if err != nil {
				yield(conversation.Block{}, err)
				return
			}
			for _, item := range page.Data {
				if item.Kind != protocol.ItemAssistant || item.State != protocol.ItemSettled {
					continue
				}
				if err := r.resolveItemBody(ctx, &item); err != nil {
					yield(conversation.Block{}, err)
					return
				}
				if item.Body.Phase != protocol.MessagePhaseFinalAnswer {
					continue
				}
				reply, err := r.projectItem(ctx, item, nil)
				if err != nil {
					yield(conversation.Block{}, runtimeContractViolation("read assistant reply: %v", err))
					return
				}
				if !yield(reply, nil) {
					return
				}
			}
		}
	}
}

func (r *Connection) itemPages(ctx context.Context, first protocol.ListItemsRequest) iter.Seq2[*protocol.Page[protocol.Item], error] {
	return func(yield func(*protocol.Page[protocol.Item], error) bool) {
		request := first
		pages := pagination.FromCursor(request.Cursor)
		for {
			request.Cursor = pages.Cursor()
			page, err := r.readItemPage(ctx, request, &pages)
			if !yield(page, err) || err != nil || page.NextCursor == "" {
				return
			}
		}
	}
}

func (r *Connection) readItemPage(ctx context.Context, request protocol.ListItemsRequest, pages *pagination.Traversal) (*protocol.Page[protocol.Item], error) {
	page, err := r.client.ListItems(ctx, request)
	if err != nil {
		return nil, classifyError(err)
	}
	if page == nil {
		return nil, runtimeContractViolation("list items returned a nil page")
	}
	if err := pages.Advance(page.NextCursor); err != nil {
		return nil, runtimeContractViolation("list items: %v", err)
	}
	return page, nil
}

func (r *Connection) resolveItemBody(ctx context.Context, item *protocol.Item) error {
	if item.Body.Type == protocol.BodyDeferred {
		data, err := r.readContent(ctx, item.Body.Content)
		if err != nil {
			return err
		}
		var body protocol.ItemBody
		if err := json.Unmarshal(data, &body); err != nil {
			return fmt.Errorf("read item %s body: %w", item.ID, err)
		}
		item.Body = body
	}
	return nil
}
func (r *Connection) projectItem(ctx context.Context, item protocol.Item, request *protocol.Request) (conversation.Block, error) {
	if err := r.resolveItemBody(ctx, &item); err != nil {
		return conversation.Block{}, err
	}
	body := item.Body
	b := conversation.Block{EvidenceDigest: item.EvidenceDigest, ID: item.ID, RunID: item.RunID, CreatedAt: item.CreatedAt, Status: conversation.BlockStatusCompleted}
	switch body.Type {
	case protocol.BodyMessage:
		switch item.State {
		case protocol.ItemOpen:
			b.Status = conversation.BlockStatusRunning
		case protocol.ItemSettled:
			b.Status = conversation.BlockStatusCompleted
		case protocol.ItemFailed, protocol.ItemCanceled:
			b.Status = conversation.BlockStatusIncomplete
		default:
			return conversation.Block{}, runtimeContractViolation("unknown message state %q", item.State)
		}
		b.Kind = conversation.BlockAssistant
		if item.Kind == protocol.ItemUser {
			b.Kind = conversation.BlockUser
		}
		if err := r.messageContent(ctx, &b, body.Blocks); err != nil {
			return conversation.Block{}, err
		}
	case protocol.BodyTool:
		tool, err := r.projectTool(ctx, item)
		if err != nil {
			return conversation.Block{}, err
		}
		b.Kind, b.Tool, b.CreatedAt = conversation.BlockTool, &tool, time.Time{}
		b.Status = tool.Status.BlockStatus()
	case protocol.BodyPrompt:
		b.Kind = conversation.BlockQuestion
		if request != nil {
			question, err := projectQuestion(*request)
			if err != nil {
				return conversation.Block{}, err
			}
			b.Question = &question
		} else {
			b.Record = new(questionRecord(item))
		}
	case protocol.BodyCompaction:
		b.Kind, b.Title, b.Text = conversation.BlockNotice, "Context compacted", cmp.Or(body.Summary, body.Reason)
	case protocol.BodyNotice:
		b.Kind, b.Text = conversation.BlockNotice, body.Message
	case protocol.BodyRestricted:
		b.Kind, b.Title = conversation.BlockNotice, withheld(body.Reason)
	default:
		return conversation.Block{}, runtimeContractViolation("unsupported item body %q", body.Type)
	}
	if err := b.Validate(); err != nil {
		return conversation.Block{}, fmt.Errorf("project item %s: %w", item.ID, err)
	}
	return b, nil
}

// withheld says why the Runtime leaves a part of the conversation out.
func withheld(reason string) string {
	switch reason {
	case "unknown_tool":
		return "The agent called a tool that is not available"
	case "reference_unavailable":
		return "A source of this message is not available"
	default:
		return strings.ReplaceAll(reason, "_", " ")
	}
}

func (r *Connection) messageContent(ctx context.Context, b *conversation.Block, parts []protocol.Block) error {
	var prose strings.Builder
	var notes, prompt []string
	for i, part := range parts {
		switch part.Kind {
		case protocol.BlockText:
			if b.Kind == conversation.BlockUser {
				prompt = append(prompt, part.Text)
			} else {
				prose.WriteString(part.Text)
			}
		case protocol.BlockImage, protocol.BlockAttachment:
			ref := part.Content
			if ref == nil {
				return runtimeContractViolation("item %s lacks attachment content", b.ID)
			}
			size, err := strconv.ParseInt(ref.Bytes, 10, 64)
			if err != nil {
				return fmt.Errorf("attachment size: %w", err)
			}
			id := fmt.Sprintf("%s:%d", b.ID, i)
			name := cmp.Or(part.Label, ref.Name, string(part.Kind))
			kind := protocol.InputAttachment
			if part.Kind == protocol.BlockImage {
				kind = protocol.InputImage
				data, err := r.readContent(ctx, ref)
				if err != nil {
					return err
				}
				b.Images = append(b.Images, conversation.InlineImage{ID: id, Name: name, MIMEType: ref.MediaType, Data: data})
			}
			if b.Kind == conversation.BlockUser {
				b.Attachments = append(b.Attachments, authoring.Attachment{ID: id, Name: name, MimeType: ref.MediaType, Kind: kind, Size: size})
			} else if part.Kind == protocol.BlockAttachment {
				notes = append(notes, name)
			}
		case protocol.BlockLink:
			notes = append(notes, part.Label+" · "+part.URL)
		case protocol.BlockExcerpt:
			notes = append(notes, part.Text)
		case protocol.BlockRestricted:
			notes = append(notes, withheld(part.Reason)+".")
		default:
			return runtimeContractViolation("unsupported block %q", part.Kind)
		}
	}
	if b.Kind == conversation.BlockUser {
		b.UserPrompt = strings.Join(prompt, "\n\n")
		prose.WriteString(b.UserPrompt)
	}
	if prose.Len() > 0 {
		notes = slices.Insert(notes, 0, prose.String())
	}
	b.Text = strings.Join(notes, "\n\n")
	return nil
}

func (r *Connection) projectTool(ctx context.Context, item protocol.Item) (conversation.ToolCall, error) {
	body := item.Body
	if body.Tool == nil || body.Target == nil {
		return conversation.ToolCall{}, errors.New("tool identity missing")
	}
	tool := conversation.ToolCall{
		Name: body.Tool.Name, Origin: body.Tool.Origin, Summary: body.Title, StartedAt: item.CreatedAt, FinishedAt: item.FinishedAt,
		ArgumentsJSON: bytes.Clone(body.Arguments),
	}
	if tool.Origin == protocol.ToolMCP {
		tool.Summary = conversation.ToolLabel(*body.Tool)
	}
	if !item.FinishedAt.IsZero() {
		tool.Duration = item.FinishedAt.Sub(item.CreatedAt)
	}
	switch item.State {
	case protocol.ItemOpen:
		tool.Status = conversation.ToolRunning
	case protocol.ItemSettled:
		tool.Status = conversation.ToolOK
	case protocol.ItemCanceled:
		tool.Status = conversation.ToolCanceled
	case protocol.ItemFailed:
		tool.Status = conversation.ToolError
		if body.Problem != nil && body.Problem.Code == protocol.ProblemOutcomeUnknown {
			tool.Status = conversation.ToolUnknown
		}
	default:
		return tool, runtimeContractViolation("unknown tool state %q", item.State)
	}
	summarizeToolArguments(&tool, *body.Target)
	tool.ResultJSON = bytes.Clone(body.Structured)
	if body.ResultRef != nil {
		data, err := r.readContent(ctx, body.ResultRef)
		if err != nil {
			return tool, err
		}
		tool.ResultJSON = data
	}
	if len(tool.ResultJSON) > 0 {
		if err := projectToolResult(&tool); err != nil {
			return tool, fmt.Errorf("project tool %q result: %w", tool.Name, err)
		}
	} else {
		var text []string
		for _, part := range body.Result {
			if part.Kind == protocol.BlockExcerpt {
				data, err := r.readContent(ctx, part.Content)
				if err != nil {
					return tool, err
				}
				text = append(text, string(data))
			} else {
				text = append(text, cmp.Or(part.Text, part.Reason))
			}
		}
		tool.Output = strings.Join(text, "\n")
	}
	for _, decision := range body.Decisions {
		if decision.Decision == string(protocol.DecisionDeny) {
			tool.Feedback = decision.Reason
		}
	}
	if problem := body.Problem; problem != nil {
		// The text a failed call returned is its problem.
		tool.Problem = problem.Clone()
		tool.Output, tool.FirstLine = "", 0
	}
	return tool, nil
}

const toolSummaryRuneLimit = 120

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit-1]) + "…"
}
