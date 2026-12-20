package runs

import (
	"context"
	"crypto/rand"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Preview text is ephemeral. Only the published, user-visible message channel
// is eligible. Reasoning, arguments and raw Tool output have other audiences.
type Preview struct {
	ID     string
	RunID  identity.RunID
	ItemID identity.ItemID
	Offset uint64
	Text   string
	End    string
}

type previewFeed struct {
	mu       sync.Mutex
	sessions map[identity.SessionID]map[*previewReader]struct{}
}

type previewReader struct {
	children bool
	events   chan Preview
	active   map[identity.ItemID]Preview
}

func (s *Segments) ObservePreviews(ctx context.Context, id identity.SessionID, children bool) (<-chan Preview, func()) {
	feed := &s.publications.previews
	reader := &previewReader{children: children, events: make(chan Preview, 16), active: make(map[identity.ItemID]Preview)}
	feed.mu.Lock()
	if feed.sessions == nil {
		feed.sessions = make(map[identity.SessionID]map[*previewReader]struct{})
	}
	if feed.sessions[id] == nil {
		feed.sessions[id] = make(map[*previewReader]struct{})
	}
	feed.sessions[id][reader] = struct{}{}
	feed.mu.Unlock()
	remove := func() {
		feed.mu.Lock()
		defer feed.mu.Unlock()
		delete(feed.sessions[id], reader)
		if len(feed.sessions[id]) == 0 {
			delete(feed.sessions, id)
		}
	}
	stop := context.AfterFunc(ctx, remove)
	return reader.events, func() {
		if stop() {
			remove()
		}
	}
}

func (f *previewFeed) publish(sessionID identity.SessionID, child bool, event Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for reader := range f.sessions[sessionID] {
		if child && !reader.children {
			continue
		}
		reader.observe(event)
	}
}

func (r *previewReader) observe(event Event) {
	switch value := event.Payload.(type) {
	case ItemStarted:
		if value.Item.Kind() == transcript.AgentMessage {
			id := value.Item.Identity().ItemID
			r.active[id] = Preview{ID: rand.Text(), RunID: event.RunID, ItemID: id}
		}
	case ItemChanged:
		delta, text := value.Delta.(ContentItemDelta)
		position, watching := r.active[value.ItemID]
		if !text || !watching {
			return
		}
		// A late subscriber never sees a suffix labeled offset zero. A
		// stalled subscriber stops receiving this preview after the first gap.
		part := position
		part.Text = delta.Text()
		if len(part.Text) > 64<<10 || !r.offer(part) {
			r.end(value.ItemID, "discarded")
			return
		}
		position.Offset += uint64(len(part.Text))
		r.active[value.ItemID] = position
	case ItemCompleted:
		r.end(value.Item.ID(), "settled")
	case SegmentFinished:
		for id, position := range r.active {
			if position.RunID == event.RunID {
				r.end(id, "discarded")
			}
		}
	}
}

func (r *previewReader) end(id identity.ItemID, reason string) {
	position, watching := r.active[id]
	if !watching {
		return
	}
	delete(r.active, id)
	if position.Offset != 0 {
		position.End = reason
		r.offer(position)
	}
}

func (r *previewReader) offer(part Preview) bool {
	select {
	case r.events <- part:
		return true
	default:
		return false
	}
}
