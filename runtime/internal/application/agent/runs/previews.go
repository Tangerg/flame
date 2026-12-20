package runs

import (
	"context"
	"crypto/rand"
	"sync"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
)

type Preview struct {
	ID      string
	RunID   identity.RunID
	ItemID  identity.ItemID
	Channel string
	Offset  uint64
	Text    string
	End     string
}

type previewFeed struct {
	mu       sync.Mutex
	sessions map[identity.SessionID]*sessionPreviews
}

type sessionPreviews struct {
	readers map[*previewReader]struct{}
	active  map[identity.ItemID]*livePreview
}
type livePreview struct {
	position Preview
	child    bool
	prefix   []byte
}

type previewReader struct {
	next     map[string]uint64
	children bool
	events   chan Preview
}

func (f *previewFeed) session(id identity.SessionID) *sessionPreviews {
	if f.sessions == nil {
		f.sessions = make(map[identity.SessionID]*sessionPreviews)
	}
	if f.sessions[id] == nil {
		f.sessions[id] = &sessionPreviews{readers: make(map[*previewReader]struct{}), active: make(map[identity.ItemID]*livePreview)}
	}
	return f.sessions[id]
}
func (f *previewFeed) prune(id identity.SessionID) {
	if s := f.sessions[id]; s != nil && len(s.readers) == 0 && len(s.active) == 0 {
		delete(f.sessions, id)
	}
}

func (s *Segments) ObservePreviews(ctx context.Context, id identity.SessionID, children bool) (<-chan Preview, func()) {
	feed := &s.publications.previews
	reader := &previewReader{next: make(map[string]uint64), children: children, events: make(chan Preview, 16)}
	feed.mu.Lock()
	session := feed.session(id)
	session.readers[reader] = struct{}{}
	// The first delta can race the start receipt. A late reader can only
	// join a preview when its complete UTF-8 prefix is still available.
	for _, p := range session.active {
		if len(p.prefix) == 0 {
			continue
		}
		part := p.position
		part.Text, part.Offset = string(p.prefix), 0
		reader.offer(p.child, part)
	}
	feed.mu.Unlock()
	remove := func() {
		feed.mu.Lock()
		defer feed.mu.Unlock()
		delete(session.readers, reader)
		feed.prune(id)
	}
	stop := context.AfterFunc(ctx, remove)
	return reader.events, func() {
		if stop() {
			remove()
		}
	}
}

const maxPreviewBytes = 64 << 10

type previewText struct {
	item    identity.ItemID
	channel string
	text    string
}

func (f *previewFeed) publish(id identity.SessionID, runID identity.RunID, child bool, delta previewText) {
	text := delta.text
	f.mu.Lock()
	defer f.mu.Unlock()
	session := f.session(id)
	p := session.active[delta.item]
	if p == nil {
		p = &livePreview{position: Preview{ID: rand.Text(), RunID: runID, ItemID: delta.item, Channel: delta.channel}, child: child}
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
		r.offer(child, part)
	}
}

func (f *previewFeed) settled(id identity.SessionID, item identity.ItemID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if session := f.sessions[id]; session != nil {
		session.end(item, "settled")
		f.prune(id)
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
			session.end(item, "discarded")
		}
	}
	f.prune(id)
}
func (s *sessionPreviews) end(id identity.ItemID, reason string) {
	p := s.active[id]
	if p == nil {
		return
	}
	delete(s.active, id)
	last := p.position
	last.End = reason
	for reader := range s.readers {
		reader.offer(p.child, last)
	}
}

func (r *previewReader) offer(child bool, part Preview) {
	if child && !r.children {
		return
	}
	// A slow observer can display a complete prefix, never a suffix after a gap.
	// Freezing one observer must not interrupt delivery to other readers.
	if part.End != "" {
		delete(r.next, part.ID)
	} else if part.Offset != r.next[part.ID] {
		return
	}
	select {
	case r.events <- part:
		if part.End == "" {
			r.next[part.ID] = part.Offset + uint64(len(part.Text))
		}
	default:
	}
}
