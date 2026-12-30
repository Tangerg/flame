package runs

import (
	"context"
	"crypto/rand"
	"sync"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
)

type PreviewChannel string

const (
	PreviewText   PreviewChannel = "text"
	PreviewOutput PreviewChannel = "output"
)

// PreviewEnd is empty while a preview is live.
type PreviewEnd string

const (
	PreviewSettled   PreviewEnd = "settled"
	PreviewDiscarded PreviewEnd = "discarded"
)

type Preview struct {
	ID        string
	RunID     identity.RunID
	RootRunID identity.RunID
	ItemID    identity.ItemID
	Channel   PreviewChannel
	Offset    uint64
	Text      string
	End       PreviewEnd
}

type previewFeed struct {
	mu       sync.Mutex
	sessions map[identity.SessionID]*sessionPreviews
}

type sessionPreviews struct {
	readers map[*PreviewReader]struct{}
	active  map[identity.ItemID]*livePreview
}
type livePreview struct {
	position Preview
	prefix   []byte
}

// Each observer drains its own bounded queue. A slow socket must neither
// stall execution nor lose a contiguous preview just because a provider
// split a small reply into many one-character deltas.
type PreviewReader struct {
	feed      *previewFeed
	next      map[string]uint64
	rootRunID identity.RunID
	children  bool
	ready     chan struct{}
	queue     []queuedPreview
}

type queuedPreview struct {
	part Preview
	text []byte
}

func (r *PreviewReader) Ready() <-chan struct{} {
	if r == nil {
		return nil
	}
	return r.ready
}

// Take consumes one readiness notification. Only the owning watch reads it.
func (r *PreviewReader) Take() Preview {
	r.feed.mu.Lock()
	defer r.feed.mu.Unlock()
	first := r.queue[0]
	r.queue[0] = queuedPreview{}
	r.queue = r.queue[1:]
	if len(r.queue) > 0 {
		r.ready <- struct{}{}
	}
	first.part.Text = string(first.text)
	return first.part
}

func (f *previewFeed) sessionLocked(id identity.SessionID) *sessionPreviews {
	if f.sessions == nil {
		f.sessions = make(map[identity.SessionID]*sessionPreviews)
	}
	if f.sessions[id] == nil {
		f.sessions[id] = &sessionPreviews{readers: make(map[*PreviewReader]struct{}), active: make(map[identity.ItemID]*livePreview)}
	}
	return f.sessions[id]
}
func (f *previewFeed) pruneLocked(id identity.SessionID) {
	if s := f.sessions[id]; s != nil && len(s.readers) == 0 && len(s.active) == 0 {
		delete(f.sessions, id)
	}
}

func (s *Segments) ObservePreviews(ctx context.Context, id identity.SessionID, rootRunID identity.RunID, children bool) (*PreviewReader, func()) {
	feed := &s.publications.previews
	reader := &PreviewReader{feed: feed, next: make(map[string]uint64), rootRunID: rootRunID, children: children, ready: make(chan struct{}, 1)}
	feed.mu.Lock()
	session := feed.sessionLocked(id)
	session.readers[reader] = struct{}{}
	// The first delta can race the start receipt. A late reader can only
	// join a preview when its complete UTF-8 prefix is still available.
	for _, p := range session.active {
		if len(p.prefix) == 0 {
			continue
		}
		part := p.position
		part.Text, part.Offset = string(p.prefix), 0
		reader.offerLocked(part)
	}
	feed.mu.Unlock()
	remove := func() {
		feed.mu.Lock()
		defer feed.mu.Unlock()
		delete(session.readers, reader)
		feed.pruneLocked(id)
	}
	stop := context.AfterFunc(ctx, remove)
	return reader, func() {
		if stop() {
			remove()
		}
	}
}

const maxPreviewBytes = 64 << 10

type previewText struct {
	item    identity.ItemID
	channel PreviewChannel
	text    string
}

func (f *previewFeed) publish(id identity.SessionID, rootRunID, runID identity.RunID, delta previewText) {
	text := delta.text
	f.mu.Lock()
	defer f.mu.Unlock()
	session := f.sessionLocked(id)
	p := session.active[delta.item]
	if p == nil {
		p = &livePreview{position: Preview{ID: rand.Text(), RunID: runID, RootRunID: rootRunID, ItemID: delta.item, Channel: delta.channel}}
		session.active[delta.item] = p
	}
	part := p.position
	p.position.Offset += uint64(len(text))
	if len(text) > maxPreviewBytes || !utf8.ValidString(text) {
		p.prefix = nil
		return
	}
	part.Text = text
	if p.position.Offset <= maxPreviewBytes && uint64(len(p.prefix)) == part.Offset {
		p.prefix = append(p.prefix, text...)
	} else {
		p.prefix = nil
	}
	for r := range session.readers {
		r.offerLocked(part)
	}
}

func (f *previewFeed) settled(id identity.SessionID, item identity.ItemID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if session := f.sessions[id]; session != nil {
		session.endLocked(item, PreviewSettled)
		f.pruneLocked(id)
	}
}

func (f *previewFeed) discard(id identity.SessionID, runID identity.RunID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	session := f.sessions[id]
	if session == nil {
		return
	}
	for item, p := range session.active {
		if p.position.RunID == runID {
			session.endLocked(item, PreviewDiscarded)
		}
	}
	f.pruneLocked(id)
}

func (s *sessionPreviews) endLocked(id identity.ItemID, reason PreviewEnd) {
	p := s.active[id]
	if p == nil {
		return
	}
	delete(s.active, id)
	last := p.position
	last.End = reason
	for reader := range s.readers {
		reader.offerLocked(last)
	}
}

func (r *PreviewReader) offerLocked(part Preview) {
	if !r.rootRunID.IsZero() && r.rootRunID != part.RootRunID || !r.children && part.RunID != part.RootRunID {
		return
	}
	if part.End != "" {
		delete(r.next, part.ID)
	} else {
		if part.Offset != r.next[part.ID] {
			return
		}
		if n := len(r.queue); n > 0 {
			tail := &r.queue[n-1]
			if tail.part.ID == part.ID && len(tail.text)+len(part.Text) <= maxPreviewBytes {
				tail.text = append(tail.text, part.Text...)
				r.next[part.ID] += uint64(len(part.Text))
				return
			}
		}
	}

	// Overflow freezes the affected prefix. Committed items and terminal
	// states travel independently and always retire their live projections.
	const maxQueuedPreviews = 16
	if len(r.queue) == maxQueuedPreviews {
		return
	}
	if part.End == "" {
		r.next[part.ID] += uint64(len(part.Text))
	}
	text := []byte(part.Text)
	part.Text = ""
	r.queue = append(r.queue, queuedPreview{part: part, text: text})
	if len(r.queue) == 1 {
		r.ready <- struct{}{}
	}
}
