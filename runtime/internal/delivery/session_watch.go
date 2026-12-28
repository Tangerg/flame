package delivery

import (
	"context"
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"iter"
	"strconv"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A notification is only a reason to read. Several commits can coalesce while a
// client is slow, so a change always leads from what it received last.
type sessionViews struct {
	actionKey
	mu      sync.Mutex
	readers map[string]map[chan struct{}]struct{}
}

func newSessionViews(actionKey [32]byte) *sessionViews {
	return &sessionViews{actionKey: actionKey, readers: make(map[string]map[chan struct{}]struct{})}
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
	case invalidation.Approvals, invalidation.View, invalidation.Sessions, invalidation.Runs, invalidation.Interrupts, invalidation.Goals, invalidation.Plan, invalidation.Feedback, invalidation.Projects, invalidation.Resync:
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

type digests map[string][sha256.Size]byte

// Items have committed revisions. For the other records retain digests
// because an in-process caller may change the view it receives.
type viewReader struct {
	sessionID    identity.SessionID
	children     bool
	window       itemWindow
	position     *sessions.ViewPosition
	rest         [sha256.Size]byte
	runs, inputs digests
}

// next opens a session view on the first read, then follows its changes.
func (r *viewReader) next(ctx context.Context) (*protocol.SessionView, *protocol.ViewChange, error) {
	view, err := r.read(ctx)
	if err != nil {
		return nil, nil, err
	}
	change := &protocol.ViewChange{Info: view.Info, Requests: view.Requests}
	rest, err := contentDigest(change)
	if err != nil {
		return nil, nil, err
	}
	same := rest == r.rest
	r.rest = rest
	change.Items = view.Items.Data
	if change.Runs, r.runs, err = revised(r.runs, view.Items.Runs, func(run protocol.Run) string { return run.ID }); err != nil {
		return nil, nil, err
	}
	if change.Inputs, r.inputs, err = revised(r.inputs, view.Items.Inputs, func(input protocol.InputRecord) string { return input.Delivery.UserItemID }); err != nil {
		return nil, nil, err
	}
	if same && len(change.Items) == 0 && len(change.Runs) == 0 && len(change.Inputs) == 0 {
		return view, nil, nil
	}
	return view, change, nil
}

func contentDigest(value any) ([sha256.Size]byte, error) {
	content := sha256.New()
	err := json.MarshalWrite(content, value, json.Deterministic(true))
	return [sha256.Size]byte(content.Sum(nil)), err
}

func revised[T any](known digests, records []T, key func(T) string) ([]T, digests, error) {
	current := make(digests, len(records))
	var changed []T
	for _, record := range records {
		digest, err := contentDigest(record)
		if err != nil {
			return nil, nil, err
		}
		if known[key(record)] != digest {
			changed = append(changed, record)
		}
		current[key(record)] = digest
	}
	return changed, current, nil
}

func (s *Handler) WatchSession(ctx context.Context, request protocol.WatchSessionRequest) (*protocol.SessionView, iter.Seq2[protocol.SessionEvent, error], error) {
	reader, err := s.viewReader(request.GetSessionSnapshotRequest)
	if err != nil {
		return nil, nil, err
	}
	// Register first so a commit racing this read is either in the view or
	// leaves a pending wakeup, including before iteration begins.
	dirty, remove := s.views.subscribe(ctx, request.SessionID)
	first, _, err := reader.next(ctx)
	if err != nil {
		remove()
		return nil, nil, err
	}
	historyID := first.Info.HistoryID
	var previews *runs.PreviewReader
	var stopPreviews func()
	if request.Previews == nil || *request.Previews {
		previews, stopPreviews = s.runStreams.ObservePreviews(ctx, reader.sessionID, reader.children)
	}
	return first, func(yield func(protocol.SessionEvent, error) bool) {
		defer remove()
		if stopPreviews != nil {
			defer stopPreviews()
		}
		for ctx.Err() == nil {
			var pending *runs.Preview
			select {
			case <-ctx.Done():
				return
			case <-dirty:
			case <-previews.Ready():
				// An opening and its output can race the notification. Deliver the
				// committed tool before its text and the final item before previewEnd.
				pending = new(previews.Take())
				committed := pending.End == runs.PreviewSettled
				select {
				case <-dirty:
					committed = true
				default:
				}
				if !committed {
					if !yield(presentPreview(*pending), nil) {
						return
					}
					continue
				}
			}
			view, change, err := reader.next(ctx)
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
			if change != nil && !yield(protocol.SessionEvent{Change: change}, nil) {
				return
			}
			if pending != nil && !yield(presentPreview(*pending), nil) {
				return
			}
		}
	}, nil
}
