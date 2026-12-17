package runtimebinding

import (
	"context"
	"encoding/base64"
	"iter"
	"time"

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

// A retained log can grow independently of Run events. Drain available pages
// immediately and wait only at the live edge of the original process.
func (r *Connection) FollowSessionShell(ctx context.Context, ref protocol.SessionShellRequest) iter.Seq2[conversation.ShellOutput, error] {
	return func(yield func(conversation.ShellOutput, error) bool) {
		request := protocol.ReadSessionShellRequest{SessionShellRequest: ref}
		first := true
		for ctx.Err() == nil {
			page, err := r.client.ReadSessionShell(ctx, request, r.callOptions())
			if err != nil {
				yield(conversation.ShellOutput{}, classifyError(err))
				return
			}
			if page == nil || page.ShellID != ref.ShellID || page.Offset != request.Offset {
				yield(conversation.ShellOutput{}, runtimeContractViolation("shell output does not match the requested log and offset"))
				return
			}
			data, err := base64.StdEncoding.DecodeString(page.Base64)
			if err != nil || page.NextOffset-page.Offset != int64(len(data)) || page.HasMore && len(data) == 0 {
				yield(conversation.ShellOutput{}, runtimeContractViolation("invalid shell output page at byte %d", request.Offset))
				return
			}
			output := conversation.ShellOutput{
				Text: string(data), HasMore: page.HasMore,
				Exit: page.Exit, Dropped: page.Dropped, Issue: page.Issue,
			}
			if first || len(data) > 0 || output.Exit != nil || output.Issue != "" || output.Dropped {
				if !yield(output, nil) {
					return
				}
				first = false
			}
			request.Offset = page.NextOffset
			if page.HasMore {
				continue
			}
			if page.Exit != nil || page.Issue != "" || page.Dropped {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
}
