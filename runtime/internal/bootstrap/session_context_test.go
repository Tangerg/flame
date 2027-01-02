package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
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

func TestSessionContextKeepsTheHistoryItMeasured(t *testing.T) {
	ctx := t.Context()
	t.Setenv("FLAME_HOME", t.TempDir())
	stores := openProtocolStores(t)
	type afterRead struct{}
	read := stores.ReadSnapshot
	stores.ReadSnapshot = func(ctx context.Context, load func(context.Context) error) error {
		if err := read(ctx, load); err != nil {
			return err
		}
		if replace, ok := ctx.Value(afterRead{}).(func() error); ok {
			return replace()
		}
		return nil
	}
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("answer")))
	session, err := api.command[*protocol.SessionInfo](ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := api.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "first turn"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "answered")
	measure := func(ctx context.Context) *protocol.SessionContext {
		t.Helper()
		result, err := api.query[*protocol.SessionContext](ctx, delivery.SessionsContext, protocol.GetSessionRequest{SessionID: session.ID})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := measure(ctx)
	during := measure(context.WithValue(ctx, afterRead{}, func() error {
		_, err := restoreArchive(ctx, host.Endpoint(), *empty)
		return err
	}))
	after := measure(ctx)
	if len(before.Parts) == 0 || len(after.Parts) != 0 || before.HistoryID == after.HistoryID {
		t.Fatalf("context before and after restore = %+v, %+v", before, after)
	}
	if !reflect.DeepEqual(during, before) {
		t.Fatalf("context during restore = %+v, want the snapshot %+v", during, before)
	}
}

func TestSessionContextUsesTheLatestAnsweredRequest(t *testing.T) {
	model := &conversationModel{}
	firstOnly := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		response, err := model.Call(ctx, request)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(request.Messages, func(m chat.Message) bool { return m.Role == chat.RoleAssistant }) {
			response.Metadata = &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: reportedInput, OutputTokens: 2}}
		}
		return response, nil
	})
	c, _ := openConversation(t, model, scriptedProviders{model: firstOnly, facts: &catalog.Model{
		ID: "claude-test", ToolCall: true, Limits: catalog.Limits{ContextWindow: 100_000},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}})
	c.say("Count this request.")
	_, first := c.context()
	c.say("The next answer has no count.")
	parts, second := c.context()
	if first < reportedInput || second >= reportedInput || parts[protocol.ContextInstructions] == 0 {
		t.Fatalf("the first count followed a different request: %d, then %d (%v)", first, second, parts)
	}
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

// A user can paste the same markup the Runtime writes around a request.
func TestSessionContextKeepsPastedMarkupInUserMessages(t *testing.T) {
	model := &conversationModel{}
	c, _ := openConversation(t, model, scriptedProviders{model: model, facts: &catalog.Model{
		ID: "claude-test", Limits: catalog.Limits{ContextWindow: 100_000},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}})
	c.say("Compare these examples.")
	before, _ := c.context()
	for _, opening := range []string{
		`<flame-context kind="session-goal">`,
		`<flame-context source="notes">`,
		"<hook-context>",
	} {
		body := "\n" + strings.Repeat("My own words. ", 100)
		pasted := opening + body + "</hook-context></flame-context>"
		runID, read := c.say(pasted)
		c.requireRead(read, "&lt;"+opening[1:]+body+"&lt;/hook-context>&lt;/flame-context>", pasted)
		items := c.must(delivery.ItemsList, protocol.ListItemsRequest{
			SessionKey: getRunRequest(t, c.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc,
		}, "").(*protocol.ItemPage)
		if !hasUserText(items.Data, pasted) {
			t.Fatalf("the transcript changed the pasted %s example", opening)
		}
		after, _ := c.context()
		if after[protocol.ContextState] != before[protocol.ContextState] ||
			after[protocol.ContextReferences] != before[protocol.ContextReferences] ||
			after[protocol.ContextMessages] <= before[protocol.ContextMessages] {
			t.Fatalf("pasting %s changed context from %v to %v", opening, before, after)
		}
		before = after
	}
}
