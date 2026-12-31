package control

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/dustin/go-humanize"
)

const (
	spacedPickerRows = 10
	MinPreviewRows   = 2
	// Keep a search field and two choices above a compact preview.
	previewPickerRows = 1 + 2 + MinPreviewRows
	PreviewRows       = 4
)

// Picker finds one of many choices with a search field above them.
type Picker[T any] struct {
	*base.Picker[T]
	config PickerConfig[T]
	theme  kit.Theme
	group  *scene.Group
	// window is how many rows the choices have on the screen.
	window int
	// first and end bound the rows Oolong painted before the footer, including headings.
	first, end int
	// selected is the choice that was current before the last change.
	selected int
}

type PickerConfig[T any] struct {
	FollowSelection bool
	Placeholder     string
	// Source finds the choices for a query. Without it the query filters those
	// of the list.
	Source func(context.Context, string, func(base.Matches[T]))
	// Key names a choice, so the selection follows it through a refresh.
	Key func(T) string
	// Label, Detail, Aside, Column and Paths are as in [CandidateRow].
	Label, Detail func(T) string
	Aside         func(T) text.Line
	Column        int
	Paths         bool
	Indicator     func(T) text.Line
	// Matched marks what source has found.
	Matched func(T) (label, detail []int)
	// Heading reports an entry that names the group below it, or that only sets
	// one apart. It cannot be chosen.
	Heading func(T) (string, bool)
	// Empty says why there are no choices, if the query is not the reason.
	Empty  func() string
	Choose func(T)
	// Preview shows what the row of the current choice leaves out. It is empty
	// when the row already says everything.
	Preview     func(item T, width int) kit.Stack
	PreviewRows int
}

func NewPicker[T any](theme kit.Theme, config PickerConfig[T]) *Picker[T] {
	config.PreviewRows = cmp.Or(config.PreviewRows, PreviewRows)
	p := &Picker[T]{theme: theme, config: config}
	query := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: config.Placeholder},
		Scope:    theme.Scope(), Prompt: kit.Glyphs.Prompt,
	})
	list := base.NewList(base.ListConfig[T]{RowsConfig: base.RowsConfig[T]{
		Key: config.Key, Text: p.text, Row: p.row, Keys: PickerKeys(), FollowSelection: config.FollowSelection,
		Act: func(_ context.Context, item T, action keymap.Action) (scene.ActionState, error) {
			if action != base.Activate {
				return scene.Unchanged, scene.ErrUnavailable
			}
			if _, heads := p.headed(item); heads {
				return scene.Unchanged, nil
			}
			config.Choose(item)
			return scene.Applied, nil
		},
	}})
	kit.Dress(list, theme.Scope())
	p.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{
			{Element: query.Element()}, {Element: list.Element()},
			{Element: scene.NewElement(scene.ElementConfig{Paint: p.paintAbsence})},
			{Element: scene.NewElement(scene.ElementConfig{Paint: p.paintPreview})},
		},
		Layout: p.layout, Element: scene.ElementConfig{Measure: layout.MeasureRows(p.rows)},
	})
	p.Picker = base.NewPicker(base.PickerConfig[T]{
		Query: query.Controller(), List: list, Source: config.Source, Content: p.group.Element(),
	})
	if config.Heading != nil {
		list.Subscribe(p.passHeadings)
	}
	return p
}

func (p *Picker[T]) SetColumn(columns int) { p.config.Column = columns }

func PickerKeys() *keymap.Map {
	keys := base.DefaultPickerKeys()
	keys.Bind(base.SelectPrev, input.Ctrl.Rune('p'))
	keys.Bind(base.SelectNext, input.Ctrl.Rune('n'))
	keys.Bind(base.SelectFirst, input.Chord{Code: input.Home, Mods: input.Ctrl})
	keys.Bind(base.SelectLast, input.Chord{Code: input.End, Mods: input.Ctrl})
	return keys
}

// headed returns the title of a heading.
func (p *Picker[T]) headed(item T) (string, bool) {
	if p.config.Heading == nil {
		return "", false
	}
	return p.config.Heading(item)
}

func (p *Picker[T]) headedAt(row int) bool {
	item, ok := p.List().At(row)
	if !ok {
		return false
	}
	_, heads := p.headed(item)
	return heads
}

// passHeadings moves the selection on over a heading and keeps the headings
// above it in view.
func (p *Picker[T]) passHeadings() {
	list := p.List()
	row, step := list.Selected(), 1
	if row < p.selected {
		step = -1
	}
	next := row
	for p.headedAt(next) {
		next += step
	}
	if _, ok := list.At(next); !ok {
		for next = row; p.headedAt(next); next -= step {
		}
	}
	p.selected = next
	list.Select(next)
	first := next
	for p.headedAt(first - 1) {
		first--
	}
	if first < next && next-first < p.window {
		list.Scroll().Reveal(first, next)
	}
}

// rows sizes for the unfiltered list so typing never moves the search field.
func (p *Picker[T]) rows(width int) int {
	rows := 2 + max(p.List().Len(), 1)
	if p.previews(width) {
		rows += 1 + p.config.PreviewRows
	}
	return rows
}

func (p *Picker[T]) previews(width int) bool {
	return p.config.Preview != nil && slices.ContainsFunc(p.List().Items(), func(item T) bool { return len(p.config.Preview(item, width)) > 0 })
}

func (p *Picker[T]) layout(space scene.Space, _ []scene.Item) []image.Rectangle {
	gap, preview := 0, 0
	if space.Y >= min(spacedPickerRows, p.rows(space.X)) {
		gap = 1
	}
	list := space.Y - 1 - gap
	if space.Y >= previewPickerRows && p.previews(space.X) {
		preview = min(p.config.PreviewRows, max(MinPreviewRows, space.Y/3-gap, list-p.List().Len()-gap))
		list -= preview + gap
	}
	p.window = max(list, 0)
	p.first, p.end = 0, 0
	choices, absence := grid.Area(0, 1+gap, space.X, p.window), image.Rectangle{}
	if p.List().Shown() == 0 {
		absence = grid.Area(0, choices.Min.Y, space.X, min(p.window, 1))
	}
	return []image.Rectangle{
		grid.Area(0, 0, space.X, 1), choices, absence, grid.Area(0, space.Y-preview, space.X, preview),
	}
}

// paintAbsence says why there is nothing to choose from.
func (p *Picker[T]) paintAbsence(frame scene.Frame) {
	width, height := frame.Size()
	if height == 0 || p.List().Error() != nil {
		return
	}
	var reason string
	if p.config.Empty != nil {
		reason = p.config.Empty()
	}
	if p.Pending() {
		reason = "Searching" + p.theme.Glyphs.Ellipsis
	}
	inset := PreviewInset(p.theme.Glyphs)
	text.Of(cmp.Or(reason, "No matches"), p.theme.Muted).
		Truncate(width-inset, p.theme.Glyphs.Ellipsis).Draw(frame.View, inset, 0)
}

func (p *Picker[T]) paintPreview(frame scene.Frame) {
	if item, ok := p.List().Current(); ok && p.config.Preview != nil {
		width, _ := frame.Size()
		p.config.Preview(item, width).Draw(frame.View)
	}
}

// Visible uses the last painted rows for layout and hints. Actions still need PresentedCurrent.
func (p *Picker[T]) Visible() (T, bool) {
	list := p.List()
	if row := list.Selected(); p.first <= row && row < p.end {
		return list.Current()
	}
	var zero T
	return zero, false
}

func (p *Picker[T]) ShowsEnd() bool { return p.end == p.List().Shown() }

// position tells which choices are in view, unless all of them are.
func (p *Picker[T]) position() string {
	list := p.List()
	if p.end == 0 || p.first == 0 && p.ShowsEnd() {
		return ""
	}
	var above, shown, total int
	for row := range list.Shown() {
		switch {
		case p.headedAt(row):
			continue
		case row < p.first:
			above++
		case row < p.end:
			shown++
		}
		total++
	}
	if shown == 0 {
		return ""
	}
	number := func(count int) string { return humanize.Comma(int64(count)) }
	return number(above+1) + "–" + number(above+shown) + "/" + number(total)
}

func (p *Picker[T]) Element() scene.Element { return p.Picker.Element() }

// parts are the texts of a row. A local filter searches them joined by one
// space.
func (p *Picker[T]) parts(item T) (label, detail string, aside text.Line) {
	label = p.config.Label(item)
	if p.config.Detail != nil {
		detail = p.config.Detail(item)
	}
	if p.config.Aside != nil {
		aside = p.config.Aside(item)
	}
	return label, detail, aside
}

func (p *Picker[T]) text(item T) string {
	if _, heads := p.headed(item); heads {
		return ""
	}
	label, detail, aside := p.parts(item)
	return WithoutCapitals(label + " " + detail + " " + aside.String())
}

// WithoutCapitals is for a search that prefers matches in the case of the query
// to better ones. A text whose bytes would move stays as it is.
func WithoutCapitals(value string) string {
	if lower := strings.ToLower(value); len(lower) == len(value) {
		return lower
	}
	return value
}

func (p *Picker[T]) row(view base.RowView, row base.Row[T]) {
	if p.end == 0 {
		p.first = row.At
	}
	p.end = row.At + 1
	if title, heads := p.headed(row.Item); heads {
		view.Text(0, 0, title, p.theme.Muted)
		return
	}
	label, detail, aside := p.parts(row.Item)
	candidate := base.Candidate{Label: label, Detail: detail}
	if p.config.Matched != nil {
		candidate.LabelMatches, candidate.DetailMatches = p.config.Matched(row.Item)
	}
	start := len(label) + 1
	end := start + len(detail)
	var asideMatches []int
	for _, at := range row.Match.At {
		switch {
		case at < len(label):
			candidate.LabelMatches = append(candidate.LabelMatches, at)
		case at >= start && at < end:
			candidate.DetailMatches = append(candidate.DetailMatches, at-start)
		case at > end:
			asideMatches = append(asideMatches, at-end-1)
		}
	}
	// Keep the distinct styles of structured columns such as added and removed lines.
	if len(asideMatches) > 0 && len(aside) == 1 {
		aside = text.Highlight(aside[0].Text, asideMatches, aside[0].Style, p.theme.Accent)
	}
	painter := CandidateRow{Theme: p.theme, Column: p.config.Column, Aside: aside, Paths: p.config.Paths}
	if p.config.Indicator != nil {
		painter.Lead = p.config.Indicator(row.Item)
	}
	painter.Paint(view, base.Row[base.Candidate]{Item: candidate, At: row.At, Selected: row.Selected})
}
