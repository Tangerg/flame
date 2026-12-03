package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (a *app) recordLatestFeedback(source extension.ContributionSource, argument string) error {
	payload := strings.TrimSpace(argument)
	if payload == "" {
		return errors.New("provide the feedback payload as JSON")
	}
	sessionID := a.lifecycle.state.current.ID
	if !a.tasks.application(feedbackOperation,
		func(ctx context.Context) (string, error) {
			for reply, err := range a.runtime.RecentAssistantReplies(ctx, sessionID) {
				if err != nil {
					return "", err
				}
				if reply.Status == conversation.BlockStatusRunning {
					continue
				}
				request := protocol.FeedbackRequest{
					Source: &source, SessionID: sessionID, RunID: reply.RunID, ItemID: reply.ID, Payload: payload,
				}
				return reply.ID, a.runtime.RecordFeedback(ctx, request)
			}
			return "", errors.New("there is no finished assistant response for feedback")
		},
		func(itemID string, err error) {
			if err != nil {
				a.message("record feedback failed: " + err.Error())
				return
			}
			a.message("feedback recorded" + format.Separator + "assistant item " + shortIdentity(itemID))
		},
	) {
		return feedbackOperation.busy()
	}
	a.status.note("recording feedback")
	return nil
}
