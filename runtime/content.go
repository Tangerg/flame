package runtime

import (
	"context"
	"crypto/rand"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Runtime) StageContent(ctx context.Context, upload protocol.Upload) (*protocol.ContentDecision, error) {
	endpoint, err := r.endpoint(ctx)
	if err != nil {
		return nil, err
	}
	decision, _, err := endpoint.StageContent(ctx, upload, rand.Text(), protocol.ContentDigest(upload.Data))
	if err != nil {
		return nil, err
	}
	return &decision, nil
}

func (r *Runtime) ReadContent(ctx context.Context, ref string) ([]byte, error) {
	endpoint, err := r.endpoint(ctx)
	if err != nil {
		return nil, err
	}
	c, err := endpoint.ReadContent(ctx, ref)
	if err != nil {
		return nil, err
	}
	return c.Data, nil
}
