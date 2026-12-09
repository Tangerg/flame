package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/tool"
)

func callMemoryModelTool(t *testing.T, session *sdk.ClientSession, project, id, name string, input any) (*sdk.CallToolResult, framevalue.JSON) {
	t.Helper()
	var meta sdk.Meta
	if err := meta.Set(pluginmcp.InvocationMetadataKey, framecall.Invocation{ID: id, Origin: extension.Model, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "memory-owner"}}); err != nil {
		t.Fatal(err)
	}
	if err := meta.Set(pluginmcp.ToolContextMetadataKey, pluginsdk.ToolContext{CWD: project}); err != nil {
		t.Fatal(err)
	}
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Meta: meta, Name: name, Arguments: input})
	if err != nil {
		t.Fatal(err)
	}
	return result, admitted
}

func memoryToolValue[T any](t *testing.T, result *sdk.CallToolResult) T {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool failed: %+v", result)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var value T
	if err := json.Unmarshal(encoded, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func assertMemoryRevisionAdmission[T any](t *testing.T, nested, decision bool) {
	t.Helper()
	executable, err := tool.NewFunc[T, rpc.Ack](tool.FuncConfig{Name: "mutation"}, func(_ context.Context, _ T) (rpc.Ack, error) {
		t.Fatal("admission executed a mutation")
		return rpc.Ack{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	bound, err := tool.Bind(executable)
	if err != nil {
		t.Fatal(err)
	}
	item := map[string]any{"scope": "project", "id": "mem_00000000000000000000000000000001"}
	input := item
	if nested {
		input = map[string]any{"item": item}
	}
	if decision {
		input["decision"] = "approve"
	}
	for _, revision := range []any{nil, uint64(0), uint64(exactint.Maximum + 1), uint64(1)} {
		if revision != nil {
			item["expected_revision"] = revision
		}
		encoded, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		_, err = bound.Contract().Prepare((chat.ToolCall{ID: "admission", Name: "mutation", Arguments: encoded.String()}).Request(), tool.Admission{})
		if (err == nil) != (revision == uint64(1)) {
			t.Fatalf("revision %v admission: %v", revision, err)
		}
	}
}

func TestMemoryMutationToolsRequireTheObservedExactRevision(t *testing.T) {
	assertMemoryRevisionAdmission[updateMemoryArgs](t, true, false)
	assertMemoryRevisionAdmission[memoryItemArgs](t, false, false)
	assertMemoryRevisionAdmission[reviewMemoryArgs](t, true, true)
}

func TestMemoryToolsShareTheOwnerAndRecoverOriginalResultsAfterRestart(t *testing.T) {
	project := t.TempDir()
	path := filepath.Join(t.TempDir(), "memory.db")
	_, session, closeBackend := connectMemoryBackend(t, path)
	add, addInput := callMemoryModelTool(t, session, project, "add", addMemoryTool, addMemoryArgs{Scope: agentmemory.ScopeProject, Content: "original memory marker"})
	original := memoryToolValue[memoryView](t, add)
	if original.ID == "" || original.Revision != 1 || original.Status != agentmemory.StatusActive {
		t.Fatalf("added item: %+v", original)
	}
	update, updateInput := callMemoryModelTool(t, session, project, "update", updateMemoryTool, updateMemoryArgs{Item: memoryItemArgs{Scope: original.Scope, ID: original.ID, ExpectedRevision: original.Revision}, Content: new("corrected memory marker"), Pinned: new(true)})
	updated := memoryToolValue[memoryView](t, update)
	if updated.ID != original.ID || updated.Revision != original.Revision+1 || !updated.Pinned {
		t.Fatalf("updated item: %+v", updated)
	}
	human, err := callMemoryCapability[rpc.UpdateInput, rpc.Item](t.Context(), session, memoryContract(t), "memory", rpc.Update, "human", rpc.UpdateInput{ID: updated.ID, ExpectedRevision: updated.Revision, Content: new("human memory marker")}, sdk.ParamsBase{})
	if err != nil {
		t.Fatal(err)
	}
	stale, staleInput := callMemoryModelTool(t, session, project, "stale", updateMemoryTool, updateMemoryArgs{Item: memoryItemArgs{Scope: original.Scope, ID: original.ID, ExpectedRevision: updated.Revision}, Content: new("stale replacement")})
	if !stale.IsError {
		t.Fatal("stale model correction overwrote the human edit")
	}
	listed, _ := callMemoryModelTool(t, session, project, "list", listMemoriesTool, listMemoryArgs{Scope: agentmemory.ScopeProject})
	page := memoryToolValue[memoryPage](t, listed)
	if len(page.Memories) != 1 || page.Memories[0].Revision != human.Revision || page.Memories[0].Content != human.Content {
		t.Fatalf("model and human reads disagree: %+v", page)
	}
	search, _ := callMemoryModelTool(t, session, project, "search", rpc.ModelCallerPolicy().SearchToolName, agentMemorySearchRequest{Query: "marker"})
	found := memoryToolValue[memoryResults](t, search)
	if len(found.Memories) != 1 || found.Memories[0].ID != original.ID || found.Memories[0].Revision != human.Revision {
		t.Fatalf("search omitted the editable identity or used a different workspace key: %+v", found)
	}
	remove, removeInput := callMemoryModelTool(t, session, project, "delete", deleteMemoryTool, memoryItemArgs{Scope: original.Scope, ID: original.ID, ExpectedRevision: human.Revision})
	memoryToolValue[rpc.Ack](t, remove)
	remaining, _ := callMemoryModelTool(t, session, project, "after-delete", listMemoriesTool, listMemoryArgs{Scope: original.Scope})
	if page := memoryToolValue[memoryPage](t, remaining); len(page.Memories) != 0 || page.NextCursor != "" {
		t.Fatalf("deleted memory still visible: %+v", page)
	}
	type proof struct {
		id, method string
		input      framevalue.JSON
		output     *tool.Output
		failed     bool
	}
	proofs := []proof{{id: "add", method: addMemoryTool, input: addInput}, {id: "update", method: updateMemoryTool, input: updateInput}, {id: "delete", method: deleteMemoryTool, input: removeInput}, {id: "stale", method: updateMemoryTool, input: staleInput, failed: true}}
	for index := range proofs {
		p := &proofs[index]
		p.output, err = pluginsdk.ReadToolReceipt(t.Context(), session, p.id, p.method, p.input)
		_, failed := errors.AsType[*tool.Failure](err)
		if p.output == nil || failed != p.failed || (err != nil && !failed) {
			t.Fatalf("missing original %s result: %+v, %v", p.id, p.output, err)
		}
	}
	closeBackend()
	_, session, _ = connectMemoryBackend(t, path)
	for _, p := range proofs {
		output, err := pluginsdk.ReadToolReceipt(t.Context(), session, p.id, p.method, p.input)
		_, failed := errors.AsType[*tool.Failure](err)
		if !reflect.DeepEqual(output, p.output) || failed != p.failed || (err != nil && !failed) {
			t.Fatalf("restart changed original %s result: %+v, %v", p.id, output, err)
		}
	}
}

func TestMemoryToolsReviewProposalsAndFenceTheCapturedProject(t *testing.T) {
	project, other := t.TempDir(), t.TempDir()
	store, session, _ := connectMemoryBackend(t, filepath.Join(t.TempDir(), "memory.db"))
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
	listed, _ := callMemoryModelTool(t, session, project, "proposals", listMemoriesTool, listMemoryArgs{Scope: agentmemory.ScopeProject})
	page := memoryToolValue[memoryPage](t, listed)
	if len(page.Memories) != 2 {
		t.Fatalf("pending proposals are not manageable: %+v", page)
	}
	addedActive, _ := callMemoryModelTool(t, session, project, "active", addMemoryTool, addMemoryArgs{Scope: agentmemory.ScopeProject, Content: "user-authored fact"})
	active := memoryToolValue[memoryView](t, addedActive)
	pinned, _ := callMemoryModelTool(t, session, project, "pin-active", updateMemoryTool, updateMemoryArgs{
		Item: memoryItemArgs{Scope: active.Scope, ID: active.ID, ExpectedRevision: active.Revision}, Pinned: new(true),
	})
	memoryToolValue[memoryView](t, pinned)
	if page.Memories[0].ID <= page.Memories[1].ID {
		t.Fatal("simultaneous proposals must break their timestamp tie by descending ID")
	}
	first, _ := callMemoryModelTool(t, session, project, "first", listMemoriesTool, listMemoryArgs{Scope: active.Scope, Limit: new(1)})
	firstPage := memoryToolValue[memoryPage](t, first)
	if len(firstPage.Memories) != 1 || firstPage.Memories[0].ID != page.Memories[0].ID || firstPage.NextCursor == "" {
		t.Fatalf("first pending proposal: %+v", firstPage)
	}
	second, err := callMemoryCapability[rpc.ListInput, rpc.Page](t.Context(), session, memoryContract(t), "memory", rpc.List, "", rpc.ListInput{
		Scope: active.Scope, CWD: project, Limit: new(1), Cursor: firstPage.NextCursor,
	}, sdk.ParamsBase{})
	if err != nil || len(second.Rows) != 1 || second.Rows[0].ID.String() != page.Memories[1].ID || second.NextCursor == "" {
		t.Fatalf("capability continuation of the model page: %+v, %v", second, err)
	}
	last, _ := callMemoryModelTool(t, session, project, "last", listMemoriesTool, listMemoryArgs{Scope: active.Scope, Limit: new(1), Cursor: second.NextCursor})
	if lastPage := memoryToolValue[memoryPage](t, last); len(lastPage.Memories) != 1 || lastPage.Memories[0].ID != active.ID || lastPage.NextCursor != "" {
		t.Fatalf("pinned active memory after pending proposals: %+v", lastPage)
	}
	for _, item := range page.Memories {
		decision := agentmemory.ReviewApprove
		if strings.Contains(item.Content, "reject") {
			decision = agentmemory.ReviewReject
		}
		result, admitted := callMemoryModelTool(t, session, project, item.ID, reviewMemoryTool, reviewMemoryArgs{Item: memoryItemArgs{Scope: item.Scope, ID: item.ID, ExpectedRevision: item.Revision}, Decision: decision})
		memoryToolValue[rpc.Ack](t, result)
		id, err := agentmemory.ParseItemID(item.ID)
		if err != nil {
			t.Fatal(err)
		}
		stored, found, err := store.Get(t.Context(), id)
		status, _ := decision.Result()
		if err != nil || !found || stored.Status() != status || stored.Revision() != item.Revision+1 {
			t.Fatalf("review did not reach the owner: %+v, %v", stored, err)
		}
		if output, err := pluginsdk.ReadToolReceipt(t.Context(), session, item.ID, reviewMemoryTool, admitted); err != nil || output == nil {
			t.Fatalf("review receipt is unavailable: %+v, %v", output, err)
		}
	}
	added, _ := callMemoryModelTool(t, session, other, "add-foreign", addMemoryTool, addMemoryArgs{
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
		result, _ := callMemoryModelTool(t, session, project, "foreign-"+attempt.tool, attempt.tool, attempt.input)
		if !result.IsError {
			t.Fatalf("%s escaped its captured project", attempt.tool)
		}
	}
	foreignList, _ := callMemoryModelTool(t, session, other, "list-foreign", listMemoriesTool, listMemoryArgs{Scope: foreign.Scope})
	remaining := memoryToolValue[memoryPage](t, foreignList).Memories
	if len(remaining) != 1 || !reflect.DeepEqual(remaining[0], foreign) {
		t.Fatalf("foreign memory changed: %+v", remaining)
	}
}
