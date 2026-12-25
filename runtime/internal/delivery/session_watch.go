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
	"slices"
	"strconv"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A notification is only a reason to read. Multiple commits may coalesce while
// a client is slow. Compute a single change from its last delivered position.
type sessionViews struct {
	instance string
	secret   []byte
	actionKey
	mu      sync.Mutex
	readers map[string]map[chan *sessionRefresh]struct{}
}

func newSessionViews(instance string, actionKey [32]byte) *sessionViews {
	return &sessionViews{instance: instance, actionKey: actionKey, secret: []byte(rand.Text()), readers: make(map[string]map[chan *sessionRefresh]struct{})}
}

func (v *sessionViews) subscribe(ctx context.Context, id string) (<-chan *sessionRefresh, func()) {
	dirty := make(chan *sessionRefresh, 1)
	v.mu.Lock()
	if v.readers[id] == nil {
		v.readers[id] = make(map[chan *sessionRefresh]struct{})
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
	case invalidation.Approvals, invalidation.View, invalidation.Sessions, invalidation.Runs, invalidation.Interrupts, invalidation.Goals, invalidation.Plan, invalidation.Feedback, invalidation.Projects, invalidation.Resync:
	default:
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	signal := func(id string) {
		readers := v.readers[id]
		var refresh *sessionRefresh
		if len(readers) > 1 {
			refresh = new(sessionRefresh)
		}
		for dirty := range readers {
			// Supersede a queued read, never the wakeup for a newer commit.
			select {
			case <-dirty:
			default:
			}
			dirty <- refresh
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

// Readers at the same authenticated position (principal, window and history)
// may share one in-flight snapshot for this wakeup. No read outlives its
// initiating request or remains cached across commits.
type sessionRefresh struct {
	reads sync.Map // cursor -> *viewRead
}

type viewRead struct {
	ready   chan struct{}
	encoded []byte
}

func (s *Handler) refreshSession(ctx context.Context, window protocol.GetSessionSnapshotRequest, refresh *sessionRefresh, previous string) (*protocol.SessionView, error) {
	if refresh == nil {
		return s.GetSessionSnapshot(ctx, window)
	}
	pending := &viewRead{ready: make(chan struct{})}
	if active, found := refresh.reads.LoadOrStore(previous, pending); found {
		read := active.(*viewRead)
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-read.ready:
		}
		if read.encoded == nil {
			// A failed or canceled caller cannot end another observation.
			return s.GetSessionSnapshot(ctx, window)
		}
		var view protocol.SessionView
		if err := json.Unmarshal(read.encoded, &view); err != nil {
			return nil, err
		}
		return &view, nil
	}
	defer close(pending.ready)
	defer refresh.reads.Delete(previous)
	view, err := s.GetSessionSnapshot(ctx, window)
	if err != nil {
		return nil, err
	}
	// Native consumers can mutate their own event after it leaves delivery.
	encoded, err := json.Marshal(view)
	if err != nil {
		return nil, err
	}
	pending.encoded = encoded
	return view, nil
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
		return protocol.ErrCursorInvalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(after)
	if err != nil || len(raw) != 3*sha256.Size {
		return protocol.ErrCursorInvalid
	}
	generation := sha256.Sum256([]byte(v.instance + "\x00" + historyID))
	if !hmac.Equal(generation[:], raw[:sha256.Size]) {
		return protocol.ErrCursorExpired
	}
	tag, err := v.sign(ctx, window, raw[:2*sha256.Size])
	if err != nil {
		return err
	}
	if !hmac.Equal(tag, raw[2*sha256.Size:]) {
		return protocol.ErrCursorInvalid
	}
	return nil
}

func includeChildren(requested *bool) bool {
	return requested == nil || *requested
}

var previewChannels = wireVocabulary[runs.PreviewChannel, protocol.PreviewChannel]{
	{runs.PreviewText, protocol.PreviewText}, {runs.PreviewOutput, protocol.PreviewOutput},
}

var previewEnds = wireVocabulary[runs.PreviewEnd, protocol.PreviewEndReason]{
	{runs.PreviewSettled, protocol.PreviewSettled}, {runs.PreviewDiscarded, protocol.PreviewDiscarded},
}

func presentPreview(preview runs.Preview) protocol.SessionEvent {
	if preview.End != "" {
		return protocol.SessionEvent{PreviewEnd: &protocol.PreviewEnd{PreviewID: preview.ID, ItemID: preview.ItemID.String(), Reason: previewEnds.mustWire(preview.End)}}
	}
	return protocol.SessionEvent{Preview: &protocol.PreviewDelta{
		PreviewID: preview.ID, RunID: preview.RunID.String(), ItemID: preview.ItemID.String(),
		Channel: previewChannels.mustWire(preview.Channel), Offset: strconv.FormatUint(preview.Offset, 10), Text: preview.Text,
	}}
}

// A watcher retains hashes, never a second mutable window. This also
// isolates callers of the in-process API from changes to a delivered view.
type windowStamp struct {
	items                                 map[string][sha256.Size]byte
	next                                  string
	inputs, requests, plan, goal, current [sha256.Size]byte
	latest, active, annotations           string
}

func stampWindow(view *protocol.SessionView) (windowStamp, error) {
	current := view.Info.Current
	out := windowStamp{items: make(map[string][sha256.Size]byte, len(view.Items.Data)), next: view.Items.NextCursor, annotations: view.Info.AnnotationCount}
	if current.Latest != nil {
		out.latest = current.Latest.ID
	}
	if current.Active != nil {
		out.active = current.Active.ID
	}
	stamp := func(v any, dst *[sha256.Size]byte) error {
		hash := sha256.New()
		if err := json.MarshalWrite(hash, v, json.Deterministic(true)); err != nil {
			return err
		}
		hash.Sum(dst[:0])
		return nil
	}
	for _, part := range []struct {
		v   any
		dst *[sha256.Size]byte
	}{
		{view.Inputs, &out.inputs}, {view.Requests, &out.requests}, {current.Plan, &out.plan}, {current.Goal, &out.goal}, {current, &out.current},
	} {
		if err := stamp(part.v, part.dst); err != nil {
			return out, err
		}
	}
	for _, item := range view.Items.Data {
		var digest [sha256.Size]byte
		if err := stamp(item, &digest); err != nil {
			return out, err
		}
		out.items[item.ID] = digest
	}
	return out, nil
}

func (last windowStamp) change(previous string, view *protocol.SessionView, next windowStamp) *protocol.ViewChange {
	change := &protocol.ViewChange{Previous: previous, Cursor: view.Cursor, Info: &view.Info, PageContinuation: view.Items.PageContinuation}
	// A replay cursor proves the old observation without retaining its data.
	// If its window is unknown, replace the page and discard old continuations.
	if last.items == nil {
		change.Invalidate = append(change.Invalidate, protocol.ViewHistory)
		change.Items = view.Items.Data
	} else {
		for _, item := range view.Items.Data {
			if digest, found := last.items[item.ID]; !found || digest != next.items[item.ID] {
				change.Items = append(change.Items, item)
			}
		}
		for id := range last.items {
			if _, found := next.items[id]; !found {
				change.InvalidItems = append(change.InvalidItems, id)
			}
		}
		slices.Sort(change.InvalidItems)
	}
	if last.items == nil || last.inputs != next.inputs || last.latest != next.latest || last.active != next.active {
		change.Inputs = &view.Inputs
		change.Invalidate = append(change.Invalidate, protocol.ViewInputs)
	}
	if last.items == nil || last.requests != next.requests {
		change.Requests = &view.Requests
		change.Invalidate = append(change.Invalidate, protocol.ViewRequests)
	}
	if last.current != next.current || len(change.Items) > 0 || len(change.InvalidItems) > 0 || last.next != next.next {
		change.Invalidate = append(change.Invalidate, protocol.ViewChildren)
	}
	if last.annotations != next.annotations {
		change.Invalidate = append(change.Invalidate, protocol.ViewFeedback)
	}
	if last.plan != next.plan {
		change.Invalidate = append(change.Invalidate, protocol.ViewPlan)
	}
	if last.goal != next.goal {
		change.Invalidate = append(change.Invalidate, protocol.ViewGoal)
	}
	if last.current != next.current || change.Requests != nil {
		change.Invalidate = append(change.Invalidate, protocol.ViewActions)
	}
	return change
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

	var last windowStamp
	if previous == view.Cursor {
		last, err = stampWindow(view)
		if err != nil {
			remove()
			return nil, nil, err
		}
	}
	var previews *runs.PreviewReader
	var stopPreviews func()
	if request.Previews == nil || *request.Previews {
		previews, stopPreviews = s.runStreams.ObservePreviews(ctx, sessionID, includeChildren(window.IncludeChildren))
	}
	if previous == view.Cursor {
		view = nil
	}
	return start, func(yield func(protocol.SessionEvent, error) bool) {
		defer remove()
		if stopPreviews != nil {
			defer stopPreviews()
		}
		var pending *runs.Preview
		for ctx.Err() == nil {
			if view != nil && view.Cursor != previous {
				next, err := stampWindow(view)
				if err != nil {
					yield(protocol.SessionEvent{}, err)
					return
				}
				change := last.change(previous, view, next)
				last, previous = next, view.Cursor
				if !yield(protocol.SessionEvent{Change: change}, nil) {
					return
				}
			}
			if pending != nil {
				if !yield(presentPreview(*pending), nil) {
					return
				}
				pending = nil
			}
			view = nil
			var refresh *sessionRefresh
			select {
			case <-ctx.Done():
				return
			case <-previews.Ready():
				preview := previews.Take()
				// An opening and its output can race the notification. Deliver the
				// committed tool before its text and the final item before previewEnd.
				pending = &preview
				if preview.End == runs.PreviewSettled {
					select {
					case <-dirty:
					default:
					}
				} else {
					select {
					case refresh = <-dirty:
					default:
						continue
					}
				}
			case refresh = <-dirty:
			}
			view, err = s.refreshSession(ctx, window, refresh, previous)
			switch {
			case errors.Is(err, protocol.ErrNotFound):
				yield(protocol.SessionEvent{Reset: &protocol.SessionReset{Reason: protocol.ResetDeleted}}, nil)
				return
			case err != nil:
				yield(protocol.SessionEvent{}, err)
				return
			case view.Info.HistoryID != historyID:
				yield(protocol.SessionEvent{Reset: &protocol.SessionReset{Reason: protocol.ResetHistoryChanged}}, nil)
				return
			}
		}
	}, nil
}
