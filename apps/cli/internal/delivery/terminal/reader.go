package terminal

import (
	"fmt"
	"slices"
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

type readerPane struct {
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
	var blocks []grid.Drawable
	presentation := blockPresentation{Theme: r.theme, Glyphs: r.glyphs, Syntax: r.syntax}
	for _, section := range document.Sections {
		rendered := renderToolSections(presentation, []toolSection{section}, fullToolDetail)
		for _, block := range rendered {
			blocks = append(blocks, newReaderSectionBlock(r.theme, section.Title, block))
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, &kit.Entry{Theme: r.theme, Body: kit.NewParagraph("No content is available for this entry.", r.theme.Text)})
	}
	r.resetContent(blocks, placement)
	r.selection.Clear()
}

func (r *readerPane) resetContent(blocks []grid.Drawable, placement readerPlacement) {
	var anchor base.ReadingAnchor
	section := -1
	if r.content != nil {
		if placement == readerKeepsPlace {
			anchor, _ = r.content.ReadingAnchor()
			section = slices.Index(r.content.BlockIDs(), anchor.Point.Content)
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
	var target base.BlockID
	for i, block := range blocks {
		item, err := r.content.Add(block)
		if err != nil {
			panic(err)
		}
		if i == section {
			target = item.ID()
		}
	}
	if placement == readerAtTop || !r.content.RestoreReading(anchor, target) {
		r.scroll.ToTop()
	}
	view.Element().SetPaint(r.drawBody)
	if err := r.group.Set(
		scene.Item{Size: layout.Fixed(1), Element: scene.NewElement(scene.ElementConfig{Paint: r.drawHeading})},
		scene.Item{Size: layout.Flex(1), Element: view.Element()},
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
	label := r.footerAt(window.Content.Height(), window.BodyFrom-window.Content.StartRow(), max(height-1, 1), width)
	kit.Label{Text: label, Style: r.theme.Subtle, Align: layout.End, Ellipsis: r.glyphs.Ellipsis}.Draw(footer.View)
}

func (r *readerPane) footerAt(total, offset, window, width int) string {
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
		search = " · " + matchCount(r.content.MatchCount(r.content.Layout()))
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
