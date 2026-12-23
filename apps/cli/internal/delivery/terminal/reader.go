package terminal

import (
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type readerDocument struct {
	Title       string
	Detail      string
	Sections    []toolSection
	body        grid.Drawable
	entries     []*transcriptEntry
	details     *readerDocument
	prose       bool
	live        bool
	alternate   string
	shellAction keymap.Action
}

type readerTarget interface {
	readerDocument() readerDocument
}

func (d readerDocument) readerDocument() readerDocument { return d }

type readerSectionKey struct {
	title   string
	style   toolSectionStyle
	ordinal int
}

type readerSection struct {
	key  readerSectionKey
	body grid.Drawable
}

type readerPane struct {
	sections  map[readerSectionKey]base.BlockID
	theme     kit.Theme
	glyphs    kit.Glyphs
	syntax    highlight.Renderer
	clipboard base.Clipboard
	keys      *keymap.Map

	content        *base.Transcript
	scroll         *base.Scroll
	selection      *base.Selection
	group          *scene.Group
	surface        *kit.Transcript
	search         readingSearch
	refreshFailure string
	mode           readerMode
	title          string
	detail         string
	prose          bool
	live           bool
	bodyTop        int
	alternate      string
	shellAction    keymap.Action
	confirmShell   func(keymap.Action)

	find         *findBar
	prompts      *interruptPrompts
	close        func()
	toggleSource func()
	backToShells func()
	quote        func(string)
	resume       func()
	metadata     string
	copyNotice   string
	footer       scene.Snapshot[readerFooter]
}

type readerFooter struct {
	content    *base.Transcript
	review     reviewShortcut
	start, end base.TextPoint
	query      string
	rows       int
	controls   []footerControl
}

func newReaderPane(theme kit.Theme, glyphs kit.Glyphs, syntax highlight.Renderer, clipboard base.Clipboard) *readerPane {
	r := &readerPane{
		theme: theme, glyphs: glyphs, syntax: syntax, clipboard: clipboard,
		keys: readerKeys(),
	}
	r.group = scene.NewGroup(scene.GroupConfig{
		Layout: func(size image.Point, _ []scene.Item) []image.Rectangle {
			heading := min(r.heading(size.X).HeightForWidth(size.X), size.Y)
			r.bodyTop = heading
			if size.Y-heading-1 > shortShellHeight {
				r.bodyTop++
			}
			return []image.Rectangle{grid.Area(0, 0, size.X, heading), grid.Area(0, r.bodyTop, size.X, size.Y-r.bodyTop)}
		},
		Element: scene.ElementConfig{
			Key:     "reader",
			Preview: r.preview,
			Enabled: func() bool { return !r.find.bar.Alive() },
		},
	})
	r.resetContent(nil, readerPlacement{})
	return r
}

type readerPlacement struct {
	state    base.ReadingState
	sections map[readerSectionKey]base.BlockID
}

func (r *readerPane) placement() readerPlacement {
	place := readerPlacement{sections: r.sections}
	// At the top a directory refresh must expose newly prepended entries.
	if r.scroll.Offset() != 0 || r.scroll.FollowingEnd() || r.search.Query() != "" {
		place.state = r.search.Capture(r.content)
	}
	return place
}

// A nil placement refreshes the current view. Opening a document or switching
// between details and output supplies the destination's own reading state.
func (r *readerPane) replace(document readerDocument, placement *readerPlacement) {
	r.refreshFailure = ""
	r.copyNotice = ""
	r.title = strings.TrimSpace(document.Title)
	if r.title == "" {
		r.title = "Transcript entry"
	}
	r.detail = strings.TrimSpace(document.Detail)
	r.prose, r.live, r.alternate = document.prose, document.live, document.alternate
	r.shellAction = document.shellAction
	if placement == nil {
		if r.mode == readerOutput && document.body != nil {
			if err := r.content.Replace(r.content.FirstBlock(), document.body); err != nil {
				panic(err)
			}
			return
		}
		current := r.placement()
		placement = &current
	}
	var blocks []readerSection
	if document.body != nil {
		blocks = append(blocks, readerSection{key: readerSectionKey{ordinal: 1}, body: document.body})
	}
	for index, entry := range document.entries {
		blocks = append(blocks, readerSection{key: readerSectionKey{ordinal: index + 1}, body: entry})
	}
	counts := make(map[readerSectionKey]int)
	presentation := blockPresentation{Theme: r.theme, Glyphs: r.glyphs, Syntax: r.syntax}
	for _, section := range document.Sections {
		rendered := renderToolSections(presentation, []toolSection{section}, fullToolDetail)
		for _, block := range rendered {
			key := readerSectionKey{title: section.Title, style: section.Style}
			counts[key]++
			key.ordinal = counts[key]
			blocks = append(blocks, readerSection{key: key, body: newReaderSectionBlock(r.theme, section.Title, block)})
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, readerSection{body: &kit.Entry{Theme: r.theme, Body: kit.NewParagraph("No content is available for this entry.", r.theme.Text)}})
	}
	r.resetContent(blocks, *placement)
}

func (r *readerPane) resetContent(blocks []readerSection, placement readerPlacement) {
	r.sections = make(map[readerSectionKey]base.BlockID, len(blocks))
	if r.content != nil {
		r.content.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Key: "reader-window", MaxItems: max(len(blocks), 1), Keys: r.keys,
			Gesture: r.handleGesture,
		},
		Scope: r.theme.Scope(), Glyphs: r.glyphs,
	})
	r.surface, r.content = view, view.Controller()
	r.scroll, r.selection = r.content.Scroll(), r.content.Selection()
	targets := make(map[base.BlockID]base.BlockID, len(blocks))
	for _, block := range blocks {
		item, err := r.content.Add(block.body)
		if err != nil {
			panic(err)
		}
		r.sections[block.key] = item.ID()
		if id, ok := placement.sections[block.key]; ok {
			targets[id] = item.ID()
		}
	}
	r.search.preview.remap(targets)
	r.search.problem = nil
	if !r.search.Restore(r.content, placement.state, targets) {
		r.scroll.ToTop()
	}
	if err := r.group.Set(
		scene.Item{Element: scene.NewElement(scene.ElementConfig{Paint: r.drawHeading})},
		scene.Item{Element: view.Element(), Paint: r.drawBody},
	); err != nil {
		panic(err)
	}
}

func (r *readerPane) Element() scene.Element { return r.group.Element() }

func (r *readerPane) heading(width int) grid.Drawable {
	title := text.Of(r.title, r.theme.Strong)
	detail := text.Of(r.detail, r.theme.Subtle)
	room := width
	// A growing line count or an exit duration should shorten the log title,
	// not push the selected output down a row. Long diagnostics still wrap.
	if r.mode == readerOutput && detail.Width()+1 < width {
		room -= detail.Width() + 1
		title = title.Truncate(room, r.glyphs.Ellipsis)
	}
	if query := r.search.Query(); query != "" && !r.find.bar.Alive() {
		label := text.Of(" /"+statusLineText(query), r.theme.Accent).Truncate(room/2, r.glyphs.Ellipsis)
		title = append(title.Truncate(room-label.Width(), r.glyphs.Ellipsis), label...)
	}
	if r.detail == "" || title.Width()+1+detail.Width() <= width {
		return kit.Split{Start: title, End: detail, Ellipsis: r.glyphs.Ellipsis}
	}
	summary := kit.NewParagraph(r.detail, r.theme.Subtle)
	summary.MaxRows, summary.Ellipsis = 2, r.glyphs.Ellipsis
	return kit.Stack{kit.Split{Start: title, Ellipsis: r.glyphs.Ellipsis}, summary}
}

func (r *readerPane) drawHeading(frame scene.Frame) {
	width, _ := frame.Size()
	r.heading(width).Draw(frame.View)
}

func (r *readerPane) drawBody(frame scene.Frame) {
	width, height := frame.Size()
	rows := max(height-1, 0)
	finding := r.find.bar.Alive()
	if finding {
		rows = max(height-readerFindHeight, 0)
	} else if height > shortShellHeight {
		rows--
	}
	window := r.surface.Draw(frame.Sub(grid.Area(0, 0, width, rows)))
	footer := readerFooter{content: r.content, query: r.search.Query(), rows: rows}
	footer.start, footer.end = r.selection.Range()
	if height > 0 && !finding {
		r.drawFooter(frame.View, window, &footer)
	}
	r.footer.Stage(frame, footer)
}

func reviewShortcutStyle(theme kit.Theme) grid.Style {
	return theme.Strong.Merge(theme.Accent)
}

// Reserve the right edge so a new request never moves the controls under the pointer.
func (s reviewShortcut) draw(view grid.View, row int, theme kit.Theme, controls *[]footerControl) int {
	width, _ := view.Size()
	if s.dialog == nil {
		return width
	}
	line := text.Of("tab "+s.label, reviewShortcutStyle(theme))
	x := max(0, width-line.Width())
	line.Draw(view, x, 0)
	*controls = append(*controls, footerControl{action: openReview, area: grid.Area(x, row, width-x, 1)})
	return max(0, x-2)
}

func (r *readerPane) drawFooter(view grid.View, window base.TranscriptView, footer *readerFooter) {
	width, height := view.Size()
	x, y := 0, r.bodyTop+height-1
	view = view.Sub(grid.Area(0, height-1, width, 1))
	footer.review = r.prompts.shortcut()
	width = footer.review.draw(view, y, r.theme, &footer.controls)
	content := window.Content
	pending := r.search.Pending(content)
	problem := r.refreshFailure
	if problem == "" && !pending && r.search.problem != nil {
		problem = "search: " + statusLineText(r.search.problem.Error())
	}
	if problem != "" {
		kit.Label{Text: problem, Style: r.theme.Danger, Ellipsis: r.glyphs.Ellipsis}.Draw(view.Sub(grid.Area(0, 0, width, 1)))
		return
	}
	total := content.Height()
	offset := window.BodyFrom - content.StartRow()
	last := min(offset+footer.rows, total)
	progress := fmt.Sprintf("%d%%", last*100/max(total, 1))
	if r.selection.Active() {
		start, fromOK := content.Caret(footer.start)
		end, toOK := content.Caret(footer.end)
		if fromOK && toOK {
			progress = countedNoun(end.Row-start.Row+1, "row")
		}
	}
	if r.resume != nil {
		progress += " · paused"
	} else if r.live && r.scroll.FollowingEnd() {
		progress += " · live"
	} else if r.live && !r.selection.Active() && last < total {
		progress += fmt.Sprintf(" · %d below", total-last)
	}
	hints := hintTheme(r.theme)
	add := func(action keymap.Action, label string) {
		key := firstKey(r.keys, action)
		style := hints.Accent
		if action == base.ScrollBottom {
			style = r.theme.Accent
		}
		line := append(text.Of(key, style), text.Of(" "+label, hints.Muted)...)
		if x+line.Width()+2+text.Width(progress) > width {
			return
		}
		area := grid.Area(x, y, line.Width(), 1)
		line.Draw(view, x, 0)
		footer.controls = append(footer.controls, footerControl{action: action, area: area})
		x = area.Max.X + 2
	}
	if r.selection.Active() {
		add(base.Close, "clear")
		if r.quote != nil && footer.review.dialog == nil {
			add(quoteSelection, "quote")
		}
		add(base.Copy, "copy")
		add(base.ScrollUp, "extend")
		add(base.ScrollDown, "extend")
	} else {
		add(base.Close, "close")
		if r.live && !r.scroll.FollowingEnd() {
			add(base.ScrollBottom, "follow")
		}
		if footer.query != "" {
			count := r.content.MatchCount(content)
			label := matchCount(count)
			if pending {
				label = "finding"
			} else if index := r.content.CurrentMatch(content); index >= 0 && count > 1 {
				label = fmt.Sprintf("match %d/%d", index+1, count)
			}
			add(searchTranscript, label)
			add(clearSearch, "clear")
			if !pending && count > 1 {
				add(nextMatch, "next")
				add(previousMatch, "prev")
			}
			if width-x >= text.Width(progress)+4 {
				x += 2
			}
		}
		switch r.shellAction {
		case stopShell:
			add(stopShell, "stop")
		case releaseShell:
			add(releaseShell, "release")
		}
		if r.toggleSource != nil && r.alternate != "" {
			add(openSource, r.alternate)
		}
		if r.backToShells != nil {
			add(backToShells, "list")
		}
		if footer.query == "" {
			add(searchTranscript, "find")
		}
		add(readerSelect, "select")
		if footer.query == "" {
			add(base.Copy, "copy")
		}
	}
	if r.copyNotice != "" {
		progress = r.copyNotice
	} else if full := fmt.Sprintf("rows %d-%d/%d · %s", min(offset+1, total), last, total, progress); !r.selection.Active() && text.Width(full) <= width-x {
		progress = full
	}
	text.Of(progress, r.theme.Subtle).Truncate(max(width-x, 0), r.glyphs.Ellipsis).Draw(view, max(x, width-text.Width(progress)), 0)
}

func (r *readerPane) RefreshFailed(message string) {
	r.refreshFailure = message
}

func (r *readerPane) Find(query string) {
	r.clearSelection()
	r.search.begin(r.content, query)
}

func (r *readerPane) copy() {
	layout := r.content.Layout()
	value, err := r.selection.Text(layout)
	if err != nil {
		r.copyNotice = "could not read selection: " + statusLineText(err.Error())
		return
	}
	if !r.selection.Active() {
		value = strings.TrimRight(layout.Text(), "\n")
	}
	r.copyValue(value)
}

func (r *readerPane) copyValue(value string) {
	if value == "" {
		r.copyNotice = "nothing to copy"
	} else if err := r.clipboard.Copy(value); err != nil {
		r.copyNotice = "copy failed: " + statusLineText(err.Error())
	} else {
		r.copyNotice = "copied reader text"
	}
}

func (r *readerPane) Shutdown() {
	r.content.Close()
}

func newReaderSectionBlock(theme kit.Theme, title string, content grid.Drawable) grid.Drawable {
	var blocks kit.Stack
	if label := strings.TrimSpace(title); label != "" {
		blocks = append(blocks, kit.Split{Start: text.Of(label, theme.Strong)})
	}
	return append(blocks, content, kit.Gap(1))
}
