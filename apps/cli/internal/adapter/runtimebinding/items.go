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

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/dustin/go-humanize"
)

func (c *Connection) ReadRunTranscript(ctx context.Context, key protocol.SessionKey, runID string) ([]conversation.Block, error) {
	request := protocol.ListItemsRequest{
		SessionKey: key, RunID: runID,
		IncludeChildren: new(false),
		PageQuery:       protocol.PageQuery{Limit: &c.discovery.Limits.PageSize},
		Order:           protocol.ItemOrderAsc,
	}
	var blocks []conversation.Block
	for page, err := range c.itemPages(ctx, request) {
		if err != nil {
			return nil, err
		}
		for _, item := range page.Data {
			if item.RunID != runID {
				return nil, runtimeContractViolation("list items for run %q returned item %q from %q", runID, item.ID, item.RunID)
			}
			if err := c.resolveItemBody(ctx, &item); err != nil {
				return nil, err
			}
			block, err := c.projectItem(ctx, item)
			if err != nil {
				return nil, runtimeContractViolation("list run items: %v", err)
			}
			blocks = append(blocks, block)
		}
	}
	return blocks, nil
}

// ReadOpeningPrompts returns the start of the prompt that opened each root Run.
// A Run that Runtime opened by itself has none.
func (c *Connection) ReadOpeningPrompts(ctx context.Context, key protocol.SessionKey) (conversation.OpeningPrompts, error) {
	request := protocol.ListItemsRequest{
		SessionKey: key, IncludeChildren: new(false), Kind: []protocol.ItemKind{protocol.ItemUser},
		PageQuery: protocol.PageQuery{Limit: &c.discovery.Limits.PageSize}, Order: protocol.ItemOrderDesc,
	}
	prompts := make(conversation.OpeningPrompts)
	for page, err := range c.itemPages(ctx, request) {
		if err != nil {
			return nil, err
		}
		for i := range page.Data {
			if err := c.resolveItemBody(ctx, &page.Data[i]); err != nil {
				return nil, err
			}
		}
		prompts.Include(page.Data)
	}
	return prompts, nil
}

func (c *Connection) RecentAssistantReplies(ctx context.Context, key protocol.SessionKey) iter.Seq2[conversation.Block, error] {
	request := protocol.ListItemsRequest{
		SessionKey: key, IncludeChildren: new(false), Kind: []protocol.ItemKind{protocol.ItemAssistant},
		Order: protocol.ItemOrderDesc,
	}
	return func(yield func(conversation.Block, error) bool) {
		for page, err := range c.itemPages(ctx, request) {
			if err != nil {
				yield(conversation.Block{}, err)
				return
			}
			for _, item := range page.Data {
				if item.Kind != protocol.ItemAssistant || item.State != protocol.ItemSettled {
					continue
				}
				if err := c.resolveItemBody(ctx, &item); err != nil {
					yield(conversation.Block{}, err)
					return
				}
				if item.Body.Phase != protocol.MessagePhaseFinalAnswer {
					continue
				}
				reply, err := c.projectItem(ctx, item)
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

func (c *Connection) itemPages(ctx context.Context, first protocol.ListItemsRequest) iter.Seq2[*protocol.ItemPage, error] {
	return func(yield func(*protocol.ItemPage, error) bool) {
		request := first
		pages := pagination.FromCursor(request.Cursor)
		for {
			request.Cursor = pages.Cursor()
			page, err := c.readItemPage(ctx, request, &pages)
			if !yield(page, err) || err != nil || page.NextCursor == "" {
				return
			}
		}
	}
}

func (c *Connection) readItemPage(ctx context.Context, request protocol.ListItemsRequest, pages *pagination.Traversal) (*protocol.ItemPage, error) {
	page, err := c.client.ListItems(ctx, request)
	if err != nil {
		return nil, classifyError(err)
	}
	if err := pages.Advance(page.NextCursor); err != nil {
		return nil, runtimeContractViolation("list items: %v", err)
	}
	return page, nil
}

func (c *Connection) resolveItemBody(ctx context.Context, item *protocol.Item) error {
	if item.Body.Type == protocol.BodyDeferred {
		data, err := c.readContent(ctx, item.Body.Content)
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

func (c *Connection) projectItem(ctx context.Context, item protocol.Item) (conversation.Block, error) {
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
		if err := c.messageContent(ctx, &b, body.Blocks); err != nil {
			return conversation.Block{}, err
		}
	case protocol.BodyTool:
		tool, err := c.projectTool(ctx, item)
		if err != nil {
			return conversation.Block{}, err
		}
		for i, part := range body.Result {
			if part.Kind != protocol.BlockImage {
				continue
			}
			image, err := c.inlineImage(ctx, item.ID, i, part)
			if err != nil {
				return conversation.Block{}, err
			}
			b.Images = append(b.Images, image)
		}
		b.Kind, b.Tool, b.CreatedAt = conversation.BlockTool, &tool, time.Time{}
		b.Status = tool.Status.BlockStatus()
	case protocol.BodyQuestion, protocol.BodyPlanReview:
		record := questionRecord(item)
		if err := record.Validate(); err != nil {
			return conversation.Block{}, fmt.Errorf("project item %s: %w", item.ID, err)
		}
		b.Kind, b.Record = conversation.BlockQuestion, &record
		if item.State == protocol.ItemOpen {
			b.Status = conversation.BlockStatusRunning
		}
	case protocol.BodyCompaction:
		b.Kind, b.Title, b.Text = conversation.BlockNotice, "Context compacted", body.Summary
	case protocol.BodyRestricted:
		b.Kind, b.Title = conversation.BlockNotice, "The agent called a tool that is not available"
	default:
		return conversation.Block{}, runtimeContractViolation("unsupported item body %q", body.Type)
	}
	return b, nil
}

func (c *Connection) messageContent(ctx context.Context, b *conversation.Block, parts []protocol.Block) error {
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
			name := mediaName(part)
			kind := protocol.InputAttachment
			if part.Kind == protocol.BlockImage {
				kind = protocol.InputImage
				image, err := c.inlineImage(ctx, b.ID, i, part)
				if err != nil {
					return err
				}
				b.Images = append(b.Images, image)
			}
			if b.Kind == conversation.BlockUser {
				attachment := authoring.Attachment{ID: mediaID(b.ID, i), Name: name, MIMEType: ref.MediaType, Kind: kind, Size: size}
				if err := attachment.Validate(); err != nil {
					return fmt.Errorf("item %s attachment %d: %w", b.ID, i+1, err)
				}
				b.Attachments = append(b.Attachments, attachment)
			} else if part.Kind == protocol.BlockAttachment {
				notes = append(notes, name)
			}
		case protocol.BlockLink:
			notes = append(notes, part.Label+" · "+part.URL)
		case protocol.BlockExcerpt:
			notes = append(notes, part.Text)
		case protocol.BlockRestricted:
			notes = append(notes, "A source of this message is not available.")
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

func mediaID(itemID string, part int) string { return fmt.Sprintf("%s:%d", itemID, part) }

func mediaName(part protocol.Block) string {
	return cmp.Or(part.Label, part.Content.Name, string(part.Kind))
}

func (c *Connection) inlineImage(ctx context.Context, itemID string, index int, part protocol.Block) (conversation.InlineImage, error) {
	data, err := c.readContent(ctx, part.Content)
	if err != nil {
		return conversation.InlineImage{}, err
	}
	image := conversation.InlineImage{ID: mediaID(itemID, index), Name: mediaName(part), MIMEType: part.Content.MediaType, Data: data}
	if err := image.Validate(); err != nil {
		return conversation.InlineImage{}, fmt.Errorf("item %s image %d: %w", itemID, index+1, err)
	}
	return image, nil
}

func (c *Connection) projectTool(ctx context.Context, item protocol.Item) (conversation.ToolCall, error) {
	body := item.Body
	if body.Tool == nil || body.Target == nil {
		return conversation.ToolCall{}, errors.New("tool identity missing")
	}
	tool := conversation.ToolCall{
		Name: body.Tool.Name, Origin: body.Tool.Origin, Summary: body.Title, StartedAt: item.CreatedAt, FinishedAt: item.FinishedAt,
		ArgumentsJSON: bytes.Clone(body.Arguments),
	}
	if len(body.EditedArguments) > 0 {
		tool.ArgumentsJSON, tool.ProposedJSON = bytes.Clone(body.EditedArguments), tool.ArgumentsJSON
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
	if body.ResultRef == nil {
		tool.ResultJSON = bytes.Clone(body.Structured)
	} else {
		data, err := c.readContent(ctx, body.ResultRef)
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
			switch part.Kind {
			case protocol.BlockExcerpt:
				data, err := c.readContent(ctx, part.Content)
				if err != nil {
					return tool, err
				}
				text = append(text, string(data))
			case protocol.BlockImage, protocol.BlockAttachment:
				size, err := strconv.ParseUint(part.Content.Bytes, 10, 64)
				if err != nil {
					return tool, fmt.Errorf("size of %s: %w", mediaName(part), err)
				}
				text = append(text, fmt.Sprintf("@ %s (%s, %s)", mediaName(part), part.Content.MediaType, humanize.IBytes(size)))
			default:
				text = append(text, part.Text)
			}
		}
		tool.Output = strings.Join(text, "\n")
	}
	if resolution := body.Resolution; resolution != nil && resolution.Decision == protocol.DecisionDeny {
		tool.Feedback = resolution.Reason
	}
	tool.Problem = body.Problem.Clone()
	return tool, tool.Validate()
}
