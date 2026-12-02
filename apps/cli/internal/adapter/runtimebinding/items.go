package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) ReadRunTranscript(ctx context.Context, runID string) ([]conversation.Block, error) {
	request := protocol.ListItemsRequest{
		Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: runID},
		Order: protocol.ItemOrderAsc,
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
			block, err := projectItem(item)
			if err != nil {
				return nil, runtimeContractViolation("list run items: %v", err)
			}
			blocks = append(blocks, block)
		}
	}
	return blocks, nil
}

func (r *Connection) RecentAssistantReplies(ctx context.Context, sessionID string) iter.Seq2[conversation.Block, error] {
	request := protocol.ListItemsRequest{
		Scope: protocol.ItemListScope{Type: protocol.ItemScopeSession, SessionID: sessionID},
		Order: protocol.ItemOrderDesc,
	}
	return func(yield func(conversation.Block, error) bool) {
		for page, err := range r.itemPages(ctx, request) {
			if err != nil {
				yield(conversation.Block{}, err)
				return
			}
			for _, item := range page.Data {
				if item.Type != protocol.ItemTypeAgentMessage {
					continue
				}
				reply, err := projectItem(item)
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

func (r *Connection) itemPages(ctx context.Context, first protocol.ListItemsRequest) iter.Seq2[*protocol.ListItemsResponse, error] {
	return func(yield func(*protocol.ListItemsResponse, error) bool) {
		request := first
		for {
			page, err := r.readItemPage(ctx, request)
			if !yield(page, err) || err != nil || page.NextCursor == "" {
				return
			}
			request.Cursor = page.NextCursor
		}
	}
}

func (r *Connection) readItemPage(ctx context.Context, request protocol.ListItemsRequest) (*protocol.ListItemsResponse, error) {
	page, err := r.client.ListItems(ctx, request, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	if page == nil {
		return nil, runtimeContractViolation("list items returned a nil page")
	}
	if err := validateContinuationCursor("list items", request.Cursor, page.NextCursor); err != nil {
		return nil, err
	}
	return page, nil
}

func projectItem(value protocol.Item) (conversation.Block, error) {
	projection := itemProjection{
		source: value,
		block: conversation.Block{
			ID: value.ID, RunID: value.RunID, Status: conversation.BlockStatus(value.Status), CreatedAt: value.CreatedAt,
		},
	}
	if err := projection.project(); err != nil {
		return conversation.Block{}, err
	}
	if err := validateProjectedBlock(projection.block); err != nil {
		return conversation.Block{}, fmt.Errorf("runtime item %s: %w", value.ID, err)
	}
	return projection.block, nil
}

type itemProjection struct {
	source protocol.Item
	block  conversation.Block
}

func (i *itemProjection) project() error {
	switch i.source.Type {
	case protocol.ItemTypeUserMessage:
		i.block.Kind = conversation.BlockUser
		return i.projectMessage()
	case protocol.ItemTypeAgentMessage:
		i.block.Kind = conversation.BlockAssistant
		return i.projectMessage()
	case protocol.ItemTypeReasoning:
		i.block.Kind = conversation.BlockReasoning
		i.block.Text = i.source.Text
		i.block.Redacted = i.source.Redacted
		if i.block.Redacted && strings.TrimSpace(i.block.Text) == "" {
			i.block.Text = "Reasoning redacted by provider."
		}
	case protocol.ItemTypeQuestion:
		i.block.Kind = conversation.BlockQuestion
		question, err := projectQuestion(i.source.RunID, i.source.ID, i.source.Question)
		if err != nil {
			return err
		}
		i.block.Question = &question
	case protocol.ItemTypeToolCall:
		i.block.Kind = conversation.BlockTool
		tool, err := projectTool(toolProjection{
			invocation: i.source.Tool,
			status:     i.source.Status, safety: i.source.SafetyClass,
			startedAt: i.source.StartedAt, finishedAt: i.source.FinishedAt,
			durationMillis: i.source.DurationMillis, problem: i.source.Error,
		})
		if err != nil {
			return fmt.Errorf("item %s: %w", i.source.ID, err)
		}
		i.block.Tool = &tool
	case protocol.ItemTypeCompaction:
		return i.projectCompaction()
	default:
		return fmt.Errorf("item %s has unsupported type %q", i.source.ID, i.source.Type)
	}
	return nil
}

func (i *itemProjection) projectMessage() error {
	content, err := projectMessageContent(i.source.ID, i.block.Kind, i.source.Content)
	if err != nil {
		return err
	}
	i.block.Text, i.block.Images = content.text, content.images
	if i.block.Kind == conversation.BlockUser {
		i.block.Attachments = content.attachments
	}
	return nil
}

func (i *itemProjection) projectCompaction() error {
	if strings.TrimSpace(i.source.Summary) == "" {
		return fmt.Errorf("item %s has an empty compaction summary", i.source.ID)
	}
	if i.source.Summary != strings.TrimSpace(i.source.Summary) {
		return fmt.Errorf("item %s has a non-canonical compaction summary", i.source.ID)
	}
	i.block.Kind = conversation.BlockNotice
	i.block.Text = i.source.Summary
	i.block.DroppedMessages = i.source.DroppedMessages
	return nil
}

func validateProjectedBlock(block conversation.Block) error {
	event := conversation.Event(conversation.BlockCompleted{Block: block})
	if block.Status == conversation.BlockStatusRunning {
		event = conversation.BlockStarted{Block: block}
	}
	return conversation.ValidateEvent(event)
}

func projectQuestion(runID, itemID string, value *protocol.Question) (conversation.Question, error) {
	if value == nil {
		return conversation.Question{}, fmt.Errorf("question item %s has no payload", itemID)
	}
	question := conversation.Question{
		RunID: runID, ItemID: itemID, Fields: make([]conversation.QuestionField, 0, len(value.Fields)),
		Answers: conversation.CloneAnswers(value.Answers),
	}
	for _, field := range value.Fields {
		projected := conversation.QuestionField{
			Prompt: field.Prompt, Header: field.Header, AllowCustom: field.AllowCustom,
			Options: slices.Clone(field.Options),
		}
		switch field.Type {
		case protocol.QuestionFieldText:
			projected.Kind = conversation.QuestionText
		case protocol.QuestionFieldChoice:
			if field.Multiple {
				projected.Kind = conversation.QuestionMulti
			} else {
				projected.Kind = conversation.QuestionSingle
			}
		default:
			return conversation.Question{}, fmt.Errorf("question item %s has unsupported field type %q", itemID, field.Type)
		}
		question.Fields = append(question.Fields, projected)
	}
	for _, field := range question.Fields {
		if strings.TrimSpace(field.Header) != "" {
			question.Title = field.Header
			break
		}
	}
	if question.Title == "" {
		question.Title = "Question"
	}
	if err := question.Validate(); err != nil {
		return conversation.Question{}, err
	}
	return question, nil
}

type toolProjection struct {
	invocation     *protocol.ToolInvocation
	status         protocol.ItemStatus
	safety         protocol.SafetyClass
	startedAt      time.Time
	finishedAt     time.Time
	durationMillis *int64
	problem        *protocol.ProblemData
}

func projectTool(projection toolProjection) (conversation.ToolCall, error) {
	value := projection.invocation
	if value == nil {
		return conversation.ToolCall{}, errors.New("tool payload is absent")
	}
	argumentsJSON, err := encodeProjection(value.Arguments)
	if err != nil {
		return conversation.ToolCall{}, fmt.Errorf("encode tool arguments: %w", err)
	}
	tool := conversation.ToolCall{
		Kind: value.Category, Name: value.Name, Summary: value.Name,
		Safety:    projection.safety,
		StartedAt: projection.startedAt, FinishedAt: projection.finishedAt,
	}
	tool.ArgumentsJSON = argumentsJSON
	tool.ArgumentsText = value.ArgumentsText
	summarizeToolArguments(&tool)
	if value.Result != nil {
		resultJSON, err := encodeProjection(value.Result)
		if err != nil {
			return conversation.ToolCall{}, fmt.Errorf("encode tool result: %w", err)
		}
		tool.ResultJSON = resultJSON
		if err := projectToolResult(&tool); err != nil {
			return conversation.ToolCall{}, fmt.Errorf("project tool %q result: %w", value.Name, err)
		}
	}
	if projection.problem != nil {
		tool.Problem = failure.Clone(projection.problem)
	}
	if projection.durationMillis != nil {
		tool.Duration = time.Duration(*projection.durationMillis) * time.Millisecond
	}
	if tool.Status, err = projection.toolStatus(); err != nil {
		return conversation.ToolCall{}, err
	}
	if projection.problem != nil && strings.TrimSpace(projection.problem.Detail) != "" {
		tool.Output = projection.problem.Detail
	}
	if err := tool.Validate(); err != nil {
		return conversation.ToolCall{}, err
	}
	return tool, nil
}

func (p toolProjection) toolStatus() (conversation.ToolStatus, error) {
	switch p.status {
	case protocol.ItemStatusRunning:
		return conversation.ToolRunning, nil
	case protocol.ItemStatusCompleted:
		return conversation.ToolOK, nil
	case protocol.ItemStatusIncomplete:
		if p.problem != nil && (p.problem.Type == protocol.ProblemDeniedByUser ||
			p.problem.Type == protocol.ProblemChildRunCanceled || p.problem.Type == protocol.ProblemToolCanceled) {
			return conversation.ToolCanceled, nil
		}
		return conversation.ToolError, nil
	default:
		return "", fmt.Errorf("tool status %q is unsupported", p.status)
	}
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
