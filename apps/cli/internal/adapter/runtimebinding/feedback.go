package runtimebinding

import (
	"context"
	"encoding/json/jsontext"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// RecordLatestFeedback returns the reply that has it. This is an earlier one
// when the same feedback for that had no answer yet.
func (c *Connection) RecordLatestFeedback(ctx context.Context, key protocol.SessionKey, source protocol.Source, payload jsontext.Value) (string, error) {
	const method = "feedback.record"
	request := protocol.FeedbackRequest{SessionKey: key, Observation: protocol.Observation{Source: source, Payload: payload}}
	action := request
	reply, err := c.latestReply(ctx, key)
	if err != nil {
		return "", err
	}
	request.Target, request.Digest = protocol.Ref{Type: "Item", ID: reply.ID}, reply.EvidenceDigest
	note, err := c.carryOut(ctx, journal.Write{Method: method, Action: action}, c.command(method, request, c.client.RecordFeedback))
	if err != nil {
		return "", err
	}
	if note.SessionID != key.SessionID || note.Source != source {
		return "", runtimeContractViolation("feedback response does not match the session")
	}
	return note.Target.ID, nil
}

func (c *Connection) latestReply(ctx context.Context, key protocol.SessionKey) (conversation.Block, error) {
	for reply, err := range c.RecentAssistantReplies(ctx, key) {
		switch {
		case err != nil:
			return conversation.Block{}, err
		case reply.Status == conversation.BlockStatusRunning:
			continue
		case reply.EvidenceDigest == "":
			return conversation.Block{}, protocol.ErrSourceUnsettled
		}
		return reply, nil
	}
	return conversation.Block{}, errors.New("there is no finished assistant response for feedback")
}
