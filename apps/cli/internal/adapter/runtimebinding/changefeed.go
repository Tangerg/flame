package runtimebinding

import (
	"context"
	"iter"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) Subscribe(ctx context.Context, request protocol.WatchRuntimeRequest) (iter.Seq2[protocol.CatalogEvent, error], error) {
	start, events, err := r.client.WatchRuntime(ctx, request)
	if err != nil {
		return nil, classifyError(err)
	}
	if start == nil || events == nil {
		return nil, runtimeContractViolation("watch runtime returned an incomplete stream")
	}
	return func(yield func(protocol.CatalogEvent, error) bool) {
		for event, err := range events {
			if err != nil {
				yield(protocol.CatalogEvent{}, classifyError(err))
				return
			}
			if !yield(event, nil) {
				return
			}
		}
	}, nil
}
