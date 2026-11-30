package client

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

// QueryJSON reads a registered unary Runtime query for a declarative client view.
func (r *Client) QueryJSON(ctx context.Context, name string, input jsontext.Value, options protocol.CallOptions) (jsontext.Value, error) {
	meta, found := lookupMethod(name)
	if !found || meta.Kind != unaryMethod || meta.Operation != queryOperation {
		return nil, protocol.NewFailure(protocol.ErrMethodNotFound, "unknown runtime query")
	}
	if input.Kind() != '{' {
		return nil, protocol.NewFailure(protocol.ErrInvalidParams, "query parameters must be an object")
	}
	if r == nil {
		return nil, ErrClosed
	}
	result, err := r.invokeOperation(ctx, name, input, options.Metadata())
	if err != nil {
		return nil, err
	}
	if result.Failure != nil {
		return nil, result.Failure
	}
	return json.Marshal(result.Value, json.Deterministic(true))
}
