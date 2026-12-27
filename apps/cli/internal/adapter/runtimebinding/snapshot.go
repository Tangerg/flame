package runtimebinding

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetSession(ctx context.Context, id string) (conversation.View, error) {
	view, err := r.client.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: id})
	if err != nil {
		return conversation.View{}, classifyError(err)
	}
	return r.openView(ctx, id, view)
}

func (r *Connection) ReadSessionTranscript(ctx context.Context, id string) (conversation.View, error) {
	view, err := r.GetSession(ctx, id)
	if err != nil {
		return conversation.View{}, err
	}
	return r.LoadHistory(ctx, view)
}

func (r *Connection) LoadHistory(ctx context.Context, view conversation.View) (conversation.View, error) {
	if view.Items.NextCursor == "" {
		return view, nil
	}
	request := protocol.ListItemsRequest{
		SessionKey: view.Info.Key(), Order: protocol.ItemOrderDesc,
		PageQuery: protocol.PageQuery{Cursor: view.Items.NextCursor, Limit: new(conversation.MaximumPageRows)},
	}
	source := view.SessionView
	for page, err := range r.itemPages(ctx, request) {
		if err != nil {
			return conversation.View{}, err
		}
		source = source.Extend(*page)
	}
	return r.bindView(ctx, source, view, nil)
}

func (r *Connection) openView(ctx context.Context, id string, source *protocol.SessionView) (conversation.View, error) {
	if source == nil || source.Info.ID != id {
		return conversation.View{}, runtimeContractViolation("invalid snapshot for %q", id)
	}
	return r.bindView(ctx, *source, conversation.View{}, nil)
}

// The SDK owns membership and order. Reuse resolved bodies and attachments
// only for items the Runtime left unchanged.
func (r *Connection) bindView(ctx context.Context, source protocol.SessionView, previous conversation.View, revised []protocol.Item) (conversation.View, error) {
	view := conversation.View{SessionView: source, Workspace: previous.Workspace}
	if view.Workspace.ID != source.Info.WorkspaceID {
		bound, err := r.sessionWorkspace(ctx, source.Info.WorkspaceID)
		if err != nil {
			return conversation.View{}, err
		}
		view.Workspace = bound
	}
	key := source.Info.Key()
	for _, run := range source.Items.Runs {
		if run.Key() != key {
			return conversation.View{}, runtimeContractViolation("run %q has the wrong session history", run.ID)
		}
	}
	blocks := make(map[string]conversation.Block, len(source.Items.Data))
	for _, block := range previous.Transcript {
		blocks[block.ID] = block
	}
	for _, item := range revised {
		delete(blocks, item.ID)
	}
	for i, item := range slices.Backward(source.Items.Data) {
		if item.SessionKey != key {
			return conversation.View{}, runtimeContractViolation("item %s belongs to another session history", item.ID)
		}
		block, known := blocks[item.ID]
		if !known {
			if err := r.resolveItemBody(ctx, &source.Items.Data[i]); err != nil {
				return conversation.View{}, err
			}
			var err error
			block, err = r.projectItem(ctx, source.Items.Data[i])
			if err != nil {
				return conversation.View{}, err
			}
			blocks[item.ID] = block
		}
		view.Transcript = append(view.Transcript, block)
	}
	for _, request := range source.Requests {
		if request.SessionKey != key {
			return conversation.View{}, runtimeContractViolation("request %s belongs to another session history", request.ID)
		}
		prompt, err := projectRequest(request, blocks[request.ItemID])
		if err != nil {
			return conversation.View{}, err
		}
		view.Interrupts = append(view.Interrupts, prompt)
	}
	return view, nil
}

func (r *Connection) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	source, events, err := r.client.WatchSession(streamCtx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: id}})
	if err != nil {
		cancel()
		return conversation.Observation{}, classifyError(err)
	}
	view, err := r.openView(streamCtx, id, source)
	if err != nil {
		cancel()
		return conversation.Observation{}, err
	}
	return conversation.Observation{Snapshot: view, Updates: func(yield func(conversation.SessionUpdate, error) bool) {
		defer cancel()
		for event, err := range events {
			if err != nil {
				yield(conversation.SessionUpdate{}, classifyError(err))
				return
			}
			update, err := r.follow(streamCtx, view, event)
			if !yield(update, err) || err != nil {
				return
			}
			if update.Snapshot != nil {
				view = *update.Snapshot
			}
		}
	}}, nil
}

func (r *Connection) follow(ctx context.Context, view conversation.View, event protocol.SessionEvent) (conversation.SessionUpdate, error) {
	switch {
	case event.Preview != nil:
		return conversation.SessionUpdate{Preview: event.Preview}, nil
	case event.PreviewEnd != nil:
		return conversation.SessionUpdate{PreviewEnd: event.PreviewEnd}, nil
	case event.Change != nil:
		source, err := view.Apply(*event.Change)
		if err != nil {
			return conversation.SessionUpdate{}, runtimeContractViolation("invalid session change")
		}
		next, err := r.bindView(ctx, source, view, event.Change.Items)
		if err != nil {
			return conversation.SessionUpdate{}, err
		}
		return conversation.SessionUpdate{Snapshot: &next}, nil
	case event.Reset == nil:
		return conversation.SessionUpdate{}, runtimeContractViolation("empty session notification")
	case event.Reset.Reason == protocol.ResetHistoryChanged:
		return conversation.SessionUpdate{}, conversation.ErrDisconnected
	default:
		return conversation.SessionUpdate{}, fmt.Errorf("%w: %s", conversation.ErrNotFound, event.Reset.Reason)
	}
}
