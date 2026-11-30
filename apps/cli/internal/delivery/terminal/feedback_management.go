package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type feedbackScreens struct {
	screenHost
	service Feedback
	runs    *runs
}

func (f *feedbackScreens) recordLatest(source extension.ContributionSource, argument string) error {
	ratingText, note, _ := strings.Cut(strings.TrimSpace(argument), " ")
	rating := protocol.FeedbackRating(ratingText)
	if err := protocol.ValidateWireTree(protocol.FeedbackRequest{Rating: rating}); err != nil {
		return fmt.Errorf("rating must be %s or %s, optionally followed by a note", protocol.FeedbackPositive, protocol.FeedbackNegative)
	}
	runID, itemID := latestAssistantTarget(f.runs.conversation().Blocks())
	if itemID == "" {
		return errors.New("there is no finished assistant response to rate")
	}
	request := protocol.FeedbackRequest{
		Source: &source, SessionID: f.session.current.ID, RunID: runID, ItemID: itemID,
		Rating: rating, Text: strings.TrimSpace(note),
	}
	f.status.note("recording feedback")
	if !f.tasks.application(feedbackOperation,
		func(ctx context.Context) (protocol.FeedbackRequest, error) {
			return request, f.service.Record(ctx, request)
		},
		func(recorded protocol.FeedbackRequest, err error) {
			if err != nil {
				f.message("record feedback failed: " + err.Error())
				return
			}
			f.message("feedback recorded · " + string(recorded.Rating) + format.Separator + "assistant item " + shortIdentity(recorded.ItemID))
		},
	) {
		return feedbackOperation.busy()
	}
	return nil
}

func latestAssistantTarget(blocks []conversation.Block) (string, string) {
	for index := len(blocks) - 1; index >= 0; index-- {
		block := blocks[index]
		if block.Kind == conversation.BlockAssistant && block.Status != conversation.BlockStatusRunning {
			return block.RunID, block.ID
		}
	}
	return "", ""
}
