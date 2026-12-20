package runtimebinding

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

const (
	coldTailRootInput  = "Prove a snapshot tail with overlapping child runs."
	coldTailPreview    = "Write the split preview."
	coldTailSpawner    = "Start a nested run after attachment."
	coldTailNested     = "Finish the nested run."
	coldTailFirstText  = "preview before attachment "
	coldTailSecondText = "preview after nested start"
	coldTailPreviewID  = "preview"
	coldTailSpawnerID  = "spawn"
	coldTailNestedID   = "nested"
	coldTailModel      = "deepseek-chat"
)

func TestRecoveredChildPreviewSurvivesAnUnrelatedChildStart(t *testing.T) {
	configureIntegrationRuntime(t)
	fixtureCtx, stop := context.WithCancel(t.Context())
	defer stop()
	allowNested, allowPreviewTail := make(chan struct{}), make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if err := serveOverlappingChildren(fixtureCtx, w, request, allowNested, allowPreviewTail); err != nil && fixtureCtx.Err() == nil {
			t.Error(err)
		}
	}))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", coldTailModel)
	t.Setenv("FLAME_BASEURL", provider.URL)
	workspace := disttest.TempDirectory(t)
	connection := openIntegrationRuntime(t, disttest.TempDirectory(t))
	session, err := connection.CreateSession(fixtureCtx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(fixtureCtx, 45*time.Second)
	defer cancel()
	initial, err := connection.ObserveSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	command := testStartRequest(t, connection, session.ID, coldTailRootInput)
	command.Options = authoring.RunOptions{Provider: "deepseek", Model: coldTailModel}
	opened, err := connection.StartRun(ctx, command)
	if err != nil {
		t.Fatalf("open root run: %v (context cause: %v)", err, context.Cause(ctx))
	}
	next, stop := iter.Pull2(initial.Updates)
	defer stop()
	var previewRun, previewBlock, previewID string
	for {
		event, err, ok := next()
		if !ok {
			t.Fatal("session ended before the first preview")
		}
		if err != nil {
			t.Fatal(err)
		}
		if delta := event.Preview; delta != nil && delta.Text == coldTailFirstText {
			previewRun, previewBlock, previewID = delta.RunID, delta.ItemID, delta.PreviewID
			break
		}
	}
	if previewRun == "" || previewRun == opened.RunID {
		t.Fatalf("fixture did not open a transient child preview: %q / %q", previewRun, previewBlock)
	}
	recovered, err := connection.ObserveSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if root, ok := recovered.Snapshot.ActiveRun(); !ok || root.Status != protocol.RunStatusRunning || slices.ContainsFunc(recovered.Snapshot.Transcript, func(block conversation.Block) bool {
		return block.ID == previewBlock
	}) {
		t.Fatalf("the snapshot did not cut through the transient preview: %+v", recovered.Snapshot)
	}
	projection := conversation.New()
	if err := projection.RestoreSnapshot(recovered.Snapshot); err != nil {
		t.Fatal(err)
	}
	close(allowNested)
	var observedPrefix string
	nestedStarted := false
	for event, err := range recovered.Updates {
		if err != nil {
			t.Fatal(err)
		}
		if delta := event.Preview; delta != nil && delta.RunID == previewRun && delta.ItemID == previewBlock {
			if delta.PreviewID != previewID || delta.Offset != fmt.Sprint(len(observedPrefix)) {
				t.Fatalf("late subscriber received a preview suffix without its prefix: %+v", delta)
			}
			observedPrefix += delta.Text
			if !strings.HasPrefix(coldTailFirstText+coldTailSecondText, observedPrefix) {
				t.Fatalf("late preview = %q", observedPrefix)
			}
		}
		if event.Snapshot == nil {
			continue
		}
		if err := projection.RestoreSnapshot(*event.Snapshot); err != nil {
			t.Fatal(err)
		}
		for _, run := range event.Snapshot.Runs {
			if !run.Lineage.IsRoot() && run.Lineage.ParentRunID() != opened.RunID && !nestedStarted {
				nestedStarted = true
				close(allowPreviewTail)
			}
		}
		if projection.Phase() == conversation.Idle {
			break
		}

	}
	if observedPrefix != coldTailFirstText+coldTailSecondText {
		t.Fatalf("recovered preview lost its prefix or continuation: %q", observedPrefix)
	}
	if !nestedStarted || projection.Outcome().Status != runoutcome.Completed {
		t.Fatalf("nestedStarted=%t, root=%+v", nestedStarted, projection.Outcome())
	}
	for {
		event, err, ok := next()
		if err != nil || !ok {
			t.Fatalf("lost active preview: %v", err)
		}
		if end := event.PreviewEnd; end != nil && end.PreviewID == previewID {
			t.Fatal("preview ended before its tail")
		}
		if part := event.Preview; part != nil && part.PreviewID == previewID {
			if part.RunID != previewRun || part.ItemID != previewBlock || part.Text != coldTailSecondText || part.Offset != fmt.Sprint(len(coldTailFirstText)) {
				t.Fatalf("unexpected continuation: %+v", part)
			}
			break
		}
	}
	if !slices.ContainsFunc(projection.Blocks(), func(block conversation.Block) bool {
		return block.RunID == previewRun && block.ID == previewBlock && block.Text == coldTailFirstText+coldTailSecondText
	}) {
		t.Fatal("original completed child preview is missing")
	}
}

func serveOverlappingChildren(ctx context.Context, w http.ResponseWriter, request *http.Request, allowNested, allowPreviewTail <-chan struct{}) error {
	var in struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Role       string         `json:"role"`
			Content    jsontext.Value `json:"content"`
			ToolCallID string         `json:"tool_call_id"`
		} `json:"messages"`
	}
	if err := json.UnmarshalRead(request.Body, &in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return err
	}
	for _, message := range slices.Backward(in.Messages) {
		switch {
		case message.Role == "tool" && (message.ToolCallID == coldTailPreviewID || message.ToolCallID == coldTailSpawnerID || message.ToolCallID == coldTailNestedID):
			return writeColdTailCompletion(w, in.Stream, "done", nil)
		case message.Role != "user":
			continue
		case strings.Contains(string(message.Content), coldTailPreview):
			return streamColdTailPreview(ctx, w, request, in.Stream, allowPreviewTail)
		case strings.Contains(string(message.Content), coldTailSpawner):
			if !waitForColdTailRelease(ctx, request, allowNested) {
				return nil
			}
			return writeColdTailCompletion(w, in.Stream, "", []coldTailToolCall{delegatedColdTailCall(0, coldTailNestedID, coldTailNested)})
		case strings.Contains(string(message.Content), coldTailNested):
			return writeColdTailCompletion(w, in.Stream, "nested completed", nil)
		case strings.Contains(string(message.Content), coldTailRootInput):
			return writeColdTailCompletion(w, in.Stream, "", []coldTailToolCall{
				delegatedColdTailCall(0, coldTailPreviewID, coldTailPreview), delegatedColdTailCall(1, coldTailSpawnerID, coldTailSpawner),
			})
		}
	}
	return writeColdTailCompletion(w, in.Stream, "ok", nil)
}

// streamColdTailPreview streams the preview child's first text, then holds its
// tail until the test releases it.
func streamColdTailPreview(ctx context.Context, w http.ResponseWriter, request *http.Request, stream bool, allowTail <-chan struct{}) error {
	if !stream {
		http.Error(w, "expected a streaming preview", http.StatusBadRequest)
		return errors.New("the preview provider was called without streaming")
	}
	if err := writeColdTailChunk(w, true, coldTailDelta{Role: "assistant", Content: coldTailFirstText}, nil); err != nil {
		return err
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		return err
	}
	if !waitForColdTailRelease(ctx, request, allowTail) {
		return nil
	}
	finish := "stop"
	if err := writeColdTailChunk(w, true, coldTailDelta{Content: coldTailSecondText}, &finish); err != nil {
		return err
	}
	_, err := fmt.Fprint(w, "data: [DONE]\n\n")
	return err
}

// waitForColdTailRelease reports whether the test released the gate before the
// Runtime abandoned the request or the scenario ended.
func waitForColdTailRelease(ctx context.Context, request *http.Request, gate <-chan struct{}) bool {
	select {
	case <-gate:
		return true
	case <-request.Context().Done():
		return false
	case <-ctx.Done():
		return false
	}
}

type coldTailToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func delegatedColdTailCall(index int, id, instruction string) coldTailToolCall {
	call := coldTailToolCall{Index: index, ID: id, Type: "function"}
	call.Function.Name = "delegate_task"
	call.Function.Arguments = fmt.Sprintf(`{"summary":%q,"instructions":%q}`, id, instruction)
	return call
}

type coldTailDelta struct {
	Role      string             `json:"role,omitempty"`
	Content   string             `json:"content,omitempty"`
	ToolCalls []coldTailToolCall `json:"tool_calls,omitempty"`
}

func writeColdTailCompletion(w http.ResponseWriter, stream bool, content string, calls []coldTailToolCall) error {
	finish := "stop"
	if len(calls) != 0 {
		finish = "tool_calls"
	}
	if err := writeColdTailChunk(w, stream, coldTailDelta{Role: "assistant", Content: content, ToolCalls: calls}, &finish); err != nil {
		return err
	}
	if stream {
		_, err := fmt.Fprint(w, "data: [DONE]\n\n")
		return err
	}
	return nil
}

func writeColdTailChunk(w http.ResponseWriter, stream bool, delta coldTailDelta, finish *string) error {
	type choice struct {
		Index        int            `json:"index"`
		Delta        *coldTailDelta `json:"delta,omitempty"`
		Message      *coldTailDelta `json:"message,omitempty"`
		FinishReason *string        `json:"finish_reason"`
	}
	out := struct {
		ID      string         `json:"id"`
		Object  string         `json:"object"`
		Created int            `json:"created"`
		Model   string         `json:"model"`
		Choices []choice       `json:"choices"`
		Usage   jsontext.Value `json:"usage,omitempty"`
	}{ID: "chatcmpl_cold_tail", Created: 1, Model: coldTailModel, Choices: []choice{{FinishReason: finish}}}
	if finish != nil {
		out.Usage = jsontext.Value(`{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}`)
	}
	if !stream {
		out.Object = "chat.completion"
		out.Choices[0].Message = &delta
		w.Header().Set("Content-Type", "application/json")
		return json.MarshalWrite(w, out)
	}
	out.Object = "chat.completion.chunk"
	out.Choices[0].Delta = &delta
	w.Header().Set("Content-Type", "text/event-stream")
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", data)
	return err
}
