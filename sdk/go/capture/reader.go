package capture

import (
	"context"
	"errors"
	"io"

	frame "github.com/Tangerg/frame/sdk/go"
)

// Reader ends with its context. That stops the next read, but cannot interrupt a
// source that is already blocking.
type Reader struct {
	context context.Context
	source  io.Reader
}

func NewReader(ctx context.Context, source io.Reader) *Reader {
	return &Reader{context: ctx, source: source}
}

func (r *Reader) Read(buffer []byte) (int, error) {
	if err := frame.ContextError(r.context); err != nil {
		return 0, err
	}
	n, err := r.source.Read(buffer)
	if canceled := frame.ContextError(r.context); canceled != nil {
		return n, errors.Join(err, canceled)
	}
	return n, err
}
