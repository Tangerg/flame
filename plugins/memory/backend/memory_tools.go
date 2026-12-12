package main

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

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
	listMemoriesDescription = "List saved memories in one scope, including those awaiting review.\n\n" +
		"Pending memories come first, then pinned ones, then the most recently updated. Each has the id, scope and revision that memory_update, memory_delete and memory_review need. Find memories by topic with memory_search.\n\n" +
		"When next_cursor is present, pass it as cursor for the next page. capacity is the most memories a scope can hold."

	addMemoryDescription = "Save a fact or preference the user explicitly asks you to remember.\n\n" +
		"Save one self-contained statement per call that makes sense without this conversation. Never save secrets or guesses. The memory is active at once and recalled in later sessions. Text already saved in the same scope is refused; change an existing memory with memory_update."

	updateMemoryDescription = "Edit or pin a saved memory when the user asks.\n\n" +
		"Set item.expected_revision to the revision from memory_search or memory_list. Include only the fields to change. Pin a memory to include it in future sessions within its scope."

	deleteMemoryDescription = "Delete a saved memory permanently when the user asks you to forget a fact or preference.\n\n" +
		"Copy scope and id from memory_search or memory_list and pass revision as expected_revision. Past conversations are unchanged, and automatic memory may suggest the same fact again later."

	reviewMemoryDescription = "Approve or reject an automatically saved memory awaiting review.\n\n" +
		"Use it only on the user's decision. memory_list shows these memories with status pending. Approving activates the memory. Rejecting discards it and suppresses similar suggestions for a while. If the revision changed, read the memory again before deciding."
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
	UpdatedAt time.Time          `json:"updated_at"`
}

func viewMemory(item agentmemory.Item) memoryView {
	return memoryView{ID: item.ID().String(), Revision: item.Revision(), Scope: item.Scope(), Project: item.Project(),
		Content: item.Content(), Origin: item.Origin(), Status: item.Status(), Pinned: item.Pinned(),
		SessionID: item.SessionID().String(), UpdatedAt: item.UpdatedAt()}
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
	Scope  agentmemory.Scope `json:"scope" jsonschema_description:"Use project for this project or user for preferences across projects."`
	Cursor string            `json:"cursor,omitzero" jsonschema_description:"Use next_cursor from the previous result. Omit for the first page."`
	Limit  *int              `json:"limit,omitzero" jsonschema:"minimum=1" jsonschema_description:"Maximum memories per page, up to 100. Defaults to 100."`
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
	Scope   agentmemory.Scope `json:"scope" jsonschema_description:"Use project for project facts or user for preferences that apply across projects."`
	Content string            `json:"content" jsonschema:"minLength=1" jsonschema_description:"One self-contained fact or preference."`
}

type memoryItemArgs struct {
	Scope            agentmemory.Scope `json:"scope" jsonschema_description:"The memory's scope: project or user."`
	ID               string            `json:"id" jsonschema:"minLength=1" jsonschema_description:"Memory ID from memory_search or memory_list."`
	ExpectedRevision uint64            `json:"expected_revision" jsonschema:"minimum=1" jsonschema_description:"Revision returned with that memory. Read it again if the revision has changed."`
}

func (memoryItemArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{"expected_revision": {Maximum: new(float64(exactint.Maximum))}}}
}

type updateMemoryArgs struct {
	Item    memoryItemArgs `json:"item" jsonschema_description:"Identify the saved memory by scope, id and expected_revision."`
	Content *string        `json:"content,omitzero" jsonschema:"minLength=1" jsonschema_description:"New text. Omit to keep the current text."`
	Pinned  *bool          `json:"pinned,omitzero" jsonschema_description:"True to pin, false to unpin. Omit to keep the current setting."`
}

type reviewMemoryArgs struct {
	Item     memoryItemArgs             `json:"item" jsonschema_description:"Identify the pending memory by scope, id and expected_revision from memory_list."`
	Decision agentmemory.ReviewDecision `json:"decision" jsonschema_description:"Use approve to activate the memory or reject to discard it."`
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
	list, err := pluginsdk.NewTool[listMemoryArgs, memoryPage](pluginsdk.ToolConfig{Name: listMemoriesTool, Title: "List saved memories", Effect: tool.EffectSafe, Description: listMemoriesDescription}, t.list)
	if err != nil {
		return nil, err
	}
	add, err := pluginsdk.NewTool[addMemoryArgs, memoryView](pluginsdk.ToolConfig{Name: addMemoryTool, Title: "Save a memory", Description: addMemoryDescription}, t.add)
	if err != nil {
		return nil, err
	}
	update, err := pluginsdk.NewTool[updateMemoryArgs, memoryView](pluginsdk.ToolConfig{Name: updateMemoryTool, Title: "Update a memory", Description: updateMemoryDescription}, t.update)
	if err != nil {
		return nil, err
	}
	remove, err := pluginsdk.NewTool[memoryItemArgs, rpc.Ack](pluginsdk.ToolConfig{Name: deleteMemoryTool, Title: "Delete a memory", Description: deleteMemoryDescription}, t.remove)
	if err != nil {
		return nil, err
	}
	review, err := pluginsdk.NewTool[reviewMemoryArgs, rpc.Ack](pluginsdk.ToolConfig{Name: reviewMemoryTool, Title: "Review a pending memory", Description: reviewMemoryDescription}, t.review)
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
	admitted, err := pluginsdk.ToolInput(ctx)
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
	if _, known := errors.AsType[*frame.Refusal](err); known && !errors.Is(err, frame.ErrOutcomeUnknown) {
		return pluginsdk.DefiniteToolFailure(wrapped)
	}
	return wrapped
}

func memoryToolReceipt(ctx context.Context, db framesqlite.Database, input pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	switch input.Method {
	case addMemoryTool, updateMemoryTool, deleteMemoryTool, reviewMemoryTool:
	default:
		return pluginsdk.ToolReceipt{}, nil
	}
	receipt, err := pluginstorage.ReadReceipt(ctx, db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	value, err := pluginsdk.DecodeReply[jsontext.Value](receipt.Reply)
	return pluginsdk.ToolReceiptFrom(value, err, func(err error) error { return memoryToolFailure(input.Method, err) })
}
