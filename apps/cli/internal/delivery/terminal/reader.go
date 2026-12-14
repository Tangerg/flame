package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/extensions/highlight"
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
	readerFind     keymap.Action = "find"
	readerNext     keymap.Action = "next match"
	readerPrevious keymap.Action = "previous match"
	readerCopy     keymap.Action = "copy"
)

type readerDocument struct {
	Title    string
	Detail   string
	Sections []toolSection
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
	search         base.TranscriptSearch
	problem        string
	refreshFailure string
	title          string
	detail         string

	openSearch func()
	copyNotice string
}

func newReaderPane(theme kit.Theme, glyphs kit.Glyphs, syntax highlight.Renderer, clipboard base.Clipboard) *readerPane {
	keys := base.DefaultScrollKeys()
	keys.Bind(readerFind, input.Ctrl.Rune('f'))
	keys.Bind(readerNext, input.Chord{Code: input.F3})
	keys.Bind(readerPrevious, input.Shift.With(input.F3))
	keys.Bind(readerCopy, input.Alt.Rune('c'))
	keys.SetPressOnly(readerFind, true)
	keys.SetPressOnly(readerCopy, true)
	r := &readerPane{
		theme: theme, glyphs: glyphs, syntax: syntax, clipboard: clipboard,
		keys: keys,
	}
	r.group = scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Element: scene.ElementConfig{
			Key:     "reader",
			Preview: func(event scene.Event) scene.EventResult { return event.Result(r.handleShortcut(event.Input())) },
		},
	})
	r.resetContent(nil, readerAtTop)
	return r
}

type readerPlacement uint8

const (
	readerAtTop readerPlacement = iota
	readerKeepsPlace
)

func (r *readerPane) replace(document readerDocument, placement readerPlacement) {
	r.refreshFailure = ""
	r.title = strings.TrimSpace(document.Title)
	if r.title == "" {
		r.title = "Transcript entry"
	}
	r.detail = strings.TrimSpace(document.Detail)
	var blocks []readerSection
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
	r.resetContent(blocks, placement)
	r.selection.Clear()
}

func (r *readerPane) resetContent(blocks []readerSection, placement readerPlacement) {
	var anchor base.ReadingAnchor
	var anchored bool
	previous := r.sections
	r.sections = make(map[readerSectionKey]base.BlockID, len(blocks))
	if r.content != nil {
		// At the top a directory refresh must expose newly prepended entries.
		// An active match, a scrolled viewport or following the end has its own anchor.
		if placement == readerKeepsPlace && (r.scroll.Offset() != 0 || r.scroll.FollowingEnd() || r.search.Query() != "") {
			anchor, anchored = r.content.ReadingAnchor()
		}
		r.content.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Key: "reader-window", MaxItems: max(len(blocks), 1), Keys: r.keys,
			Gesture: func(g base.TranscriptGesture) {
				if g.Kind != base.TranscriptClick {
					r.copy()
				}
			},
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
		if id, ok := previous[block.key]; ok {
			targets[id] = item.ID()
		}
	}
	if !anchored || !r.content.RestoreReading(anchor, targets[anchor.Point.Content]) {
		r.scroll.ToTop()
	}
	if placement == readerKeepsPlace && r.search.Query() != "" {
		r.search.Restore(r.content, &r.search, targets)
	}
	if err := r.group.Set(
		scene.Item{Size: layout.Fixed(1), Element: scene.NewElement(scene.ElementConfig{Paint: r.drawHeading})},
		scene.Item{Size: layout.Flex(1), Element: view.Element(), Paint: r.drawBody},
	); err != nil {
		panic(err)
	}
}

func (r *readerPane) Element() scene.Element { return r.group.Element() }

func (r *readerPane) drawHeading(frame scene.Frame) {
	kit.Label{Text: r.title, Style: r.theme.Strong, Ellipsis: r.glyphs.Ellipsis}.Draw(frame.View)
	if r.detail != "" {
		kit.Label{Text: r.detail, Style: r.theme.Subtle, Align: layout.End, Ellipsis: r.glyphs.Ellipsis}.Draw(frame.View)
	}
}

func (r *readerPane) drawBody(frame scene.Frame) {
	width, height := frame.Size()
	body := frame.Sub(grid.Area(0, 0, width, max(height-1, 0)))
	window := r.surface.Draw(body)
	footer := frame.Sub(grid.Area(0, max(height-1, 0), width, min(height, 1)))
	label := r.footerAt(window.Content, window.BodyFrom-window.Content.StartRow(), max(height-1, 1), width)
	kit.Label{Text: label, Style: r.theme.Subtle, Align: layout.End, Ellipsis: r.glyphs.Ellipsis}.Draw(footer.View)
}

func (r *readerPane) footerAt(content base.TranscriptLayout, offset, window, width int) string {
	total := content.Height()
	if r.copyNotice != "" {
		return r.copyNotice
	}
	if r.refreshFailure != "" {
		return r.refreshFailure
	}
	if r.problem != "" {
		return r.problem
	}
	if total <= 0 {
		return "esc close"
	}
	first := min(offset+1, total)
	last := min(offset+window, total)
	percent := min((last*100)/total, 100)
	search := ""
	if r.search.Query() != "" {
		search = " · " + matchCount(r.content.MatchCount(content))
	}
	full := fmt.Sprintf("rows %d-%d/%d · %d%%%s · ctrl+f search · alt+c copy · esc close", first, last, total, percent, search)
	if text.Width(full) <= width {
		return full
	}
	return fmt.Sprintf("%d%%%s · esc close · ctrl+f find · alt+c copy", percent, search)
}

func (r *readerPane) RefreshFailed(message string) {
	r.refreshFailure = message
}

func (r *readerPane) handleShortcut(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false
	}
	r.selection.Done()
	r.copyNotice = ""
	action, _ := r.keys.ActionFor(key)
	switch action {
	case readerFind:
		if r.openSearch != nil {
			r.openSearch()
		}
		return true
	case readerNext:
		r.search.Step(r.content, 1)
		return true
	case readerPrevious:
		r.search.Step(r.content, -1)
		return true
	case readerCopy:
		r.copy()
		return true
	default:
		return false
	}
}

func (r *readerPane) Find(query string) {
	r.copyNotice, r.problem = "", ""
	r.search.Find(r.content, strings.TrimSpace(query))
}

func (r *readerPane) copy() {
	layout := r.content.Layout()
	value, err := r.selection.Text(layout)
	if err != nil {
		r.copyNotice = "could not read selection: " + statusLineText(err.Error())
		return
	}
	if value == "" {
		value = strings.TrimRight(layout.Text(), "\n")
	}
	if value == "" {
		r.copyNotice = "nothing to copy"
	} else if err := r.clipboard.Copy(value); err != nil {
		r.copyNotice = "copy failed: " + statusLineText(err.Error())
	} else {
		r.copyNotice = "copied reader text · esc close"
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
