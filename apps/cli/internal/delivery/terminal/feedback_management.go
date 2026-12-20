package terminal

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (a *app) recordLatestFeedback(source protocol.Source, argument string) error {
	payload := strings.TrimSpace(argument)
	if payload == "" {
		return errors.New("provide the feedback payload as JSON")
	}
	key := a.lifecycle.state.current.Key()
	if !a.tasks.application(feedbackOperation,
		func(ctx context.Context) (string, error) {
			for reply, err := range a.runtime.RecentAssistantReplies(ctx, key) {
				if err != nil {
					return "", err
				}
				if reply.Status == conversation.BlockStatusRunning {
					continue
				}
				if reply.Feedback == nil {
					return "", protocol.ErrSourceUnsettled
				}
				if !slices.Contains(reply.Feedback.Sources, source) {
					return "", protocol.ErrSourceChanged
				}
				request := protocol.FeedbackRequest{SessionKey: key, Observation: protocol.Observation{Source: source, Target: reply.Feedback.Ref, Digest: reply.Feedback.Digest, Payload: []byte(payload)}}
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
