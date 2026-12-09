package main

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/instant"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

const (
	addMemoryTool    = "add"
	listMemoriesTool = "list"
	updateMemoryTool = "update"
	deleteMemoryTool = "delete"
	reviewMemoryTool = "review"
)

const (
	listMemoriesDescription = "List saved memories in one scope, including ones waiting for review.\n\n" +
		"Memories waiting for review come first, then pinned ones, then the most recently updated. Each memory includes the id, scope and revision that memory_update, memory_delete and memory_review need. Use memory_search to find memories about a topic.\n\n" +
		"When next_cursor is present, pass it as cursor to get the next page. The capacity field is the most memories one scope can hold."

	addMemoryDescription = "Save a fact or preference the user explicitly asks you to remember.\n\n" +
		"Save one self-contained statement per call, written so it makes sense without this conversation. Do not save secrets, guesses, or anything the user did not ask you to remember.\n\n" +
		"The memory is active immediately and can be recalled in later sessions. Text that already exists in the same scope is refused; use memory_update to change an existing memory."

	updateMemoryDescription = "Change the text of a saved memory or pin it, when the user asks.\n\n" +
		"Pass the memory's id, scope and revision from memory_search or memory_list, and only the fields to change; omitted fields keep their current values. A pinned memory is included in every session, while other memories are recalled only when relevant.\n\n" +
		"If the revision changed, read the memory again with memory_list before deciding on a new change."

	deleteMemoryDescription = "Delete a saved memory permanently, when the user asks you to forget it.\n\n" +
		"Pass the memory's id, scope and revision from memory_search or memory_list. If the revision changed, read the memory again before deciding whether to delete it.\n\n" +
		"Deleting a memory does not change past conversations, and automatic memory may suggest the same fact again for review later."

	reviewMemoryDescription = "Approve or reject a memory that was saved automatically and is waiting for review.\n\n" +
		"Use it only when the user makes the decision. memory_list shows these memories with status pending; pass the id, scope and revision from there. Approving makes the memory active. Rejecting discards it and keeps the same fact from being suggested again soon.\n\n" +
		"If the revision changed, read the memory again before deciding on a new change."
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
	Scope  agentmemory.Scope `json:"scope" jsonschema_description:"Which memories to list: project for the current project, or user for preferences shared across projects."`
	Cursor string            `json:"cursor,omitzero" jsonschema_description:"The next_cursor from the previous memory_list result, copied exactly. Omit to start from the first page."`
	Limit  *int              `json:"limit,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum number of memories per page. Defaults to 100, which is also the maximum."`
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
	Scope   agentmemory.Scope `json:"scope" jsonschema_description:"Where to save it: project for a fact about the current project, or user for a preference shared across projects."`
	Content string            `json:"content" jsonschema:"minLength=1" jsonschema_description:"The fact or preference to remember, as one self-contained statement."`
}

type memoryItemArgs struct {
	Scope            agentmemory.Scope `json:"scope" jsonschema_description:"The memory's scope as returned with it: project or user."`
	ID               string            `json:"id" jsonschema:"minLength=1" jsonschema_description:"The memory's id, copied exactly from memory_search or memory_list."`
	ExpectedRevision uint64            `json:"expected_revision" jsonschema:"minimum=1" jsonschema_description:"The memory's revision from memory_search or memory_list. The change is refused if the memory has changed since."`
}

func (memoryItemArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{"expected_revision": {Maximum: new(float64(exactint.Maximum))}}}
}

type updateMemoryArgs struct {
	Item    memoryItemArgs `json:"item" jsonschema_description:"The memory to change, identified by its id, scope and revision."`
	Content *string        `json:"content,omitzero" jsonschema:"minLength=1" jsonschema_description:"New text for the memory. Omit to keep the current text."`
	Pinned  *bool          `json:"pinned,omitzero" jsonschema_description:"True to pin the memory, false to unpin it. Omit to keep the current setting."`
}

type reviewMemoryArgs struct {
	Item     memoryItemArgs             `json:"item" jsonschema_description:"The pending memory, identified by its id, scope and revision from memory_list."`
	Decision agentmemory.ReviewDecision `json:"decision" jsonschema_description:"Use approve to make the memory active or reject to discard it."`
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
	list, err := tool.NewFunc[listMemoryArgs, memoryPage](tool.FuncConfig{Name: listMemoriesTool, Effect: tool.EffectSafe, Description: listMemoriesDescription}, t.list)
	if err != nil {
		return nil, err
	}
	add, err := tool.NewFunc[addMemoryArgs, memoryView](tool.FuncConfig{Name: addMemoryTool, Description: addMemoryDescription}, t.add)
	if err != nil {
		return nil, err
	}
	update, err := tool.NewFunc[updateMemoryArgs, memoryView](tool.FuncConfig{Name: updateMemoryTool, Description: updateMemoryDescription}, t.update)
	if err != nil {
		return nil, err
	}
	remove, err := tool.NewFunc[memoryItemArgs, rpc.Ack](tool.FuncConfig{Name: deleteMemoryTool, Description: deleteMemoryDescription}, t.remove)
	if err != nil {
		return nil, err
	}
	review, err := tool.NewFunc[reviewMemoryArgs, rpc.Ack](tool.FuncConfig{Name: reviewMemoryTool, Description: reviewMemoryDescription}, t.review)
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
