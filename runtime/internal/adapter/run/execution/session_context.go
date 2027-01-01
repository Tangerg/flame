package execution

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"strings"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type interactionReader interface {
	LastInteraction(context.Context, identity.SessionID) (sessions.ModelCall, bool, error)
}

type conversationReader interface {
	View(context.Context, identity.SessionID) (conversation.View, error)
}

// SessionContextReader estimates what the next message of a Session sends along.
type SessionContextReader struct {
	calls         interactionReader
	conversations conversationReader
	models        modeladapter.ChatModels
}

func NewSessionContextReader(calls interactionReader, conversations conversationReader, chatModels modeladapter.ChatModels) (*SessionContextReader, error) {
	if err := dependency.Require("execution: session context", dependency.Set{
		"model calls": calls, "conversations": conversations, "chat models": chatModels,
	}); err != nil {
		return nil, err
	}
	return &SessionContextReader{calls: calls, conversations: conversations, models: chatModels}, nil
}

// Measure takes the conversation as it is now and everything around it from the
// last request. What the provider counted for that request corrects the estimate.
func (s *SessionContextReader) Measure(ctx context.Context, id identity.SessionID, selection flamemodel.Selection) (sessions.ContextEstimate, error) {
	view, err := s.conversations.View(ctx, id)
	if err != nil {
		return sessions.ContextEstimate{}, fmt.Errorf("execution: read conversation: %w", err)
	}
	last, found, err := s.calls.LastInteraction(ctx, id)
	if err != nil {
		return sessions.ContextEstimate{}, err
	}
	next, scale := make(contextWeights), 1.0
	var reserved *int64
	if found {
		var request chat.Request
		if err := json.Unmarshal([]byte(last.Exchange.Request.String()), &request); err != nil {
			return sessions.ContextEstimate{}, fmt.Errorf("execution: read model call %q: %w", last.ID, err)
		}
		sent := make(contextWeights)
		sent.addConversation(next.addSurroundings(&request))
		if last.Usage != nil && last.Usage.InputTokens > 0 {
			scale = float64(last.Usage.InputTokens) / float64(next.total()+sent.total())
		}
		if last.Selection.Provider() == selection.Provider() && last.Selection.Model() == selection.Model() {
			reserved = request.Options.MaxOutputTokens
		}
	}
	next.addConversation(view.Messages())
	estimate := sessions.ContextEstimate{Parts: next.parts(scale)}
	selected, err := s.models.ResolveChat(ctx, selection)
	if _, unavailable := errors.AsType[*models.SelectionError](err); unavailable {
		return estimate, nil
	}
	if err != nil {
		return sessions.ContextEstimate{}, err
	}
	budget, err := selected.TokenLimits().Budget(reserved)
	if err != nil {
		return sessions.ContextEstimate{}, err
	}
	estimate.Window, estimate.CompactsAt = selected.TokenLimits().Window(), budget.CompactsAt()
	return estimate, nil
}

// contextWeights are rough sizes in tokens. Only their proportions count once a
// provider has reported the size of a request.
type contextWeights map[sessions.ContextKind]int64

// Providers charge a picture by its dimensions. A screenshot costs about this.
const pictureTokens = 1_200

func (c contextWeights) addText(kind sessions.ContextKind, text string) {
	c[kind] += int64(flamemodel.EstimateTextTokens(text))
}

func (c contextWeights) total() int64 {
	var total int64
	for _, tokens := range c {
		total += tokens
	}
	return total
}

func (c contextWeights) parts(scale float64) []sessions.ContextPart {
	var parts []sessions.ContextPart
	for _, kind := range []sessions.ContextKind{
		sessions.ContextInstructions, sessions.ContextTools, sessions.ContextState, sessions.ContextSummary,
		sessions.ContextReferences, sessions.ContextMessages, sessions.ContextReplies, sessions.ContextToolResults,
	} {
		if tokens := int64(math.Round(float64(c[kind]) * scale)); tokens > 0 {
			parts = append(parts, sessions.ContextPart{Kind: kind, Tokens: tokens})
		}
	}
	return parts
}

// addSurroundings takes what Runtime puts around a conversation and returns the
// conversation itself.
func (c contextWeights) addSurroundings(request *chat.Request) []chat.Message {
	c.addText(sessions.ContextInstructions, request.Messages[0].Text())
	for index := range request.Tools {
		definition := &request.Tools[index]
		c.addText(sessions.ContextTools, definition.Name+definition.Description+string(definition.InputSchema.JSON()))
	}
	messages := request.Messages[1:]
	for len(messages) > 0 {
		text := messages[len(messages)-1].Text()
		if !strings.HasPrefix(text, runtimeContextTag) {
			break
		}
		kind := sessions.ContextState
		if strings.HasPrefix(text, RuntimeContextOpening(RuntimeContextDeferredTools)) {
			kind = sessions.ContextTools
		}
		c.addText(kind, text)
		messages = messages[:len(messages)-1]
	}
	return messages
}

func (c contextWeights) addConversation(messages []chat.Message) {
	for index := range messages {
		message := &messages[index]
		switch message.Role {
		case chat.RoleSystem:
			c.addText(sessions.ContextSummary, message.Text())
		case chat.RoleUser:
			c.addParts(sessions.ContextMessages, message.Parts)
		case chat.RoleAssistant:
			c.addParts(sessions.ContextReplies, message.Parts)
		case chat.RoleTool:
			c.addParts(sessions.ContextToolResults, message.Parts)
		}
	}
}

func (c contextWeights) addParts(kind sessions.ContextKind, parts []chat.Part) {
	for index := range parts {
		part := &parts[index]
		switch {
		case part.Media != nil:
			c[kind] += pictureTokens
		case part.ToolCall != nil:
			c.addText(kind, part.ToolCall.Name+part.ToolCall.Arguments)
		case part.ToolResult != nil:
			c.addOutput(kind, part.ToolResult.Output)
		case part.Discovery != nil:
			c.addText(sessions.ContextTools, string(part.Discovery.Wire))
		case kind == sessions.ContextMessages && isAddedContext(part.Text):
			c.addText(sessions.ContextReferences, part.Text)
		default:
			c.addText(kind, part.Text)
		}
	}
}

func (c contextWeights) addOutput(kind sessions.ContextKind, output toolcontract.Output) {
	if len(output.Content) == 0 {
		c.addText(kind, string(output.Details))
	}
	for index := range output.Content {
		if output.Content[index].Media != nil {
			c[kind] += pictureTokens
		} else {
			c.addText(kind, output.Content[index].Text)
		}
	}
}
