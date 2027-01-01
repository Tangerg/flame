package runtimebinding

import (
	"context"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) ListSessionShells(ctx context.Context, sessionID string) ([]protocol.Shell, error) {
	return c.catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Shell], error) {
		return c.client.ListShells(ctx, protocol.ListShellsRequest{SessionID: sessionID, PageQuery: q})
	}, func(sh protocol.Shell) string { return sh.ID })
}

func (c *Connection) StopSessionShell(ctx context.Context, ref protocol.ShellKey) error {
	_, err := c.submit(ctx, "shells.stop", ref, c.client.StopShell)
	return err
}

func (c *Connection) ReleaseSessionShell(ctx context.Context, ref protocol.ReleaseShellRequest) error {
	_, err := c.change(ctx, "shells.release", ref.ShellKey, ref, c.client.ReleaseShell)
	return err
}

func (c *Connection) FollowSessionShell(ctx context.Context, request protocol.WatchShellRequest) iter.Seq2[conversation.ShellOutput, error] {
	return func(yield func(conversation.ShellOutput, error) bool) {
		_, events, err := c.client.WatchShell(ctx, request)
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
			default:
				yield(conversation.ShellOutput{}, runtimeContractViolation("empty shell event"))
				return
			}
		}
	}
}

func (c *Connection) ReadShellCommand(ctx context.Context, key protocol.SessionKey, sh protocol.Shell) (string, error) {
	item, err := c.client.GetItem(ctx, protocol.GetItemRequest{SessionKey: key, ItemID: sh.ItemID})
	if err != nil {
		return "", classifyError(err)
	}
	if item.SessionKey != key || item.ID != sh.ItemID || item.RunID != sh.RunID {
		return "", runtimeContractViolation("unexpected item for shell %q", sh.ID)
	}
	if err := c.resolveItemBody(ctx, item); err != nil {
		return "", err
	}
	if item.Body.Type != protocol.BodyTool || item.Body.Target == nil || *item.Body.Target == "" {
		return "", runtimeContractViolation("missing command for shell %q", sh.ID)
	}
	return *item.Body.Target, nil
}
