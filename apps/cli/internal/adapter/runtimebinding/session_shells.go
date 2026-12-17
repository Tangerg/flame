package runtimebinding

import (
	"context"
	"encoding/base64"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListSessionShells(ctx context.Context, sessionID string) ([]protocol.SessionShell, error) {
	list, err := r.client.ListSessionShells(ctx, protocol.GetSessionRequest{SessionID: sessionID}, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	if list == nil {
		return nil, runtimeContractViolation("list session shells returned nil")
	}
	if err := requireUniqueIdentities("list session shells", list.Data, func(sh protocol.SessionShell) string { return sh.ID }); err != nil {
		return nil, err
	}
	return list.Data, nil
}

func (r *Connection) StopSessionShell(ctx context.Context, ref protocol.SessionShellRequest) error {
	return classifyError(r.client.StopSessionShell(ctx, ref, r.callOptions()))
}

func (r *Connection) ReleaseSessionShell(ctx context.Context, ref protocol.SessionShellRequest) error {
	return classifyError(r.client.ReleaseSessionShell(ctx, ref, r.callOptions()))
}

func (r *Connection) FollowSessionShell(ctx context.Context, request protocol.ReadSessionShellRequest) iter.Seq2[conversation.ShellOutput, error] {
	return func(yield func(conversation.ShellOutput, error) bool) {
		ack, pages, err := r.client.SubscribeSessionShell(ctx, request, r.subscriptionOptions())
		if err != nil {
			yield(conversation.ShellOutput{}, classifyError(err))
			return
		}
		if ack == nil || pages == nil {
			yield(conversation.ShellOutput{}, runtimeContractViolation("subscribe session shell returned an incomplete stream"))
			return
		}
		for page, err := range pages {
			if err != nil {
				yield(conversation.ShellOutput{}, classifyError(err))
				return
			}
			data, err := base64.StdEncoding.DecodeString(page.Base64)
			if err != nil || page.NextOffset-page.Offset != int64(len(data)) {
				yield(conversation.ShellOutput{}, runtimeContractViolation("invalid shell output page at byte %d", page.Offset))
				return
			}
			output := conversation.ShellOutput{
				Text: string(data), NextOffset: page.NextOffset, HasMore: page.HasMore,
				Exit: page.Exit, Dropped: page.Dropped, Issue: page.Issue,
			}
			if !yield(output, nil) {
				return
			}
		}
	}
}
