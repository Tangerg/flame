package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) RecordFeedback(ctx context.Context, request protocol.FeedbackRequest) error {
	if err := protocol.ValidateWireTree(request); err != nil {
		return err
	}
	options := r.commandOptions()
	_, err := r.client.RecordFeedback(ctx, request, options)
	return classifyError(err)
}
