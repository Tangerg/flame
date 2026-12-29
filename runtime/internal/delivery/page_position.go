package delivery

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"strings"

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Applications own sort positions and filters. A position can cross the
// delivery boundary only under the issuing store generation and principal.
func (h *handler) pageCursor(ctx context.Context, position string) string {
	if position == "" {
		return ""
	}
	signature := h.referenceSignature(ctx, "page.", []byte(position))
	return position + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func (h *handler) pagePosition(ctx context.Context, cursor string) (string, error) {
	if cursor == "" {
		return "", nil
	}
	position, _, found := strings.Cut(cursor, ".")
	if !found || position == "" || !hmac.Equal([]byte(cursor), []byte(h.pageCursor(ctx, position))) {
		return "", protocol.ErrCursorInvalid
	}
	return position, nil
}

func (h *handler) pageRequest(ctx context.Context, query protocol.PageQuery) (int, string, error) {
	size, err := pagination.PageSize(query.Limit)
	if err != nil {
		return 0, "", wirePageError(err)
	}
	position, err := h.pagePosition(ctx, query.Cursor)
	return size, position, err
}
