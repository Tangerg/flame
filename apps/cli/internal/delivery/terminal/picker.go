package terminal

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	columnGap = 2
	// asideMinColumns is the width below which the details need the whole row.
	asideMinColumns = 72

	spacedPickerRows = 10
	minPreviewRows   = 2
	// Keep a search field and two choices above a compact preview.
	previewPickerRows  = 1 + 2 + minPreviewRows
	defaultPreviewRows = 4
)

// candidateRow draws the label and the details that distinguish a choice.
type candidateRow struct {
	theme kit.Theme
	// lead stands before the label, for example as a mark of its state.
	lead text.Line
	// column starts every detail at one column, so a list scans in columns.
	// Without it a detail ends at the right edge, which otherwise is for aside.
	column int
	aside  text.Line
	usage  string
	// paths reports that the labels are places in files. A long one loses its
	// start, and a detail is what stands there rather than a list of labels.
	paths bool
}

func (r candidateRow) shorten(label text.Line, width int, ellipsis string) text.Line {
	if r.paths {
		return pathEnd(label, width, ellipsis)
	}
	return label.Truncate(width, ellipsis)
}

// quietFolders lets the name of a file stand out from the folders before it.
func quietFolders(path text.Line, plain, quiet grid.Style) text.Line {
	name := strings.LastIndexByte(strings.TrimSuffix(path.String(), "/"), '/') + 1
	folders := path.Slice(0, name)
	for i := range folders {
		if folders[i].Style == plain {
			folders[i].Style = quiet
		}
	}
	return append(folders, path.Slice(name, path.ByteLen())...)
}

// pathEnd leaves out the folders that do not fit.
func pathEnd(path text.Line, width int, ellipsis string) text.Line {
	total := path.Width()
	if total <= width {
		return path
	}
	room := width - text.Width(ellipsis)
	if room <= 0 {
		return nil
	}
	from := path.OffsetAt(total - room)
	if path.ColumnOf(from) < total-room {
		from = path.NextCluster(from)
	}
	if folder := strings.IndexByte(path.String()[from:], '/'); folder > 0 {
		from += folder
	}
	return append(text.Of(ellipsis, path[0].Style), path.Slice(from, path.ByteLen())...)
}

func showsAside(width, columns int) bool {
	return width >= asideMinColumns && columns > 0 && columns <= width/2
}

func (r candidateRow) paint(view base.RowView, row base.Row[base.Candidate]) {
	item, look, band := row.Item, view.Look, view.Band(row.Selected)
	muted, marked := band.Merge(look.Subtle), band.Merge(look.Accent)
	if row.Selected {
		muted = band.Merge(r.theme.Muted)
		view.Text(0, 0, r.theme.Glyphs.Marker, marked)
	}
	width, _ := view.Size()
	left, right := previewInset(r.theme.Glyphs), width
	for i := range r.lead {
		r.lead[i].Style = band.Merge(r.lead[i].Style)
	}
	left += r.lead.Draw(view.View, left, 0)
	if aside := r.aside.Width(); showsAside(width, aside) {
		for i := range r.aside {
			r.aside[i].Style = muted.Merge(r.aside[i].Style)
		}
		r.aside.Draw(view.View, right-aside, 0)
		right -= aside + columnGap
	}
	label := text.Highlight(item.DisplayLabel(), item.LabelMatches, band, marked)
	if r.paths {
		label = quietFolders(label, band, band.Merge(r.theme.Muted))
	}
	detail := func(width int) text.Line {
		shown := item.Detail
		if !r.paths {
			shown = fitStatusLabels(shown, width)
		}
		style := muted
		if row.Selected && r.column > 0 && !r.paths {
			style = band
		}
		return text.Highlight(shown, item.DetailMatches, style, marked).Truncate(width, look.Ellipsis)
	}
	room := right - left
	if r.column > 0 {
		column, limit := min(r.column, width/3), room
		if r.paths {
			column = min(r.column, room/2)
			limit = column - columnGap
		}
		// Keep the descriptions aligned as the selection changes.
		if r.usage != "" && label.Width()+1+text.Width(r.usage)+columnGap <= column {
			label = append(label, text.Of(" "+r.usage, muted)...)
		}
		used := r.shorten(label, limit, look.Ellipsis).Draw(view.View, left, 0)
		column = left + max(used+columnGap, column)
		detail(right-column).Draw(view.View, column, 0)
		return
	}
	if item.Detail != "" {
		// A short detail such as an age stays in view beside a long label.
		shown := detail(max(room-label.Width()-columnGap, room/2))
		shown.Draw(view.View, right-shown.Width(), 0)
		room -= shown.Width() + columnGap
	}
	r.shorten(label, room, look.Ellipsis).Draw(view.View, left, 0)
}

// picker finds one of many choices with a search field above them.
type picker[T any] struct {
	*base.Picker[T]
	pickerConfig[T]
	theme kit.Theme
	group *scene.Group
	// window is how many rows the choices have on the screen.
	window int
	// first and end bound the rows Oolong painted before the footer, including headings.
	first, end int
	// selected is the choice that was current before the last change.
	selected int
}

type pickerConfig[T any] struct {
	followSelection bool
	placeholder     string
	// source finds the choices for a query. Without it the query filters those
	// of the list.
	source func(context.Context, string, func(base.Matches[T]))
	// key names a choice, so the selection follows it through a refresh.
	key func(T) string
	// label, detail, aside, column and paths are as in [candidateRow].
	label, detail func(T) string
	aside         func(T) text.Line
	column        int
	paths         bool
	indicator     func(T) text.Line
	// matched marks what source has found.
	matched func(T) (label, detail []int)
	// heading reports an entry that names the group below it, or that only sets
	// one apart. It cannot be chosen.
	heading func(T) (string, bool)
	// empty says why there are no choices, if the query is not the reason.
	empty  func() string
	choose func(T)
	// preview shows what the row of the current choice leaves out. It is empty
	// when the row already says everything.
	preview     func(item T, width int) kit.Stack
	previewRows int
}

func newPicker[T any](theme kit.Theme, config pickerConfig[T]) *picker[T] {
	config.previewRows = cmp.Or(config.previewRows, defaultPreviewRows)
	p := &picker[T]{theme: theme, pickerConfig: config}
	query := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: config.placeholder},
		Scope:    theme.Scope(), Prompt: kit.Glyphs.Prompt,
	})
	list := base.NewList(base.ListConfig[T]{RowsConfig: base.RowsConfig[T]{
		Key: config.key, Text: p.text, Row: p.row, Keys: pickerKeys(), FollowSelection: config.followSelection,
		Act: func(_ context.Context, item T, action keymap.Action) (scene.ActionState, error) {
			if action != base.Activate {
				return scene.Unchanged, scene.ErrUnavailable
			}
			if _, heads := p.headed(item); heads {
				return scene.Unchanged, nil
			}
			config.choose(item)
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
		Query: query.Controller(), List: list, Source: config.source, Content: p.group.Element(),
	})
	if config.heading != nil {
		list.Subscribe(p.passHeadings)
	}
	return p
}

func pickerKeys() *keymap.Map {
	keys := base.DefaultPickerKeys()
	keys.Bind(base.SelectPrev, input.Ctrl.Rune('p'))
	keys.Bind(base.SelectNext, input.Ctrl.Rune('n'))
	keys.Bind(base.SelectFirst, input.Chord{Code: input.Home, Mods: input.Ctrl})
	keys.Bind(base.SelectLast, input.Chord{Code: input.End, Mods: input.Ctrl})
	return keys
}

// headed returns the title of a heading.
func (p *picker[T]) headed(item T) (string, bool) {
	if p.heading == nil {
		return "", false
	}
	return p.heading(item)
}

func (p *picker[T]) headedAt(row int) bool {
	item, ok := p.List().At(row)
	if !ok {
		return false
	}
	_, heads := p.headed(item)
	return heads
}

// passHeadings moves the selection on over a heading and keeps the headings
// above it in view.
func (p *picker[T]) passHeadings() {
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
func (p *picker[T]) rows(width int) int {
	rows := 2 + max(p.List().Len(), 1)
	if p.previews(width) {
		rows += 1 + p.previewRows
	}
	return rows
}

func (p *picker[T]) previews(width int) bool {
	return p.preview != nil && slices.ContainsFunc(p.List().Items(), func(item T) bool { return len(p.preview(item, width)) > 0 })
}

func (p *picker[T]) layout(space scene.Space, _ []scene.Item) []image.Rectangle {
	gap, preview := 0, 0
	if space.Y >= min(spacedPickerRows, p.rows(space.X)) {
		gap = 1
	}
	list := space.Y - 1 - gap
	if space.Y >= previewPickerRows && p.previews(space.X) {
		preview = min(p.previewRows, max(minPreviewRows, space.Y/3-gap, list-p.List().Len()-gap))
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
func (p *picker[T]) paintAbsence(frame scene.Frame) {
	width, height := frame.Size()
	if height == 0 || p.List().Error() != nil {
		return
	}
	var reason string
	if p.empty != nil {
		reason = p.empty()
	}
	if p.Pending() {
		reason = "Searching" + p.theme.Glyphs.Ellipsis
	}
	inset := previewInset(p.theme.Glyphs)
	text.Of(cmp.Or(reason, "No matches"), p.theme.Muted).
		Truncate(width-inset, p.theme.Glyphs.Ellipsis).Draw(frame.View, inset, 0)
}

func (p *picker[T]) paintPreview(frame scene.Frame) {
	if item, ok := p.List().Current(); ok && p.preview != nil {
		width, _ := frame.Size()
		p.preview(item, width).Draw(frame.View)
	}
}

// visibleChoice uses the last painted rows for layout and hints. Actions still need PresentedCurrent.
func (p *picker[T]) visibleChoice() (T, bool) {
	list := p.List()
	if row := list.Selected(); p.first <= row && row < p.end {
		return list.Current()
	}
	var zero T
	return zero, false
}

func (p *picker[T]) showsEnd() bool { return p.end == p.List().Shown() }

// position tells which choices are in view, unless all of them are.
func (p *picker[T]) position() string {
	list := p.List()
	if p.end == 0 || p.first == 0 && p.showsEnd() {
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
	number := func(count int) string { return format.Thousands(int64(count)) }
	return number(above+1) + "–" + number(above+shown) + "/" + number(total)
}

// previewInset aligns a preview with the labels above it.
func previewInset(glyphs kit.Glyphs) int { return text.Width(glyphs.Marker) + 1 }

func previewLines(lines []text.Line, glyphs kit.Glyphs) kit.Stack {
	stack := make(kit.Stack, 0, len(lines))
	for _, line := range lines {
		stack = append(stack, kit.Indent{Body: kit.Split{Start: line, Ellipsis: glyphs.Ellipsis}, Left: previewInset(glyphs)})
	}
	return stack
}

func (p *picker[T]) Element() scene.Element { return p.Picker.Element() }

// parts are the texts of a row. A local filter searches them joined by one
// space.
func (p *picker[T]) parts(item T) (label, detail string, aside text.Line) {
	label = p.label(item)
	if p.detail != nil {
		detail = p.detail(item)
	}
	if p.aside != nil {
		aside = p.aside(item)
	}
	return label, detail, aside
}

func (p *picker[T]) text(item T) string {
	if _, heads := p.headed(item); heads {
		return ""
	}
	label, detail, aside := p.parts(item)
	return withoutCapitals(label + " " + detail + " " + aside.String())
}

// withoutCapitals is for a search that prefers matches in the case of the query
// to better ones. A text whose bytes would move stays as it is.
func withoutCapitals(value string) string {
	if lower := strings.ToLower(value); len(lower) == len(value) {
		return lower
	}
	return value
}

func (p *picker[T]) row(view base.RowView, row base.Row[T]) {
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
	if p.matched != nil {
		candidate.LabelMatches, candidate.DetailMatches = p.matched(row.Item)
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
	painter := candidateRow{theme: p.theme, column: p.column, aside: aside, paths: p.paths}
	if p.indicator != nil {
		painter.lead = p.indicator(row.Item)
	}
	painter.paint(view, base.Row[base.Candidate]{Item: candidate, At: row.At, Selected: row.Selected})
}
