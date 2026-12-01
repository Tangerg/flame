package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type Feedback struct{ runtime *Connection }

func (f *Feedback) Record(ctx context.Context, request protocol.FeedbackRequest) error {
	r := f.runtime
	if err := protocol.ValidateWireTree(request); err != nil {
		return err
	}
	options := r.commandOptions()
	return classifyError(r.client.CreateFeedback(ctx, request, options))
}
