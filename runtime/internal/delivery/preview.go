package delivery

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const previewLifetime = 5 * time.Minute

// Only the caller and method that reviewed this input may submit it. The
// preparation is immutable, but its preconditions must be checked again.
func (s *Handler) issuePreview(ctx context.Context, method Name, source *protocol.SessionKey, value any) (protocol.Preview, error) {
	data, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		return protocol.Preview{}, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	stored := operation.StagedContent{Ref: rand.Text(), Purpose: "private." + string(method), MediaType: "application/json", SHA256: protocol.ContentDigest(data), Data: data, ExpiresAt: now.Add(previewLifetime)}
	if source != nil {
		stored.SessionID, stored.HistoryID = source.SessionID, source.HistoryID
	}
	if err := s.content.PublishContent(ctx, operation.ContentOwner(ctx), stored, now); err != nil {
		return protocol.Preview{}, err
	}
	signed := s.views.allow(ctx, method, stored.Ref, stored.SHA256, stored.ExpiresAt.Format(time.RFC3339Nano))
	return protocol.Preview{ID: stored.Ref, ExpiresAt: stored.ExpiresAt, Condition: signed.Condition.Token}, nil
}

func (s *Handler) inspectPreview(ctx context.Context, method Name, in protocol.Preview, value any) error {
	now := time.Now()
	if !in.ExpiresAt.After(now) {
		return protocol.ErrPreviewExpired
	}
	stored, ok, err := s.content.ReadContent(ctx, in.ID, now)
	if err != nil {
		return err
	}
	if !ok || stored.Purpose != "private."+string(method) || !stored.ExpiresAt.Equal(in.ExpiresAt) || !matchesCondition(s.views.allow(ctx, method, in.ID, stored.SHA256, stored.ExpiresAt.Format(time.RFC3339Nano)), in.Condition) {
		return protocol.ErrPreviewChanged
	}
	return decodeStoredJSON(stored.Data, value)
}
