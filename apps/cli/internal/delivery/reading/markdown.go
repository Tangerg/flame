package reading

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// Markdown is a document that can grow while it is read. A copy keeps showing
// what the document held when it was made.
type Markdown struct {
	look   *Look
	render markdown.IncrementalRenderer
	given  projection
	source string
	live   bool
	doc    *markdown.Snapshot
	page   *sections
	failed error
}

func (l Look) Markdown() Markdown {
	return Markdown{look: &l, render: l.document.Incremental(), given: projection{glyphs: l.formulas}}
}

// Write replaces the source. More of a live document is still to come.
func (m *Markdown) Write(ctx context.Context, source string, live bool) {
	if m.doc != nil && source == m.source && live == m.live {
		return
	}
	m.source, m.live = source, live
	shown := m.given.read(source, live)
	if m.given.fence != "" {
		ctx = context.WithValue(ctx, growing{}, shown)
	}
	doc, err := m.render(ctx, shown, m.doc)
	m.failed = err
	m.set(doc)
}

func (m *Markdown) set(doc *markdown.Snapshot) {
	m.doc = doc
	previous := m.page
	m.page = nil
	// Keep the snapshot's own rendering when there is nothing to reflow.
	if cjk := containsCJK(m.source); cjk || len(m.source) > proseColumns || strings.ContainsAny(m.source, "|[") {
		m.page = newSections(m.look, doc, previous)
		m.page.cjk = cjk
	}
}

func (m *Markdown) Source() string { return m.source }

func (m *Markdown) Live() bool { return m.live }

// FirstLine is what the document says in its first row at a width.
func (m *Markdown) FirstLine(width int) string {
	if m.doc == nil {
		return ""
	}
	rows := m.doc.RowSequence(width)
	for i := range rows.Len() {
		if line := OneLine(rows.At(i).Content.String()); line != "" {
			return line
		}
	}
	return ""
}

// Err is what kept part of the document from being shown.
func (m *Markdown) Err() error { return m.failed }

// Report adds a failure to show part of the document.
func (m *Markdown) Report(err error) { m.failed = errors.Join(m.failed, err) }

func (m *Markdown) Body() kit.Stack {
	var blocks kit.Stack
	if m.page != nil {
		blocks = m.page.body
	} else if m.doc != nil {
		blocks = kit.Stack{m.doc}
	}
	return m.withFailure(blocks)
}

// Sections is the body for a reader, which selects and searches each block on
// its own.
func (m *Markdown) Sections() kit.Stack {
	if m.page != nil || m.doc == nil || len(m.doc.Blocks()) < 2 {
		return m.Body()
	}
	return m.withFailure(newSections(m.look, m.doc, nil).body)
}

func (m *Markdown) withFailure(blocks kit.Stack) kit.Stack {
	if m.failed == nil {
		return blocks
	}
	var lines []text.Line
	for line := range strings.SplitSeq(m.failed.Error(), "\n") {
		lines = append(lines, text.Of(line, m.look.Theme.Danger))
	}
	return append(blocks, text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true}))
}

// Diagrams lists the sources that a picture can stand for.
func (m *Markdown) Diagrams() []string {
	var sources []string
	for _, part := range m.doc.Embedded() {
		if drawn, ok := part.(*diagram); ok && drawn.fitsPicture() {
			sources = append(sources, drawn.source)
		}
	}
	return sources
}

// ShowDiagrams puts pictures in the place of the drawings of the sources that
// Diagrams listed. A drawing without a picture stays.
func (m *Markdown) ShowDiagrams(pictures []grid.Drawable) error {
	parts, next := m.doc.Embedded(), 0
	for i, part := range parts {
		if drawn, ok := part.(*diagram); !ok || !drawn.fitsPicture() {
			continue
		}
		if pictures[next] != nil {
			parts[i] = pictures[next]
		}
		next++
	}
	doc, err := m.doc.WithEmbedded(parts)
	if err != nil {
		return err
	}
	m.set(doc)
	return nil
}
