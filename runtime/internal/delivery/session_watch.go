package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"iter"
	"strconv"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A notification is only a reason to read. Multiple commits may coalesce while
// a client is slow, so the next change always replaces a complete bounded view.
type sessionViews struct {
	instance  string
	secret    []byte
	actionKey [32]byte
	mu        sync.Mutex
	readers   map[string]map[chan struct{}]struct{}
}

func newSessionViews(instance string, actionKey [32]byte) *sessionViews {
	return &sessionViews{instance: instance, actionKey: actionKey, secret: []byte(rand.Text()), readers: make(map[string]map[chan struct{}]struct{})}
}

func (v *sessionViews) subscribe(ctx context.Context, id string) (<-chan struct{}, func()) {
	dirty := make(chan struct{}, 1)
	v.mu.Lock()
	if v.readers[id] == nil {
		v.readers[id] = make(map[chan struct{}]struct{})
	}
	v.readers[id][dirty] = struct{}{}
	v.mu.Unlock()
	remove := func() {
		v.mu.Lock()
		defer v.mu.Unlock()
		delete(v.readers[id], dirty)
		if len(v.readers[id]) == 0 {
			delete(v.readers, id)
		}
	}
	stop := context.AfterFunc(ctx, remove)
	return dirty, func() {
		if stop() {
			remove()
		}
	}
}

func (v *sessionViews) changed(notice invalidation.Notice) {
	switch notice.Resource {
	case invalidation.Approvals, invalidation.View, invalidation.Sessions, invalidation.Runs, invalidation.Interrupts, invalidation.Goals, invalidation.Plan, invalidation.Resync:
	default:
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	signal := func(id string) {
		for dirty := range v.readers[id] {
			select {
			case dirty <- struct{}{}:
			default:
			}
		}
	}
	if len(notice.SessionIDs) == 0 {
		for id := range v.readers {
			signal(id)
		}
		return
	}
	for _, id := range notice.SessionIDs {
		signal(id.String())
	}
}

// A position authenticates the observation, including its original principal,
// window and history. A replacement never needs a second log of mutable facts.
func (v *sessionViews) sign(ctx context.Context, window protocol.GetSessionSnapshotRequest, payload []byte) ([]byte, error) {
	binding, err := json.Marshal(window, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, v.secret)
	mac.Write([]byte(operation.ScopedKey(ctx, string(binding))))
	mac.Write(payload)
	return mac.Sum(nil), nil
}

func (v *sessionViews) position(ctx context.Context, window protocol.GetSessionSnapshotRequest, view *protocol.SessionView) (string, error) {
	hash := sha256.New()
	if err := json.MarshalWrite(hash, view, json.Deterministic(true)); err != nil {
		return "", err
	}
	generation := sha256.Sum256([]byte(v.instance + "\x00" + view.Info.HistoryID))
	payload := hash.Sum(generation[:])
	tag, err := v.sign(ctx, window, payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(append(payload, tag...)), nil
}

func (v *sessionViews) validate(ctx context.Context, window protocol.GetSessionSnapshotRequest, historyID, after string) error {
	if len(after) != base64.RawURLEncoding.EncodedLen(3*sha256.Size) {
		return protocol.ErrReplayCursorInvalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(after)
	if err != nil || len(raw) != 3*sha256.Size {
		return protocol.ErrReplayCursorInvalid
	}
	generation := sha256.Sum256([]byte(v.instance + "\x00" + historyID))
	if !hmac.Equal(generation[:], raw[:sha256.Size]) {
		return protocol.ErrReplayUnavailable
	}
	tag, err := v.sign(ctx, window, raw[:2*sha256.Size])
	if err != nil {
		return err
	}
	if !hmac.Equal(tag, raw[2*sha256.Size:]) {
		return protocol.ErrReplayCursorInvalid
	}
	return nil
}

func (s *Handler) includeChildren(ctx context.Context, requested *bool) bool {
	return (requested == nil || *requested) && s.requestCanUseFeature(ctx, protocol.FeatureChildRuns)
}

func presentPreview(preview runs.Preview) protocol.SessionEvent {
	if preview.End != "" {
		return protocol.SessionEvent{PreviewEnd: &protocol.PreviewEnd{PreviewID: preview.ID, ItemID: preview.ItemID.String(), Reason: preview.End}}
	}
	return protocol.SessionEvent{Preview: &protocol.PreviewDelta{
		PreviewID: preview.ID, RunID: preview.RunID.String(), ItemID: preview.ItemID.String(),
		Channel: "text", Offset: strconv.FormatUint(preview.Offset, 10), Text: preview.Text,
	}}
}

func (s *Handler) WatchSession(ctx context.Context, request protocol.WatchSessionRequest) (*protocol.WatchStart, iter.Seq2[protocol.SessionEvent, error], error) {
	window := request.GetSessionSnapshotRequest
	// Register first so a commit racing this read is either in the snapshot
	// or leaves a pending wakeup, including before iteration begins.
	sessionID, err := sessionParameter(window.SessionID)
	if err != nil {
		return nil, nil, err
	}
	dirty, remove := s.views.subscribe(ctx, window.SessionID)
	view, err := s.GetSessionSnapshot(ctx, window)
	if err != nil {
		remove()
		return nil, nil, err
	}
	historyID := view.Info.HistoryID
	start := &protocol.WatchStart{Kind: protocol.WatchSnapshot, View: view}
	previous := view.Cursor
	if request.After != "" {
		if err := s.views.validate(ctx, window, historyID, request.After); err != nil {
			remove()
			return nil, nil, err
		}
		start = &protocol.WatchStart{Kind: protocol.WatchReplay, After: request.After}
		previous = request.After
	}

	var previews <-chan runs.Preview
	var stopPreviews func()
	if request.Previews == nil || *request.Previews {
		previews, stopPreviews = s.runStreams.ObservePreviews(ctx, sessionID, s.includeChildren(ctx, window.IncludeChildren))
	}
	if previous == view.Cursor {
		view = nil
	}
	return start, func(yield func(protocol.SessionEvent, error) bool) {
		defer remove()
		if stopPreviews != nil {
			defer stopPreviews()
		}
		for ctx.Err() == nil {
			if view != nil && view.Cursor != previous {
				change := &protocol.ViewChange{
					Previous: previous, Cursor: view.Cursor, Info: &view.Info, Items: view.Items.Data, Inputs: &view.Inputs, Requests: &view.Requests,
					Invalidate: []string{"history", "inputs", "requests", "children", "goal", "plan", "actions"},
				}
				previous = view.Cursor
				if !yield(protocol.SessionEvent{Change: change}, nil) {
					return
				}
			}
			view = nil
			select {
			case <-ctx.Done():
				return
			case preview := <-previews:
				if !yield(presentPreview(preview), nil) {
					return
				}
				continue
			case <-dirty:
			}
			view, err = s.GetSessionSnapshot(ctx, window)
			switch {
			case errors.Is(err, protocol.ErrSessionNotFound):
				yield(protocol.SessionEvent{Reset: &protocol.SessionReset{Reason: "deleted"}}, nil)
				return
			case err != nil:
				yield(protocol.SessionEvent{}, err)
				return
			case view.Info.HistoryID != historyID:
				yield(protocol.SessionEvent{Reset: &protocol.SessionReset{Reason: "historyChanged", CanReload: true}}, nil)
				return
			}
		}
	}, nil
}
