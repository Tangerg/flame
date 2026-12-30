package runtimebinding

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) GetSession(ctx context.Context, id string) (conversation.View, error) {
	view, err := c.client.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: id})
	if err != nil {
		return conversation.View{}, classifyError(err)
	}
	return c.openView(ctx, view)
}

func (c *Connection) ReadSessionTranscript(ctx context.Context, id string) (conversation.View, error) {
	view, err := c.GetSession(ctx, id)
	if err != nil {
		return conversation.View{}, err
	}
	return c.loadHistory(ctx, view, "")
}

func (c *Connection) loadHistory(ctx context.Context, view conversation.View, runID string) (conversation.View, error) {
	pages := pagination.FromCursor(view.Items.NextCursor)
	var earlier []conversation.HistoryPage
	for pages.Cursor() != "" {
		page, err := c.earlierPage(ctx, view.Info.Key(), runID, &pages, &c.discovery.Limits.PageSize)
		if err != nil {
			return conversation.View{}, err
		}
		earlier = append(earlier, page)
	}
	return view.WithEarlier(earlier...), nil
}

func (c *Connection) ReadEarlier(ctx context.Context, key protocol.SessionKey, cursor string) (conversation.HistoryPage, error) {
	pages := pagination.FromCursor(cursor)
	return c.earlierPage(ctx, key, "", &pages, nil)
}

func (c *Connection) earlierPage(ctx context.Context, key protocol.SessionKey, runID string, pages *pagination.Traversal, limit *int) (conversation.HistoryPage, error) {
	page, err := c.readItemPage(ctx, protocol.ListItemsRequest{
		SessionKey: key, RunID: runID, Order: protocol.ItemOrderDesc,
		PageQuery: protocol.PageQuery{Cursor: pages.Cursor(), Limit: limit},
	}, pages)
	if err != nil {
		return conversation.HistoryPage{}, err
	}
	blocks, err := c.bindItems(ctx, page.Data)
	if err != nil {
		return conversation.HistoryPage{}, err
	}
	return conversation.HistoryPage{Items: *page, Blocks: blocks}, nil
}

func (c *Connection) openView(ctx context.Context, source *protocol.SessionView) (conversation.View, error) {
	bound, err := c.sessionWorkspace(ctx, source.Info.WorkspaceID)
	if err != nil {
		return conversation.View{}, err
	}
	blocks, err := c.bindItems(ctx, source.Items.Data)
	if err != nil {
		return conversation.View{}, err
	}
	return projectView(*source, bound, blocks)
}

func projectView(source protocol.SessionView, bound workspace.Binding, blocks conversation.Blocks) (conversation.View, error) {
	view := conversation.View{SessionView: source, Workspace: bound, Blocks: blocks}
	for _, request := range source.Requests {
		prompt, err := projectRequest(request, view.Blocks[request.ItemID])
		if err != nil {
			return conversation.View{}, err
		}
		view.Interrupts = append(view.Interrupts, prompt)
	}
	return view, nil
}

func (c *Connection) bindItems(ctx context.Context, items []protocol.Item) (conversation.Blocks, error) {
	blocks := make(conversation.Blocks, len(items))
	for i := range items {
		item := &items[i]
		if err := c.resolveItemBody(ctx, item); err != nil {
			return nil, err
		}
		block, err := c.projectItem(ctx, *item)
		if err != nil {
			return nil, err
		}
		blocks[item.ID] = &block
	}
	return blocks, nil
}

func (c *Connection) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	return c.observe(ctx, protocol.GetSessionSnapshotRequest{SessionID: id}, "")
}

func (c *Connection) ObserveRun(ctx context.Context, admitted protocol.RunAdmission) (conversation.Observation, error) {
	return c.observe(ctx, protocol.GetSessionSnapshotRequest{SessionID: admitted.SessionID, RootRunID: admitted.RunID}, admitted.HistoryID)
}

func (c *Connection) observe(ctx context.Context, request protocol.GetSessionSnapshotRequest, historyID string) (conversation.Observation, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	source, events, err := c.client.WatchSession(streamCtx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: request})
	if err != nil {
		cancel()
		return conversation.Observation{}, classifyError(err)
	}
	if request.RootRunID != "" && source.Info.HistoryID != historyID {
		cancel()
		return conversation.Observation{}, fmt.Errorf("session history changed while following run %s: %w", request.RootRunID, protocol.ErrHistoryChanged)
	}
	view, err := c.openView(streamCtx, source)
	if err == nil && request.RootRunID != "" {
		view, err = c.loadHistory(streamCtx, view, request.RootRunID)
	}
	if err != nil {
		cancel()
		return conversation.Observation{}, err
	}
	bound := view.Workspace
	return conversation.Observation{Snapshot: view, Updates: func(yield func(conversation.SessionEvent, error) bool) {
		defer cancel()
		for event, err := range events {
			if err != nil {
				yield(conversation.SessionEvent{}, classifyError(err))
				return
			}
			update, err := c.follow(streamCtx, &bound, event)
			if !yield(update, err) || err != nil {
				return
			}
		}
	}}, nil
}

func (c *Connection) follow(ctx context.Context, bound *workspace.Binding, event protocol.SessionEvent) (conversation.SessionEvent, error) {
	switch {
	case event.Preview != nil:
		return conversation.SessionEvent{Preview: event.Preview}, nil
	case event.PreviewEnd != nil:
		return conversation.SessionEvent{PreviewEnd: event.PreviewEnd}, nil
	case event.Change != nil:
		change := *event.Change
		if bound.ID != change.Info.WorkspaceID {
			updated, err := c.sessionWorkspace(ctx, change.Info.WorkspaceID)
			if err != nil {
				return conversation.SessionEvent{}, err
			}
			*bound = updated
		}
		blocks, err := c.bindItems(ctx, change.Items)
		if err != nil {
			return conversation.SessionEvent{}, err
		}
		resolved := *bound
		return conversation.SessionEvent{Change: func(view conversation.View) (conversation.View, error) {
			source, err := view.SessionView.Apply(change)
			if err != nil {
				return conversation.View{}, runtimeContractViolation("invalid session change")
			}
			return projectView(source, resolved, view.Blocks.With(blocks))
		}}, nil
	case event.Reset == nil:
		return conversation.SessionEvent{}, runtimeContractViolation("empty session notification")
	case event.Reset.Reason == protocol.ResetHistoryChanged:
		return conversation.SessionEvent{}, conversation.ErrDisconnected
	default:
		return conversation.SessionEvent{}, fmt.Errorf("%w: %s", conversation.ErrNotFound, event.Reset.Reason)
	}
}
