package main

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/exactint"
	"github.com/Tangerg/flame/packages/go-sdk/instant"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

const (
	addMemoryTool    = "add_memory"
	listMemoriesTool = "list_memories"
	updateMemoryTool = "update_memory"
	deleteMemoryTool = "delete_memory"
	reviewMemoryTool = "review_memory"
)

type memoryView struct {
	ID        string             `json:"id"`
	Revision  uint64             `json:"revision"`
	Scope     agentmemory.Scope  `json:"scope"`
	Project   string             `json:"project,omitzero"`
	Content   string             `json:"content"`
	Origin    agentmemory.Origin `json:"origin"`
	Status    agentmemory.Status `json:"status"`
	Pinned    bool               `json:"pinned"`
	SessionID string             `json:"session_id,omitzero"`
	UpdatedAt instant.Timestamp  `json:"updated_at" jsonschema:"format=date-time"`
}

func viewMemory(item agentmemory.Item) memoryView {
	return memoryView{ID: item.ID().String(), Revision: item.Revision(), Scope: item.Scope(), Project: item.Project(),
		Content: item.Content(), Origin: item.Origin(), Status: item.Status(), Pinned: item.Pinned(),
		SessionID: item.SessionID().String(), UpdatedAt: instant.Timestamp{Time: item.UpdatedAt()}}
}

type memoryResults struct {
	Memories []memoryView `json:"memories"`
}

func memorySearchResults(items []agentmemory.Item) memoryResults {
	views := make([]memoryView, len(items))
	for index, item := range items {
		views[index] = viewMemory(item)
	}
	return memoryResults{Memories: views}
}

type listMemoryArgs struct {
	Scope  agentmemory.Scope `json:"scope" jsonschema_description:"Project memory visible in the current workspace, or user memory shared across workspaces."`
	Cursor string            `json:"cursor,omitzero" jsonschema_description:"Opaque next_cursor returned by list_memories; omit for the first page."`
	Limit  *int              `json:"limit,omitzero" jsonschema:"minimum=1"`
}

func (listMemoryArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{"limit": {Maximum: new(float64(agentmemory.MaxManagementPageItems))}}}
}

type memoryPage struct {
	Memories   []memoryView `json:"memories"`
	NextCursor string       `json:"next_cursor,omitzero"`
	Capacity   int          `json:"capacity"`
}

type addMemoryArgs struct {
	Scope   agentmemory.Scope `json:"scope" jsonschema_description:"Use project for a fact about the current workspace, or user for a user preference shared across workspaces."`
	Content string            `json:"content" jsonschema:"minLength=1"`
}

type memoryItemArgs struct {
	Scope            agentmemory.Scope `json:"scope"`
	ID               string            `json:"id" jsonschema:"minLength=1"`
	ExpectedRevision uint64            `json:"expected_revision" jsonschema:"minimum=1" jsonschema_description:"Exact revision returned by search_memory or list_memories. Reread after a revision conflict; never guess the current revision."`
}

func (memoryItemArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{"expected_revision": {Maximum: new(float64(exactint.Maximum))}}}
}

type updateMemoryArgs struct {
	Item    memoryItemArgs `json:"item"`
	Content *string        `json:"content,omitzero" jsonschema:"minLength=1"`
	Pinned  *bool          `json:"pinned,omitzero"`
}

type reviewMemoryArgs struct {
	Item     memoryItemArgs             `json:"item"`
	Decision agentmemory.ReviewDecision `json:"decision"`
}

type memoryTools struct {
	coordinator *coordination.Coordinator
	db          framesqlite.Database
}

func buildMemoryTools(coordinator *coordination.Coordinator, db framesqlite.Database) ([]tool.Tool, error) {
	if coordinator == nil || !db.Valid() {
		return nil, errors.New("memory: coordinator and database are required")
	}
	t := memoryTools{coordinator: coordinator, db: db}
	list, err := tool.NewFunc[listMemoryArgs, memoryPage](tool.FuncConfig{Name: listMemoriesTool, Effect: tool.EffectSafe, Description: "List active and pending memories with their exact ids, scopes and revisions. Choose project for the current workspace or user for shared user memory. Follow next_cursor to continue."}, t.list)
	if err != nil {
		return nil, err
	}
	add, err := tool.NewFunc[addMemoryArgs, memoryView](tool.FuncConfig{Name: addMemoryTool, Description: "Store one durable fact the user explicitly asks to remember. Use project for this workspace or user for a cross-project user preference. Do not store secrets or speculative inferences. Explicitly authored memory becomes active immediately."}, t.add)
	if err != nil {
		return nil, err
	}
	update, err := tool.NewFunc[updateMemoryArgs, memoryView](tool.FuncConfig{Name: updateMemoryTool, Description: "Correct or pin an existing visible memory when the user asks. Supply its exact id, scope and observed revision from search_memory or list_memories. Omit fields to retain them. A revision conflict requires rereading the item before deciding on a new change."}, t.update)
	if err != nil {
		return nil, err
	}
	remove, err := tool.NewFunc[memoryItemArgs, rpc.Ack](tool.FuncConfig{Name: deleteMemoryTool, Description: "Permanently delete a visible memory the user asks to remove, using its exact id, scope and observed revision. Automatic extraction may propose the fact again for review; deletion does not erase conversation history."}, t.remove)
	if err != nil {
		return nil, err
	}
	review, err := tool.NewFunc[reviewMemoryArgs, rpc.Ack](tool.FuncConfig{Name: reviewMemoryTool, Description: "Approve or reject a pending automatically extracted memory when the user makes that review decision. Use its exact id, scope and observed revision from list_memories. Rejection suppresses the same proposal while it remains in recent rejection history."}, t.review)
	if err != nil {
		return nil, err
	}
	return []tool.Tool{list, add, update, remove, review}, nil
}

func memoryToolLocation(ctx context.Context) (coordination.Location, error) {
	scope, err := pluginsdk.ToolContextFromContext(ctx)
	if err != nil {
		return coordination.Location{}, errors.Join(coordination.ErrWorkspaceUnavailable, err)
	}
	return coordination.Location{CWD: scope.CWD, Project: scope.Project}, nil
}

func (t memoryTools) list(ctx context.Context, input listMemoryArgs) (memoryPage, error) {
	location, err := memoryToolLocation(ctx)
	if err != nil {
		return memoryPage{}, pluginsdk.DefiniteToolFailure(err)
	}
	limit, err := pagination.ParseLimit(input.Limit)
	if err != nil {
		return memoryPage{}, pluginsdk.DefiniteToolFailure(err)
	}
	page, err := t.coordinator.List(ctx, coordination.ListInput{Scope: input.Scope, Location: location, Cursor: input.Cursor, Limit: limit})
	if err != nil {
		return memoryPage{}, pluginsdk.DefiniteToolFailure(err)
	}
	return memoryPage{Memories: memorySearchResults(page.Rows).Memories, NextCursor: page.NextCursor, Capacity: agentmemory.MaxVisiblePerTarget}, nil
}

func (t memoryTools) add(ctx context.Context, _ addMemoryArgs) (memoryView, error) {
	return memoryToolCommand(ctx, t.db, addMemoryTool, func(ctx context.Context, input addMemoryArgs) (pluginstorage.CommandPlan[memoryView], error) {
		location, err := memoryToolLocation(ctx)
		if err != nil {
			return pluginstorage.CommandPlan[memoryView]{}, err
		}
		mutation, err := t.coordinator.PrepareAdd(ctx, input.Scope, location, input.Content)
		if err != nil {
			return pluginstorage.CommandPlan[memoryView]{}, err
		}
		return pluginstorage.NewCommandPlan(viewMemory(mutation.Item()), mutation.Apply)
	})
}

func (t memoryTools) authorize(ctx context.Context, input memoryItemArgs) error {
	location, err := memoryToolLocation(ctx)
	if err != nil {
		return err
	}
	_, err = t.coordinator.Item(ctx, input.Scope, location, input.ID)
	return err
}

func (t memoryTools) update(ctx context.Context, _ updateMemoryArgs) (memoryView, error) {
	return memoryToolCommand(ctx, t.db, updateMemoryTool, func(ctx context.Context, input updateMemoryArgs) (pluginstorage.CommandPlan[memoryView], error) {
		if err := t.authorize(ctx, input.Item); err != nil {
			return pluginstorage.CommandPlan[memoryView]{}, err
		}
		mutation, err := t.coordinator.PrepareUpdate(ctx, input.Item.ID, input.Item.ExpectedRevision, input.Content, input.Pinned)
		if err != nil {
			return pluginstorage.CommandPlan[memoryView]{}, err
		}
		return pluginstorage.NewCommandPlan(viewMemory(mutation.Item()), mutation.Apply)
	})
}

func (t memoryTools) remove(ctx context.Context, _ memoryItemArgs) (rpc.Ack, error) {
	return memoryToolCommand(ctx, t.db, deleteMemoryTool, func(ctx context.Context, input memoryItemArgs) (pluginstorage.CommandPlan[rpc.Ack], error) {
		if err := t.authorize(ctx, input); err != nil {
			return pluginstorage.CommandPlan[rpc.Ack]{}, err
		}
		mutation, err := t.coordinator.PrepareDelete(ctx, input.ID, input.ExpectedRevision)
		if err != nil {
			return pluginstorage.CommandPlan[rpc.Ack]{}, err
		}
		return pluginstorage.NewCommandPlan(rpc.Ack{}, mutation.Apply)
	})
}

func (t memoryTools) review(ctx context.Context, _ reviewMemoryArgs) (rpc.Ack, error) {
	return memoryToolCommand(ctx, t.db, reviewMemoryTool, func(ctx context.Context, input reviewMemoryArgs) (pluginstorage.CommandPlan[rpc.Ack], error) {
		if err := t.authorize(ctx, input.Item); err != nil {
			return pluginstorage.CommandPlan[rpc.Ack]{}, err
		}
		mutation, err := t.coordinator.PrepareReview(ctx, input.Item.ID, input.Item.ExpectedRevision, input.Decision)
		if err != nil {
			return pluginstorage.CommandPlan[rpc.Ack]{}, err
		}
		return pluginstorage.NewCommandPlan(rpc.Ack{}, mutation.Apply)
	})
}

func memoryToolCommand[P, R any](ctx context.Context, db framesqlite.Database, name string, prepare func(context.Context, P) (pluginstorage.CommandPlan[R], error)) (R, error) {
	var zero R
	id, err := pluginsdk.ToolCommandID(ctx)
	if err != nil {
		return zero, pluginsdk.DefiniteToolFailure(err)
	}
	admitted, err := pluginmcp.RequestInput(ctx)
	if err != nil {
		return zero, pluginsdk.DefiniteToolFailure(err)
	}
	value, err := pluginstorage.Command(ctx, db, name, id, admitted, classify, prepare)
	return value, memoryToolFailure(name, err)
}

func memoryToolFailure(name string, err error) error {
	if err == nil {
		return nil
	}
	wrapped := fmt.Errorf("%s: %w", name, err)
	if _, known := errors.AsType[*framecall.Refusal](err); known && !errors.Is(err, pluginmcp.ErrOutcomeUnconfirmed) {
		return pluginsdk.DefiniteToolFailure(wrapped)
	}
	return wrapped
}

func memoryToolReceipt(ctx context.Context, db framesqlite.Database, input pluginmcp.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	switch input.Method {
	case addMemoryTool, updateMemoryTool, deleteMemoryTool, reviewMemoryTool:
	default:
		return pluginsdk.ToolReceipt{}, nil
	}
	receipt, err := pluginstorage.ReadReceipt(ctx, db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	value, err := pluginmcp.DecodeReply[jsontext.Value](receipt.Reply)
	return pluginsdk.ToolReceiptFrom(value, err, func(err error) error { return memoryToolFailure(input.Method, err) })
}
