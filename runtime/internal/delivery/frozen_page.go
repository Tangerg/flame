package delivery

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const frozenPurpose = privatePurpose + "page"

type frozenCursor struct {
	Filter string `json:"filter"`
	Ref    string `json:"ref"`
	Offset int    `json:"offset"`
}

// Freeze projected evidence, never an open SQLite transaction or a grant
// to retrieve an internal snapshot over the public content route.
func frozenPage[T any](ctx context.Context, s *handler, source protocol.SessionKey, method Name, filter any, cursor string, size int, read func() ([]T, error)) (*protocol.Page[T], error) {
	encoded, err := json.Marshal(filter, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	prefix := method.String() + "."
	digest := protocol.ContentDigest(encoded)
	pos := frozenCursor{Filter: digest}
	var values []T
	if cursor == "" {
		values, err = read()
		if err != nil {
			return nil, err
		}
		if len(values) > size {
			data, err := json.Marshal(values, json.Deterministic(true))
			if err != nil {
				return nil, err
			}
			pos.Ref = rand.Text()
			now := time.Now().UTC()
			if err := s.Store.PublishContent(ctx, operation.ContentOwner(ctx), operation.StagedContent{SessionID: source.SessionID, HistoryID: source.HistoryID, Ref: pos.Ref, Purpose: frozenPurpose, MediaType: "application/json", SHA256: protocol.ContentDigest(data), ExpiresAt: now.Add(operation.StagingLifetime), Data: data}, now); err != nil {
				return nil, err
			}
		}
	} else {
		if !s.openReference(ctx, prefix, cursor, &pos) || pos.Filter != digest || pos.Offset <= 0 {
			return nil, protocol.ErrCursorInvalid
		}
		page, found, err := s.Store.ReadContent(ctx, pos.Ref, time.Now())
		if err != nil {
			return nil, err
		}
		if !found || page.Purpose != frozenPurpose {
			return nil, protocol.ErrCursorExpired
		}
		if err := decodeStoredJSON(page.Data, &values); err != nil {
			return nil, err
		}
		if pos.Offset >= len(values) {
			return nil, protocol.ErrCursorInvalid
		}
	}
	end := min(pos.Offset+size, len(values))
	rows := values[pos.Offset:end]
	var next string
	if end < len(values) {
		pos.Offset = end
		next, err = s.signReference(ctx, prefix, pos)
		if err != nil {
			return nil, err
		}
	}
	return protocol.NewPageWithCursor(rows, next), nil
}
