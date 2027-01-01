package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

// The provider counts far more than the request has words.
const reportedInput = 60_000

type meteredModel struct{ *conversationModel }

func (m meteredModel) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	response, err := m.conversationModel.Call(ctx, request)
	if err != nil {
		return nil, err
	}
	if !isCompactionRequest(request) && toolResultNamed(request, string(builtin.Read)) == nil && strings.Contains(m.read, "Read the log.") {
		response = toolCallResponse(chat.ToolCall{ID: "read_log", Name: string(builtin.Read), Arguments: `{"path":"server.log"}`})
	}
	// A provider that signs the reasoning wants the whole message back.
	response.Message.Parts = slices.Insert(response.Message.Parts, 0, chat.NewReasoningPart("The log will tell.", []byte("signature")))
	response.Metadata = &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: reportedInput, OutputTokens: 3}}
	return response, nil
}

func (c *conversation) context() (sizes map[protocol.ContextKind]int, total int) {
	c.t.Helper()
	context := c.must(delivery.SessionsContext, protocol.GetSessionRequest{SessionID: c.sessionID}, "").(*protocol.SessionContext)
	if context.Window != "100000" || context.CompactsAt != "80000" {
		c.t.Fatalf("the limits of the model are %q and %q", context.Window, context.CompactsAt)
	}
	sizes = make(map[protocol.ContextKind]int)
	for _, part := range context.Parts {
		tokens, err := strconv.Atoi(part.Tokens)
		if err != nil || tokens <= 0 {
			c.t.Fatalf("%s takes %q tokens", part.Kind, part.Tokens)
		}
		sizes[part.Kind] = tokens
		total += tokens
	}
	return sizes, total
}

func TestSessionContextFollowsTheConversation(t *testing.T) {
	model := &conversationModel{}
	c, cfg := openConversation(t, model, scriptedProviders{model: meteredModel{model}, facts: &catalog.Model{
		ID: "claude-test", ToolCall: true, Limits: catalog.Limits{ContextWindow: 100_000},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}})
	if err := os.WriteFile(filepath.Join(cfg.defaultWorkspacePath, "server.log"), []byte(strings.Repeat("accepted one connection\n", 400)), 0o600); err != nil {
		t.Fatal(err)
	}
	if sizes, _ := c.context(); len(sizes) != 0 {
		t.Fatalf("a Session without messages sends %v", sizes)
	}

	c.say("When do we ship?")
	before, total := c.context()
	if before[protocol.ContextInstructions] == 0 || before[protocol.ContextTools] == 0 || before[protocol.ContextToolResults] != 0 {
		t.Fatalf("the first answer leaves %v", before)
	}
	if answer := before[protocol.ContextReplies]; answer == 0 || total < reportedInput || total > reportedInput+2*answer {
		t.Fatalf("the provider counted %d tokens and the answer takes %d, but the next message sends %d", reportedInput, answer, total)
	}

	c.say("Read the log.")
	read, readTotal := c.context()
	if read[protocol.ContextToolResults] <= read[protocol.ContextMessages]+read[protocol.ContextReplies] {
		t.Fatalf("the file that was read does not show: %v", read)
	}

	_, watch := c.startCompaction(c.compaction(""), "compact")
	awaitBoundary(t, watch, "compaction")
	after, compacted := c.context()
	if compacted >= readTotal || after[protocol.ContextSummary] == 0 {
		t.Fatalf("the compaction turned %v into %v", read, after)
	}
	for _, kind := range []protocol.ContextKind{protocol.ContextMessages, protocol.ContextReplies, protocol.ContextToolResults} {
		if after[kind] != 0 {
			t.Fatalf("%s is still sent after the compaction: %v", kind, after)
		}
	}
	if after[protocol.ContextInstructions] != read[protocol.ContextInstructions] || after[protocol.ContextTools] != read[protocol.ContextTools] {
		t.Fatalf("the compaction changed what surrounds the conversation from %v to %v", read, after)
	}
}
