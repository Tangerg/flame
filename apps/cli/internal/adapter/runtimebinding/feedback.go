package runtimebinding

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) RecordLatestFeedback(ctx context.Context, key protocol.SessionKey, source protocol.Source, payload jsontext.Value) (string, error) {
	store, err := r.CommandStore()
	if err != nil {
		return "", err
	}
	request := protocol.FeedbackRequest{SessionKey: key, Observation: protocol.Observation{Source: source, Payload: payload}}
	const method = "feedback.record"
	pending, err := store.FindWrite(method, request)
	if err != nil {
		return "", err
	}
	write := workbench.Write{Method: method, Intent: request}
	if pending != nil {
		write.Original = pending.CommandID
		write.Selection = pending.Selection
	} else {
		for reply, err := range r.RecentAssistantReplies(ctx, key) {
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
			write.Selection.Feedback = &workbench.FeedbackSelection{Target: reply.Feedback.Ref, Digest: reply.Feedback.Digest}
			break
		}
	}
	selected := write.Selection.Feedback
	if selected == nil {
		return "", errors.New("there is no finished assistant response for feedback")
	}
	request.Target, request.Digest = selected.Target, selected.Digest
	if err := protocol.ValidateWireTree(request); err != nil {
		return "", err
	}
	write.Request = request
	note, err := r.write(ctx, write, func(options protocol.CommandOptions) (*protocol.Annotation, error) {
		return r.client.RecordFeedback(ctx, request, options)
	})
	if err != nil {
		return "", err
	}
	if note.SessionID != key.SessionID || note.Target != selected.Target || note.Digest != selected.Digest || note.Source != source {
		return "", runtimeContractViolation("feedback response does not match the selected item")
	}
	return note.Target.ID, nil
}
