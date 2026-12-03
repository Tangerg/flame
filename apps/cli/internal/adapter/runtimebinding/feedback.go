package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) RecordFeedback(ctx context.Context, request protocol.FeedbackRequest) error {
	if err := protocol.ValidateWireTree(request); err != nil {
		return err
	}
	options := r.commandOptions()
	return classifyError(r.client.CreateFeedback(ctx, request, options))
}
