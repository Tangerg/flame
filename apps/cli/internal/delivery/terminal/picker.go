package terminal

import (
	"cmp"
	"context"
	"fmt"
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

// candidateRows marks the selected row in a column of its own.
type candidateRows struct{ marker string }

func (r candidateRows) width(candidate base.Candidate) int {
	return layout.Sum(text.Width(r.marker), 1, candidate.Width())
}

func (r candidateRows) paint(view base.RowView, row base.Row[base.Candidate]) {
	base.PaintCandidate(r.mark(view, row.Selected), row)
}

// mark returns the row beside the marker column.
func (r candidateRows) mark(view base.RowView, selected bool) base.RowView {
	style := view.Band(selected)
	if selected {
		view.Text(0, 0, r.marker, style.Merge(view.Look.Accent))
	}
	width, height := view.Size()
	inset := text.Width(r.marker) + 1
	view.View = view.Sub(grid.Area(inset, 0, width-inset, height))
	return view
}

// columnRows starts every detail at one column and keeps a key at the right
// edge, so a list scans in columns.
type columnRows struct {
	candidateRows
	column int
	key    func(base.Candidate) string
}

const (
	columnGap        = 2
	keyColumnMinimum = 72
)

func (r columnRows) paint(view base.RowView, row base.Row[base.Candidate]) {
	width, _ := view.Size()
	style := view.Band(row.Selected).Merge(view.Look.Subtle)
	if r.key != nil && width >= keyColumnMinimum {
		if key := text.Of(r.key(row.Item), style); len(key) > 0 {
			key.Draw(view.View, width-key.Width(), 0)
			width -= key.Width() + columnGap
		}
	}
	column := min(r.column, max(16, width/3))
	if room := width - column; room > 0 {
		row.Item.Detail = text.Of(row.Item.Detail, style).Truncate(room, view.Look.Ellipsis).String()
	}
	used := min(width, max(r.width(row.Item), column+text.Width(row.Item.Detail)))
	view.View = view.Sub(grid.Area(0, 0, used, 1))
	r.candidateRows.paint(view, row)
}

type picker[T any] struct {
	*base.Picker[T]
	theme     kit.Theme
	group     *scene.Group
	total     func() int
	indicator func(T) text.Line
	matched   func(T) (label, detail []int)
	label     func(T) string
	detail    func(T) string
	hint      string
	align     layout.Align
	empty     func() string
	paint     base.RowPainter[base.Candidate]

	preview     func(T, int) kit.Stack
	previewRows int
}

type pickerConfig[T any] struct {
	placeholder string
	footer      scene.Element
	source      func(context.Context, string, func(base.Matches[T]))
	// key names an item, so the selection follows it through a refresh.
	key    func(T) string
	label  func(T) string
	detail func(T) string
	choose func(T)
	// preview shows what the highlighted row leaves out. It is empty when the
	// row already says everything.
	preview     func(item T, width int) kit.Stack
	previewRows int
}

func newPicker[T any](theme kit.Theme, config pickerConfig[T]) *picker[T] {
	p := &picker[T]{theme: theme, label: config.label, detail: config.detail, align: layout.End,
		preview: config.preview, previewRows: cmp.Or(config.previewRows, defaultPreviewRows)}
	if config.footer.IsZero() {
		config.footer = scene.NewElement(scene.ElementConfig{Paint: p.footer})
	}
	p.Picker = kit.NewPicker(kit.PickerConfig[T]{
		Scope: theme.Scope(), Placeholder: config.placeholder, Source: config.source,
		List: base.ListConfig[T]{RowsConfig: base.RowsConfig[T]{
			Key: config.key, Text: p.itemText, Row: p.row,
			Act: func(_ context.Context, item T, action keymap.Action) (scene.ActionState, error) {
				if action != base.Activate {
					return scene.Unchanged, scene.ErrUnavailable
				}
				config.choose(item)
				return scene.Applied, nil
			},
		}},
	})
	p.List().Bindings().SetMap(pickerKeys())
	p.group = scene.NewGroup(scene.GroupConfig{
		Items:   []scene.Item{{Element: p.Picker.Element()}, {Element: scene.NewElement(scene.ElementConfig{Paint: p.drawPreview})}, {Element: config.footer}},
		Layout:  p.layout,
		Element: scene.ElementConfig{Measure: layout.MeasureRows(p.rows)},
	})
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

const (
	spacedPickerRows   = 10
	previewPickerRows  = 7
	defaultPreviewRows = 4
)

// rows sizes for the unfiltered list so typing never moves the search field.
func (p *picker[T]) rows(width int) int {
	rows := 3 + max(p.List().Len(), 1)
	if p.previews(width) {
		rows += 1 + p.previewRows
	}
	return rows
}

func (p *picker[T]) previews(width int) bool {
	return p.preview != nil && slices.ContainsFunc(p.List().Items(), func(item T) bool { return len(p.preview(item, width)) > 0 })
}

func (p *picker[T]) layout(space scene.Space, _ []scene.Item) []image.Rectangle {
	footer, gap, preview := min(1, max(0, space.Y-2)), 0, 0
	if space.Y >= min(spacedPickerRows, p.rows(space.X)) {
		gap = 1
	}
	body := space.Y - footer - gap
	if space.Y >= previewPickerRows && p.previews(space.X) {
		preview = min(p.previewRows, max(space.Y/3, body-1-p.List().Len())-gap)
		body -= preview + gap
	}
	return []image.Rectangle{
		grid.Area(0, 0, space.X, body), grid.Area(0, body+gap, space.X, preview), grid.Area(0, space.Y-footer, space.X, footer),
	}
}

func (p *picker[T]) drawPreview(frame scene.Frame) {
	if item, ok := p.List().Current(); ok && p.preview != nil {
		width, _ := frame.Size()
		p.preview(item, width).Draw(frame.View)
	}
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

func (p *picker[T]) Element() scene.Element { return p.group.Element() }

func (p *picker[T]) itemText(item T) string {
	return p.label(item) + " " + p.detail(item)
}

func (p *picker[T]) footer(frame scene.Frame) {
	hint := p.hint
	if hint == "" {
		hint = "· enter select · esc close"
	}
	shown, total := p.List().Shown(), p.List().Len()
	if p.total != nil {
		total = p.total()
	}
	label := fmt.Sprintf("%d/%d %s", shown, total, hint)
	switch {
	case p.Pending():
		label = "Searching" + p.theme.Glyphs.Ellipsis
	case p.List().Error() != nil:
		label = "Edit the search or press esc"
	case total == 0 && p.empty != nil:
		label = p.empty()
	case shown == 0:
		label = "No matches · edit the search or press esc"
	}
	for text.Width(label) > frame.Bounds().Dx() {
		end := strings.LastIndex(label, format.Separator)
		if end < 0 {
			break
		}
		label = label[:end]
	}
	kit.Label{Text: label, Style: p.theme.Subtle, Align: p.align, Ellipsis: p.theme.Glyphs.Ellipsis}.Draw(frame.View)
}

func (p *picker[T]) row(view base.RowView, row base.Row[T]) {
	candidate := base.Candidate{Label: p.label(row.Item), Detail: p.detail(row.Item)}
	if p.matched != nil {
		candidate.LabelMatches, candidate.DetailMatches = p.matched(row.Item)
	} else {
		// Local filters match the two fields joined by one space in itemText.
		for _, at := range row.Match.At {
			switch {
			case at < len(candidate.Label):
				candidate.LabelMatches = append(candidate.LabelMatches, at)
			case at > len(candidate.Label):
				candidate.DetailMatches = append(candidate.DetailMatches, at-len(candidate.Label)-1)
			}
		}
	}
	shown := base.Row[base.Candidate]{Item: candidate, At: row.At, Selected: row.Selected}
	if p.paint != nil {
		p.paint(view, shown)
		return
	}
	band := view.Band(row.Selected)
	// A short detail such as an age stays in view beside a long label.
	if width, _ := view.Size(); candidate.Detail != "" && text.Width(candidate.Detail) <= max(shortPickerDetail, width/3) {
		detail := text.Highlight(candidate.Detail, candidate.DetailMatches, band.Merge(view.Look.Subtle), band.Merge(view.Look.Accent))
		if used := width - detail.Width() - columnGap; used > 0 {
			detail.Draw(view.View, width-detail.Width(), 0)
			shown.Item.Detail = ""
			view.View = view.Sub(grid.Area(0, 0, used, 1))
		}
	}
	view = candidateRows{marker: p.theme.Glyphs.Marker}.mark(view, row.Selected)
	if p.indicator != nil {
		line := p.indicator(row.Item)
		for i := range line {
			line[i].Style = band.Merge(line[i].Style)
		}
		width, _ := view.Size()
		x := line.Draw(view.View, 0, 0)
		view.View = view.Sub(grid.Area(x, 0, width-x, 1))
	}
	base.PaintCandidate(view, shown)
}

const shortPickerDetail = 12
