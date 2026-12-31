package delivery

import (
	"context"
	json "encoding/json/v2"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type frozenCursor struct {
	Filter string `json:"filter"`
	Ref    string `json:"ref"`
	Offset int    `json:"offset"`
}

type frozenBlock[T any] struct {
	Rows []T    `json:"rows"`
	Next string `json:"next,omitempty"`
}

// Freeze only the unread rows. A cursor can resume within a block and
// change page size without decoding the rest of the snapshot.
func frozenPage[T any](ctx context.Context, s *handler, source protocol.SessionKey, method Name, filter any, cursor string, size int, read func() ([]T, error)) (*protocol.Page[T], error) {
	encoded, err := json.Marshal(filter, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	prefix := method.String() + "."
	digest := protocol.ContentDigest(encoded)
	pos := frozenCursor{Filter: digest}
	var rows []T
	if cursor == "" {
		values, err := read()
		if err != nil {
			return nil, err
		}
		if len(values) <= size {
			return protocol.NewPageWithCursor(values, ""), nil
		}
		pos.Ref, err = freezeRows(ctx, s.Store, source, values[size:])
		if err != nil {
			return nil, err
		}
		rows = slices.Clone(values[:size])
	} else {
		if !s.openReference(ctx, prefix, cursor, &pos) || pos.Filter != digest || pos.Offset < 0 || pos.Ref == "" {
			return nil, protocol.ErrCursorInvalid
		}
		now := time.Now()
		for pos.Ref != "" && len(rows) < size {
			content, found, err := s.Store.ReadContent(ctx, pos.Ref, now)
			if err != nil {
				return nil, err
			}
			if !found || content.Purpose != operation.PageBlock {
				return nil, protocol.ErrCursorExpired
			}
			var block frozenBlock[T]
			if err := decodePrivateJSON(content, &block); err != nil {
				return nil, err
			}
			if pos.Offset >= len(block.Rows) {
				return nil, protocol.ErrCursorInvalid
			}
			end := min(pos.Offset+size-len(rows), len(block.Rows))
			rows = append(rows, block.Rows[pos.Offset:end]...)
			pos.Offset = end
			if end == len(block.Rows) {
				pos.Ref, pos.Offset = block.Next, 0
			}
		}
	}
	var next string
	if pos.Ref != "" {
		next, err = s.signReference(ctx, prefix, pos)
		if err != nil {
			return nil, err
		}
	}
	return protocol.NewPageWithCursor(rows, next), nil
}

func freezeRows[T any](ctx context.Context, store operation.ContentStore, source protocol.SessionKey, rows []T) (string, error) {
	now := time.Now().UTC()
	scope := operation.ContentScope{Principal: operation.ContentOwner(ctx), SessionID: source.SessionID, HistoryID: source.HistoryID}
	// A block identifies its entire unread suffix. Build from the end so
	// the next reference is already part of the bytes we name.
	var next string
	var parts []operation.StagedContent
	for len(rows) > 0 {
		start := max(0, len(rows)-pagination.DefaultPageSize)
		block := frozenBlock[T]{Rows: rows[start:], Next: next}
		data, err := json.Marshal(block, json.Deterministic(true))
		if err != nil {
			return "", err
		}
		part := privateJSON("", operation.PageBlock, data, now.Add(operation.StagingLifetime))
		part.Ref = identity.DigestStrings(part.Purpose, scope.Principal, scope.SessionID, scope.HistoryID, part.SHA256).String()
		parts = append(parts, part)
		next, rows = part.Ref, rows[:start]
	}
	if err := store.PublishContent(ctx, scope, now, parts...); err != nil {
		return "", err
	}
	return next, nil
}
