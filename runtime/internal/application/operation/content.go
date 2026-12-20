package operation

import (
	"context"
	"errors"
	"time"
)

const (
	StagingLifetime = time.Hour
	StagingCapacity = 256 << 20
)

var ErrStagingFull = errors.New("content staging capacity exhausted")

type StagedContent struct {
	Ref, Purpose, Name, MediaType, SHA256 string
	ExpiresAt                             time.Time
	Data                                  []byte
}

type ContentStore interface {
	PublishContent(context.Context, string, StagedContent, time.Time) error
	ReadContent(context.Context, string, time.Time) (StagedContent, bool, error)
}

// Recovery can run without the original principal in its context. Capture
// this namespace with the accepted intent, before any external write.
func ContentOwner(ctx context.Context) string { return ScopedKey(ctx, "content") }
