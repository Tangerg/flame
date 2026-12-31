package operation

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
)

const (
	StagingLifetime = time.Hour
	StagingCapacity = 256 << 20

	// Private content cannot be read through a client file reference.
	PrivatePurpose = "private."
	PageBlock      = PrivatePurpose + "page-block"
)

var ErrStagingFull = errors.New("content staging capacity exhausted")

type ContentScope struct {
	Principal string

	// HistoryID guards publication. The session owns the bytes until
	// expiry, deletion or replacement, including across later rollbacks.
	SessionID, HistoryID string
}

type StagedContent struct {
	Ref, Purpose, Name, MediaType, SHA256 string
	ExpiresAt                             time.Time
	Data                                  []byte
}

type ContentStore interface {
	// PublishContent commits all parts under one principal and history or none.
	// Publishing the same page block renews its lifetime and counts it once.
	PublishContent(context.Context, ContentScope, time.Time, ...StagedContent) error
	ContentAvailable(context.Context, string, time.Time) (bool, error)
	ReadContent(context.Context, string, time.Time) (StagedContent, bool, error)
}

// Recovery can run without the original principal in its context. Capture
// this namespace with the accepted intent, before any external write.
func ContentOwner(ctx context.Context) string {
	if b, ok := ComponentFrom(ctx); ok && b.Effective.Scope == extension.ComponentScopeFile {
		return ScopedKey(ctx, "file-use\x00"+b.Acquired.ID)
	}
	return ScopedKey(ctx, "content")
}
