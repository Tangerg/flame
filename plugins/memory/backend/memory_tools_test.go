package main

import (
	json "encoding/json/v2"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/plugins/memory/internal/wire"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backendtest"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func callMemoryModelTool(t *testing.T, b memoryBackend, project, id, name string, input any) (pluginsdk.ToolResult, framevalue.JSON) {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: id, Origin: extension.Model, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "memory-owner"}})
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	command, err := pluginsdk.ToolCallCommandID(id)
	if err != nil {
		t.Fatal(err)
	}
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		t.Fatal(err)
	}
	result, err := methods.Call.Command(ctx, b.exports[process.ToolsExport], command, pluginsdk.ToolCall{Name: name, Arguments: admitted.Bytes(), Execution: pluginsdk.Execution{SessionID: "ses_tools", CWD: t.TempDir(), Workspace: project}})
	if err != nil {
		t.Fatal(err)
	}
	return result, admitted
}

func memoryToolValue[T any](t *testing.T, result pluginsdk.ToolResult) T {
	t.Helper()
	if result.FailureKind != "" {
		t.Fatalf("tool failed: %+v", result)
	}
	var value T
	if err := json.Unmarshal(result.Output.Details, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestMemoryToolsShareTheOwnerAndRecoverOriginalResultsAfterRestart(t *testing.T) {
	project := t.TempDir()
	data := t.TempDir()
	owner := openMemoryBackend(t, data)
	add, addInput := callMemoryModelTool(t, owner, project, "add", addMemoryTool, addMemoryArgs{Scope: agentmemory.ScopeProject, Content: "original memory marker"})
	original := memoryToolValue[memoryView](t, add)
	if original.ID.String() == "" || original.Revision != 1 || original.Status != agentmemory.StatusActive {
		t.Fatalf("added item: %+v", original)
	}
	for index, item := range []map[string]any{
		{"scope": original.Scope, "id": original.ID},
		{"scope": original.Scope, "id": original.ID, "expected_revision": 0},
		{"scope": original.Scope, "id": original.ID, "expected_revision": exactint.Maximum + 1},
		{"scope": original.Scope, "id": "not-a-memory", "expected_revision": original.Revision},
	} {
		id := fmt.Sprintf("unsafe-delete-%d", index)
		result, input := callMemoryModelTool(t, owner, project, id, deleteMemoryTool, item)
		if toolcontract.FailureKind(result.FailureKind) != toolcontract.FailureKindRejected {
			t.Fatalf("delete without a valid item and revision (%v): %+v", item, result)
		}
		if receipt, err := pluginsdk.ReadToolReceipt(t.Context(), owner.exports[process.ToolsExport], id, deleteMemoryTool, input); err != nil || receipt == nil || receipt.FailureKind != toolcontract.FailureKindFailed {
			t.Fatalf("invalid deletion reached the command store: %+v, %v", receipt, err)
		}
	}
	update, updateInput := callMemoryModelTool(t, owner, project, "update", updateMemoryTool, updateMemoryArgs{Item: memoryItemArgs{Scope: original.Scope, ID: original.ID, ExpectedRevision: original.Revision}, Content: new("corrected memory marker"), Pinned: new(true)})
	updated := memoryToolValue[memoryView](t, update)
	if updated.ID != original.ID || updated.Revision != original.Revision+1 || !updated.Pinned {
		t.Fatalf("updated item: %+v", updated)
	}
	unchanged, err := callMemory(t.Context(), owner, owner.contracts.Update, "unchanged", wire.UpdateInput{
		ID: updated.ID, ExpectedRevision: updated.Revision, Content: new("  " + updated.Content + "  "), Pinned: new(true),
	})
	if err != nil || unchanged.Revision != updated.Revision || !unchanged.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("unchanged edit advanced the memory: %+v, %v", unchanged, err)
	}
	human, err := callMemory(t.Context(), owner, owner.contracts.Update, "human", wire.UpdateInput{ID: updated.ID, ExpectedRevision: updated.Revision, Content: new("human memory marker")})
	if err != nil {
		t.Fatal(err)
	}
	stale, staleInput := callMemoryModelTool(t, owner, project, "stale", updateMemoryTool, updateMemoryArgs{Item: memoryItemArgs{Scope: original.Scope, ID: original.ID, ExpectedRevision: updated.Revision}, Content: new("stale replacement")})
	_, staleErr := stale.ToolOutcome()
	if failure, ok := toolcontract.ClassifyFailure(staleErr); !ok || failure.Kind() != toolcontract.FailureKindRejected {
		t.Fatalf("stale model correction must be rejected before execution: %v", staleErr)
	}
	listed, _ := callMemoryModelTool(t, owner, project, "list", listMemoriesTool, listMemoryArgs{Scope: agentmemory.ScopeProject})
	page := memoryToolValue[memoryPage](t, listed)
	if len(page.Memories) != 1 || page.Memories[0].Revision != human.Revision || page.Memories[0].Content != human.Content {
		t.Fatalf("model and human reads disagree: %+v", page)
	}
	search, _ := callMemoryModelTool(t, owner, project, "search", searchMemoriesTool, searchMemoryArgs{Query: "marker"})
	found := memoryToolValue[memoryResults](t, search)
	if len(found.Memories) != 1 || found.Memories[0].ID != original.ID || found.Memories[0].Revision != human.Revision {
		t.Fatalf("search omitted the editable identity or used a different workspace key: %+v", found)
	}
	remove, removeInput := callMemoryModelTool(t, owner, project, "delete", deleteMemoryTool, memoryItemArgs{Scope: original.Scope, ID: original.ID, ExpectedRevision: human.Revision})
	memoryToolValue[wire.Ack](t, remove)
	remaining, _ := callMemoryModelTool(t, owner, project, "after-delete", listMemoriesTool, listMemoryArgs{Scope: original.Scope})
	if page := memoryToolValue[memoryPage](t, remaining); len(page.Memories) != 0 || page.NextCursor != "" {
		t.Fatalf("deleted memory still visible: %+v", page)
	}
	type proof struct {
		id, method string
		input      framevalue.JSON
		live       pluginsdk.ToolResult
	}
	proofs := []proof{
		{"add", addMemoryTool, addInput, add},
		{"update", updateMemoryTool, updateInput, update},
		{"delete", deleteMemoryTool, removeInput, remove},
		{"stale", updateMemoryTool, staleInput, stale},
	}
	owner.close()
	owner = openMemoryBackend(t, data)
	for _, p := range proofs {
		result, err := pluginsdk.ReadToolReceipt(t.Context(), owner.exports[process.ToolsExport], p.id, p.method, p.input)
		if err != nil || !reflect.DeepEqual(result, &p.live) {
			t.Fatalf("receipt differs from live %s result: %+v, %v", p.id, result, err)
		}
	}
}

func TestMemoryToolsReviewProposalsAndFenceTheCapturedProject(t *testing.T) {
	project, other := t.TempDir(), t.TempDir()
	data := t.TempDir()
	owner := openMemoryBackend(t, data)
	setup, _ := backendtest.NewSetup(t)
	db, err := pluginstorage.Open(t.Context(), setup, filepath.Join(data, databaseFile), sqlite.Schema()...)
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewAgentMemoryStore(db)
	canonical, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	sessionID, err := identity.ParseSession("ses_review")
	if err != nil {
		t.Fatal(err)
	}
	proposals := []string{"proposal to approve", "proposal to reject"}
	if _, err := store.AppendLedger(t.Context(), agentmemory.FactBatch{Project: canonical, SessionID: sessionID, Facts: proposals, CapturedAt: now}); err != nil {
		t.Fatal(err)
	}
	facts, err := store.PendingLedger(t.Context(), canonical, 0, len(proposals))
	if err != nil || len(facts) != len(proposals) {
		t.Fatalf("pending proposals=%+v, %v", facts, err)
	}
	publication, err := agentmemory.NewPublication(canonical, agentmemory.State{}, facts[len(facts)-1].Sequence, nil, proposals, now)
	if err != nil {
		t.Fatal(err)
	}
	if published, err := store.Reconcile(t.Context(), publication); err != nil || !published {
		t.Fatalf("publish proposals: %v, %v", published, err)
	}
	listed, _ := callMemoryModelTool(t, owner, project, "proposals", listMemoriesTool, listMemoryArgs{Scope: agentmemory.ScopeProject})
	page := memoryToolValue[memoryPage](t, listed)
	if len(page.Memories) != 2 {
		t.Fatalf("pending proposals are not manageable: %+v", page)
	}
	addedActive, _ := callMemoryModelTool(t, owner, project, "active", addMemoryTool, addMemoryArgs{Scope: agentmemory.ScopeProject, Content: "user-authored fact"})
	active := memoryToolValue[memoryView](t, addedActive)
	pinned, _ := callMemoryModelTool(t, owner, project, "pin-active", updateMemoryTool, updateMemoryArgs{
		Item: memoryItemArgs{Scope: active.Scope, ID: active.ID, ExpectedRevision: active.Revision}, Pinned: new(true),
	})
	active = memoryToolValue[memoryView](t, pinned)
	if page.Memories[0].ID.String() <= page.Memories[1].ID.String() {
		t.Fatal("simultaneous proposals must break their timestamp tie by descending ID")
	}
	first, _ := callMemoryModelTool(t, owner, project, "first", listMemoriesTool, listMemoryArgs{Scope: active.Scope, Limit: new(1)})
	firstPage := memoryToolValue[memoryPage](t, first)
	if len(firstPage.Memories) != 1 || firstPage.Memories[0].ID != page.Memories[0].ID || firstPage.NextCursor == "" {
		t.Fatalf("first pending proposal: %+v", firstPage)
	}
	for _, target := range []wire.ListInput{
		{Scope: agentmemory.ScopeUser, CWD: project, Cursor: firstPage.NextCursor},
		{Scope: agentmemory.ScopeProject, CWD: other, Cursor: firstPage.NextCursor},
	} {
		_, err := callMemory(t.Context(), owner, owner.contracts.List, "", target)
		if refusal, ok := frame.RefusalOf(err); !ok || refusal.Code != "cursor" {
			t.Fatalf("continuing outside the original memory target %+v: %v", target, err)
		}
	}
	second, err := callMemory(t.Context(), owner, owner.contracts.List, "", wire.ListInput{
		Scope: active.Scope, CWD: project, Limit: new(1), Cursor: firstPage.NextCursor,
	})
	if err != nil || len(second.Rows) != 1 || second.Rows[0].ID != page.Memories[1].ID || second.NextCursor == "" {
		t.Fatalf("capability continuation of the model page: %+v, %v", second, err)
	}
	last, _ := callMemoryModelTool(t, owner, project, "last", listMemoriesTool, listMemoryArgs{Scope: active.Scope, Limit: new(1), Cursor: second.NextCursor})
	if lastPage := memoryToolValue[memoryPage](t, last); len(lastPage.Memories) != 1 || lastPage.Memories[0].ID != active.ID || lastPage.NextCursor != "" {
		t.Fatalf("pinned active memory after pending proposals: %+v", lastPage)
	}
	for _, item := range page.Memories {
		decision := agentmemory.ReviewApprove
		if strings.Contains(item.Content, "reject") {
			decision = agentmemory.ReviewReject
		}
		result, admitted := callMemoryModelTool(t, owner, project, item.ID.String(), reviewMemoryTool, reviewMemoryArgs{Item: memoryItemArgs{Scope: item.Scope, ID: item.ID, ExpectedRevision: item.Revision}, Decision: decision})
		memoryToolValue[wire.Ack](t, result)
		stored, found, err := store.Get(t.Context(), item.ID)
		status, _ := decision.Result()
		if err != nil || !found || stored.Status() != status || stored.Revision() != item.Revision+1 {
			t.Fatalf("review did not reach the owner: %+v, %v", stored, err)
		}
		if result, err := pluginsdk.ReadToolReceipt(t.Context(), owner.exports[process.ToolsExport], item.ID.String(), reviewMemoryTool, admitted); err != nil || result == nil || result.FailureKind != "" {
			t.Fatalf("review receipt is unavailable: %+v, %v", result, err)
		}
		if decision == agentmemory.ReviewReject {
			_, err := callMemory(t.Context(), owner, owner.contracts.Update, "duplicate", wire.UpdateInput{
				ID: active.ID, ExpectedRevision: active.Revision, Content: &item.Content,
			})
			if refusal, ok := frame.RefusalOf(err); !ok || refusal.Code != "duplicate_content" {
				t.Fatalf("editing over a rejected proposal: %v", err)
			}
			saved, err := callMemory(t.Context(), owner, owner.contracts.Add, "reactivate", wire.AddInput{Scope: item.Scope, CWD: project, Content: item.Content})
			if err != nil || !saved.Changed || saved.Item.ID != item.ID || saved.Item.Revision != stored.Revision()+1 ||
				saved.Item.Status != agentmemory.StatusActive || saved.Item.Origin != agentmemory.OriginUser {
				t.Fatalf("user save after rejection: %+v, %v", saved, err)
			}
		}
	}
	added, _ := callMemoryModelTool(t, owner, other, "add-foreign", addMemoryTool, addMemoryArgs{
		Scope: agentmemory.ScopeProject, Content: "foreign fact",
	})
	foreign := memoryToolValue[memoryView](t, added)
	item := memoryItemArgs{Scope: foreign.Scope, ID: foreign.ID, ExpectedRevision: foreign.Revision}
	for _, attempt := range []struct {
		tool  string
		input any
	}{
		{tool: updateMemoryTool, input: updateMemoryArgs{Item: item, Content: new("cross-project overwrite")}},
		{tool: deleteMemoryTool, input: item},
		{tool: reviewMemoryTool, input: reviewMemoryArgs{Item: item, Decision: agentmemory.ReviewReject}},
	} {
		result, _ := callMemoryModelTool(t, owner, project, "foreign-"+attempt.tool, attempt.tool, attempt.input)
		if toolcontract.FailureKind(result.FailureKind) != toolcontract.FailureKindRejected {
			t.Fatalf("%s escaped its captured project", attempt.tool)
		}
	}
	foreignList, _ := callMemoryModelTool(t, owner, other, "list-foreign", listMemoriesTool, listMemoryArgs{Scope: foreign.Scope})
	remaining := memoryToolValue[memoryPage](t, foreignList).Memories
	if len(remaining) != 1 || !reflect.DeepEqual(remaining[0], foreign) {
		t.Fatalf("foreign memory changed: %+v", remaining)
	}
}
