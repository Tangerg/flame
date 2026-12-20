package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestOffloadedToolResultCommitsWithItsItem(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "original checkout")
	body := strings.Repeat("中", 7000)
	if err := os.WriteFile(filepath.Join(source, "large.txt"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	probe, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = probe.Close() })
	var sessionID atomic.Value
	var detachedBody atomic.Bool
	watchDetachedToolBodies(stores, probe, &sessionID, &detachedBody)
	var paging offloadedResultPaging
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		call := chat.ToolCall{ID: "read_original", Name: string(builtin.Read), Arguments: `{"path":"large.txt"}`}
		for _, message := range slices.Backward(request.Messages) {
			for _, part := range slices.Backward(message.Parts) {
				if part.ToolResult == nil {
					continue
				}
				text, _ := part.ToolResult.Output.Text()
				switch part.ToolResult.Name {
				case string(builtin.ReadToolResult):
					next, err := paging.advance(*part.ToolResult, text)
					if err != nil {
						t.Error(err)
						return nil, err
					}
					if next.ID == "" {
						return completedTextResponse("The file was read."), nil
					}
					call = next
				case string(builtin.Read):
					_, marker, found := strings.Cut(text, `"result_id":"`)
					id, _, closed := strings.Cut(marker, `"`)
					if !found || !closed || strings.Contains(text, body) {
						return nil, fmt.Errorf("model did not receive a bounded preview with a result ID")
					}
					resultID, err := transcript.ParseToolResultID(id)
					if err != nil {
						return nil, err
					}
					original, found, err := stores.ToolResults.Fetch(ctx, testsupport.MustSessionID(sessionID.Load().(string)), resultID)
					if err != nil || !found || !strings.Contains(original, body) {
						return nil, fmt.Errorf("original tool output missing: found=%t, error=%v", found, err)
					}
					paging = offloadedResultPaging{id: id, original: original, limit: 20_000}
					if utf8.RuneStart(original[paging.limit]) {
						paging.limit--
					}
					call = paging.call(tooSmallToolWindow, strings.Index(original, "中"), 1)
				}
				break
			}
			if call.ID != "read_original" {
				break
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return &chat.Response{Output: &chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}}, nil
	})}
	cfg := protocolRuntimeConfig(t, stores, model)
	cfg.toolResultOffloadThreshold = new(512)
	host := poMCPOpen(t, cfg)
	api := host.api
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, source), Title: "Offloaded Tool result",
	})
	if err != nil {
		t.Fatal(err)
	}
	sessionID.Store(session.ID)
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Read the large file."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "offloaded Tool result")
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run did not complete: %+v, %v", finished, err)
	}
	published, err := stores.ToolResults.List(ctx, testsupport.MustSessionID(session.ID))
	if err != nil || len(published) != 1 || !strings.Contains(published[0].Body, body) {
		t.Fatalf("expected one complete, Item-owned body: count=%d, error=%v", len(published), err)
	}
	if detachedBody.Load() {
		t.Fatal("a storage transaction observed the Tool body before its owning Item committed")
	}

	original := published[0]
	assertOriginal := func(sessionID string) {
		t.Helper()
		results, err := stores.ToolResults.List(ctx, testsupport.MustSessionID(sessionID))
		if err != nil || len(results) != 1 {
			t.Fatalf("session %s has %d bodies: %v", sessionID, len(results), err)
		}
		got := results[0]
		if got.ID != original.ID || got.Body != original.Body || !got.CreatedAt.Equal(original.CreatedAt) {
			t.Fatalf("session %s changed the offloaded body, ID, or creation time", sessionID)
		}
	}
	assertRemoved := func(sessionID string) {
		t.Helper()
		if _, found, err := stores.ToolResults.Fetch(ctx, testsupport.MustSessionID(sessionID), original.ID); found || err != nil {
			t.Fatalf("retired Item's body is still readable: found=%v, error=%v", found, err)
		}
	}

	preview, err := api.PreviewSessionFork(ctx, protocol.PreviewSessionForkRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	forked, err := host.Endpoint().Call[protocol.ForkSessionRequest, *protocol.Session](
		ctx, delivery.Name("history.fork"), protocol.ForkSessionRequest{SessionID: session.ID, Worktree: &preview.Worktree},
		protocol.CallMetadata{IdempotencyKey: "fork-offloaded-tool-result"},
	)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal(forked.ID)
	exported, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil || exported.Artifact == nil {
		t.Fatalf("expected a portable Session artifact: %v", err)
	}
	archive := *exported.Artifact
	if len(archive.ToolResults) != 1 || archive.ToolResults[0].Body != original.Body {
		t.Fatal("portable export lost the original tool text")
	}
	if _, err := callSessionRollback(ctx, host.Endpoint(), protocol.RollbackSessionRequest{
		SessionID: session.ID, ExpectedLastRootRunID: started.RunID, ExpectedWorkspacePath: testWorkspace(t, api, session.WorkspaceID).Root.HostPath,
	}, "retire-tool-offload-history"); err != nil {
		t.Fatal(err)
	}
	assertRemoved(session.ID)
	if _, err := callSessionImport(ctx, host.Endpoint(), archive); err != nil {
		t.Fatal(err)
	}
	assertOriginal(session.ID)

	checkToolResultArchive(t, host, archive)
	assertOriginal(session.ID)
	if _, err := api.DeleteSession(ctx, deletionRequest(t, api, session.ID)); err != nil {
		t.Fatal(err)
	}
	assertRemoved(session.ID)
	assertOriginal(forked.ID)
}

func checkToolResultArchive(t *testing.T, host *poMCPRuntime, archive protocol.SessionArtifact) {
	t.Helper()
	activateWorkflow(host, filepath.Join(firstPartyPackages, "trajectory"), "markdown", pluginsdk.SessionMarkdownReference, "markdown-export")
	render := func() string {
		t.Helper()
		response := host.must("history.export", protocol.ExportSessionRequest{SessionID: archive.Session.ID, Format: protocol.ExportFormatMarkdown}, "")
		return response.(*protocol.ExportSessionResponse).Markdown
	}
	attachment := archive.ToolResults[0]
	orphan := attachment
	orphan.ItemID = "item_missing"
	duplicate := attachment
	duplicate.ID = "SECOND"
	nonTool := attachment
	nonTool.ItemID = archive.Items[0].ID
	for _, invalid := range [][]protocol.ArtifactToolResult{{orphan}, {nonTool}, {attachment, duplicate}} {
		rejected := archive
		rejected.ToolResults = invalid
		if _, err := callSessionImport(t.Context(), host.Endpoint(), rejected); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("invalid tool result binding returned %v", err)
		}
	}
	owner := slices.IndexFunc(archive.Items, func(item protocol.ArtifactItem) bool { return item.ID == attachment.ItemID })
	if owner < 0 || archive.Items[owner].Tool == nil {
		t.Fatal("offloaded result has no tool item")
	}
	attachment.ModelOnly = false
	archive.ToolResults = []protocol.ArtifactToolResult{attachment}
	archive.Items[owner].Tool.Result = []byte(`"short preview"`)
	if _, err := callSessionImport(t.Context(), host.Endpoint(), archive); err != nil {
		t.Fatal(err)
	}
	if text := render(); !strings.Contains(text, attachment.Body) || strings.Contains(text, "short preview") || strings.Contains(text, "### Model-visible text evidence") {
		t.Fatal("the installed Markdown renderer did not replace the preview with the full tool text")
	}

	archive.ToolResults[0].ModelOnly = true
	for index := range archive.Items {
		item := &archive.Items[index]
		if item.ID == attachment.ItemID {
			item.Tool.Result = []byte("null")
			item.Tool.Arguments = map[string]any{"id": int64(9007199254740993)}
		} else if item.Tool != nil {
			item.Tool.Result = nil
		}
	}
	if _, err := callSessionImport(t.Context(), host.Endpoint(), archive); err != nil {
		t.Fatal(err)
	}
	rendered := render()
	for _, text := range []string{"### Result (JSON)\n\n```json\nnull", "No result was recorded.", "9007199254740993", "### Model-visible text evidence", attachment.Body} {
		if !strings.Contains(rendered, text) {
			t.Fatalf("missing Markdown evidence %.64q", text)
		}
	}
}

const tooSmallToolWindow = "too_small_tool_window"

type offloadedResultPaging struct {
	id       string
	original string
	offset   int
	limit    int
}

func (p *offloadedResultPaging) call(id string, offset, limit int) chat.ToolCall {
	return chat.ToolCall{ID: id, Name: string(builtin.ReadToolResult), Arguments: fmt.Sprintf(`{"result_id":%q,"offset_bytes":%d,"limit_bytes":%d}`, p.id, offset, limit)}
}

func (p *offloadedResultPaging) advance(result chat.ToolResult, text string) (chat.ToolCall, error) {
	if result.ID == tooSmallToolWindow {
		if !result.IsError || !strings.Contains(text, "at least 3") {
			return chat.ToolCall{}, fmt.Errorf("reading a three-byte character with one byte must report the required budget: %q", text)
		}
		return p.call("first_tool_window", 0, p.limit), nil
	}
	_, payload, ok := strings.Cut(text, "\n")
	if result.IsError || !ok {
		return chat.ToolCall{}, fmt.Errorf("read tool result window failed: %q", text)
	}
	var continuation string
	if strings.Contains(payload, `"offset_bytes":`) {
		continuation, payload, _ = strings.Cut(payload, "\n")
	}
	if len(payload) == 0 || len(payload) > p.limit || !utf8.ValidString(payload) || !strings.HasPrefix(p.original[p.offset:], payload) {
		return chat.ToolCall{}, fmt.Errorf("tool result window at %d returned %d bytes with limit %d or changed the source", p.offset, len(payload), p.limit)
	}
	p.offset += len(payload)
	if p.offset == len(p.original) && continuation == "" {
		return chat.ToolCall{}, nil
	}
	if !strings.Contains(continuation, fmt.Sprintf(`"offset_bytes":%d}`, p.offset)) {
		return chat.ToolCall{}, fmt.Errorf("expected continuation at %d: %q", p.offset, continuation)
	}
	return p.call("last_tool_window", p.offset, p.limit), nil
}

// watchDetachedToolBodies flags, before every transaction of the watched
// session, any stored Tool result body that no committed Tool Item names yet.
func watchDetachedToolBodies(stores *persistence.Bundle, probe *sql.DB, sessionID *atomic.Value, detached *atomic.Bool) {
	transact := stores.Transactor
	stores.Transactor = func(ctx context.Context, apply func(context.Context) error) error {
		if owner, active := sessionID.Load().(string); active {
			if err := flagDetachedBodies(ctx, stores, probe, owner, detached); err != nil {
				return err
			}
		}
		return transact(ctx, apply)
	}
}

func flagDetachedBodies(ctx context.Context, stores *persistence.Bundle, probe *sql.DB, owner string, detached *atomic.Bool) error {
	var bodies int
	if err := probe.QueryRowContext(ctx, `SELECT COUNT(*) FROM tool_result_blobs WHERE session_id = ?`, owner).Scan(&bodies); err != nil {
		return err
	}
	if bodies == 0 {
		return nil
	}
	items, err := stores.Transcript.ListStored(ctx, testsupport.MustSessionID(owner))
	if err != nil {
		return err
	}
	var named int
	for _, item := range items {
		if _, ok := item.ToolResultRef(); ok {
			named++
		}
	}
	if bodies > named {
		detached.Store(true)
	}
	return nil
}
