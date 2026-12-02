package runtime

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

// QueryJSON reads a registered unary Runtime query for a declarative client view.
func (r *Runtime) QueryJSON(ctx context.Context, name string, input jsontext.Value, options protocol.CallOptions) (jsontext.Value, error) {
	endpoint, err := r.endpoint(ctx)
	if err != nil {
		return nil, err
	}
	if !delivery.Contract().HasUnaryQuery(name) {
		return nil, protocol.NewFailure(protocol.ErrMethodNotFound, "unknown runtime query")
	}
	if input.Kind() != '{' {
		return nil, protocol.NewFailure(protocol.ErrInvalidParams, "query parameters must be an object")
	}
	result := endpoint.InvokeWire(ctx, delivery.Name(name), input, options.Metadata())
	if result.Failure != nil {
		return nil, result.Failure
	}
	return json.Marshal(result.Value, json.Deterministic(true))
}
