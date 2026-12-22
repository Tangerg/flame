package terminal

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Folding is a view of one committed edit. The editor keeps the original text,
// attachment positions and undo step even while only the summary is visible.
type pastePreview struct {
	target base.EditTarget
	label  string
}

func (p *promptView) handlePaste(event input.Event) bool {
	editor := p.composer.Controller()
	before := editor.Revision()
	switch ev := event.(type) {
	case input.Paste:
		editor.Insert(ev.Text)
		p.foldPaste(before)
		return true
	case input.Key:
		if !ev.Down() {
			return false
		}
		if p.paste != nil {
			expand := ev.Is(input.Right, 0) && p.pasteCollapsed()
			p.expandPaste()
			if expand {
				return true
			}
		}
		if action, _ := editor.Keys().ActionFor(ev); action != base.Paste {
			return false
		}
		complete := func(err error) {
			if err == nil {
				p.foldPaste(before)
			} else if err != base.ErrPasteStale {
				p.composer.notify("paste: " + err.Error())
			}
		}
		if err := editor.Paste(p.composer.ctx, complete); err != nil {
			complete(err)
		}
		return true
	}
	return false
}

func (p *promptView) foldPaste(before uint64) {
	editor := p.composer.Controller()
	change := editor.Session().LastChange()
	if change.Before != before || change.After == before {
		return
	}
	start, _, end := change.Bounds()
	inserted := editor.Text()[start:end]
	lines := strings.Count(inserted, "\n") + 1
	label := countedNoun(lines, "line")
	if lines <= composerMaxRows {
		width := p.footer.Value().editor.Dx() - text.Width(p.composer.Prompt())
		if width <= 0 || text.Width(inserted) <= width*composerMaxRows {
			return
		}
		label = formatRuntimeBytes(len(inserted))
	}
	message, err := p.composer.message()
	if err != nil {
		p.composer.notify(err.Error())
		return
	}
	if _, _, command := parseSlashCommand(message.Text); command || !message.HasTextInput() {
		return
	}
	p.paste = &pastePreview{target: editor.Target(), label: "Pasted " + label}
}

func (p *promptView) pasteCollapsed() bool {
	return p.paste != nil && p.paste.target.Current(p.composer.Controller()) &&
		!p.completion.popup.Open() && !p.completion.popup.Pending()
}

func (p *promptView) drawPaste(frame scene.Frame) {
	editor := p.composer.Controller()
	start, _, end := editor.Session().LastChange().Bounds()
	source := editor.Text()
	width, _ := frame.Size()
	ellipsis := p.box.Glyphs.Ellipsis
	badge := text.Of(p.box.Glyphs.Collapsed+" "+p.paste.label, p.theme.Accent)
	left := text.Of(statusLineText(source[:start]), p.theme.Text)
	right := text.Of(statusLineText(source[end:]), p.theme.Text)
	room := max(width-badge.Width()-3, 0)
	left = left.Truncate(max(room/2, room-right.Width()), ellipsis)
	x := left.Draw(frame.View, 0, 0)
	if x > 0 {
		x++
	}
	x += badge.Truncate(width-x, ellipsis).Draw(frame.View, x, 0)
	if editor.Element().Focused() {
		frame.PlaceCursor(x, 0, editor.CursorStyle())
	}
	if len(right) == 0 {
		right = p.excerpt(source[start:end])
	}
	right.Truncate(max(width-x-2, 0), ellipsis).Draw(frame.View, x+2, 0)
}

func (p *promptView) excerpt(source string) text.Line {
	first, rest, multi := strings.Cut(strings.TrimSpace(source), "\n")
	if multi {
		separator := p.box.Glyphs.Bullet
		if last := strings.LastIndexByte(rest, '\n'); last >= 0 {
			separator, rest = p.box.Glyphs.Ellipsis, rest[last+1:]
		}
		first += "  " + separator + "  " + rest
	}
	return text.Of(text.Printable(first), p.theme.Muted)
}

func (p *promptView) expandPaste() {
	p.paste = nil
	p.Element().Invalidate()
}
