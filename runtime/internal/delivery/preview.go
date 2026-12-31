package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	json "encoding/json/v2"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const previewLifetime = 5 * time.Minute

func previewPurpose(method Name) string { return operation.PrivatePurpose + string(method) }

// preview binds what was reviewed to its caller and method. Only they may submit it.
func (k actionKey) preview(ctx context.Context, method Name, id string, expiresAt time.Time, reviewed ...string) protocol.Preview {
	facts := append([]string{id, expiresAt.Format(time.RFC3339Nano)}, reviewed...)
	return protocol.Preview{ID: id, ExpiresAt: expiresAt, Condition: k.condition(ctx, method, facts...)}
}

func samePreview(issued, given protocol.Preview) bool {
	return issued.ExpiresAt.Equal(given.ExpiresAt) && hmac.Equal([]byte(issued.Condition), []byte(given.Condition))
}

// The stored preparation is immutable, but its preconditions must be checked again.
func (h *handler) issuePreview(ctx context.Context, method Name, source *protocol.SessionKey, value any, files ...operation.StagedContent) (protocol.Preview, error) {
	data, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		return protocol.Preview{}, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	stored := privateJSON(rand.Text(), previewPurpose(method), data, now.Add(previewLifetime))
	scope := operation.ContentScope{Principal: operation.ContentOwner(ctx)}
	if source != nil {
		scope.SessionID, scope.HistoryID = source.SessionID, source.HistoryID
	}
	if err := h.Store.PublishContent(ctx, scope, now, append(files, stored)...); err != nil {
		return protocol.Preview{}, err
	}
	return h.actions.preview(ctx, method, stored.Ref, stored.ExpiresAt, stored.SHA256), nil
}

func (h *handler) inspectPreview(ctx context.Context, method Name, in protocol.Preview, value any) error {
	now := time.Now()
	if !in.ExpiresAt.After(now) {
		return protocol.ErrPreviewExpired
	}
	stored, ok, err := h.Store.ReadContent(ctx, in.ID, now)
	if err != nil {
		return err
	}
	if !ok || stored.Purpose != previewPurpose(method) || !samePreview(h.actions.preview(ctx, method, in.ID, stored.ExpiresAt, stored.SHA256), in) {
		return protocol.ErrPreviewChanged
	}
	return decodePrivateJSON(stored, value)
}
