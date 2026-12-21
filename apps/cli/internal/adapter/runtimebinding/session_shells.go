package runtimebinding

import (
	"context"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListSessionShells(ctx context.Context, sessionID string) ([]protocol.Shell, error) {
	var out []protocol.Shell
	var pages pagination.Traversal
	for {
		page, err := r.client.ListShells(ctx, protocol.ListShellsRequest{SessionID: sessionID, PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}})
		if err != nil {
			return nil, classifyError(err)
		}
		out = append(out, page.Data...)
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, runtimeContractViolation("list shells: %v", err)
		}
		if pages.Cursor() == "" {
			break
		}
	}
	if err := requireUniqueIdentities("list shells", out, func(sh protocol.Shell) string { return sh.ID }); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Connection) StopSessionShell(ctx context.Context, ref protocol.ShellKey) error {
	_, err := r.submit(ctx, "shells.stop", protocol.StopShellRequest{ShellKey: ref}, r.client.StopShell)
	return classifyError(err)
}
func (r *Connection) ReleaseSessionShell(ctx context.Context, ref protocol.ReleaseShellRequest) error {
	_, err := r.submit(ctx, "shells.release", ref, r.client.ReleaseShell)
	return classifyError(err)
}

func (r *Connection) FollowSessionShell(ctx context.Context, request protocol.WatchShellRequest) iter.Seq2[conversation.ShellOutput, error] {
	return func(yield func(conversation.ShellOutput, error) bool) {
		_, events, err := r.client.WatchShell(ctx, request)
		if err != nil {
			yield(conversation.ShellOutput{}, classifyError(err))
			return
		}
		for event, err := range events {
			if err != nil {
				yield(conversation.ShellOutput{}, classifyError(err))
				return
			}
			switch {
			case event.Data != nil:
				page := event.Data
				if !yield(conversation.ShellOutput{Text: string(page.Bytes), Next: page.Next, HasMore: page.HasMore}, nil) {
					return
				}
			case event.Exit != nil:
				yield(conversation.ShellOutput{Next: event.Exit.Next, Exit: event.Exit}, nil)
				return
			case event.Gap != nil:
				yield(conversation.ShellOutput{}, protocol.NewFailure(protocol.ErrOutputReleased, "Shell output is unavailable before byte "+event.Gap.First))
				return
			default:
				yield(conversation.ShellOutput{}, runtimeContractViolation("empty shell event"))
				return
			}
		}
	}
}

func (r *Connection) ReadShellCommand(ctx context.Context, key protocol.SessionKey, sh protocol.Shell) (string, error) {
	item, err := r.client.GetItem(ctx, protocol.GetItemRequest{SessionKey: key, ItemID: sh.ItemID})
	if err != nil {
		return "", classifyError(err)
	}
	if item.SessionKey != key || item.ID != sh.ItemID || item.RunID != sh.RunID {
		return "", runtimeContractViolation("unexpected item for shell %q", sh.ID)
	}
	if err := r.resolveItemBody(ctx, item); err != nil {
		return "", err
	}
	if item.Body.Type != protocol.BodyTool || item.Body.Target == nil || *item.Body.Target == "" {
		return "", runtimeContractViolation("missing command for shell %q", sh.ID)
	}
	return *item.Body.Target, nil
}
