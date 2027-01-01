package terminal

import (
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/dustin/go-humanize"
)

// Folding is a view of one committed edit. The editor keeps the original text,
// attachment positions and undo step even while only the summary is visible.
type pastePreview struct {
	target base.EditTarget
	label  string
}

// handleEdit reads the editing keys that mean more in the prompt than in its
// editor, which reads every key declined here.
func (p *promptView) handleEdit(key input.Key) bool {
	if p.paste != nil {
		expand := key.Is(input.Right, 0) && p.pasteCollapsed()
		p.expandPaste()
		if expand {
			return true
		}
	}
	editor := p.composer.Controller()
	_, handled := runBound(editor.Bindings().Map(), key, func(action keymap.Action) bool {
		if action == base.Paste {
			p.pasteClipboard()
			return true
		}
		start, end, selected := editor.Selection()
		if !selected {
			return false
		}
		switch action {
		case base.MoveLeft:
			editor.SetCursor(start)
		case base.MoveRight:
			editor.SetCursor(end)
		case base.KillToStart, base.KillToEnd, base.DeleteWordBack:
			return editor.DeleteSelection()
		default:
			return false
		}
		editor.SelectNone()
		return true
	})
	return handled
}

func (p *promptView) insertPaste(value string) {
	editor := p.composer.Controller()
	before := editor.Revision()
	editor.Insert(value)
	p.foldPaste(before)
}

func (p *promptView) pasteClipboard() {
	editor := p.composer.Controller()
	before := editor.Revision()
	complete := func(err error) {
		if err == nil {
			p.foldPaste(before)
		} else if err != base.ErrPasteStale {
			warnFailed(p.composer.notices, "paste", err)
		}
	}
	if err := editor.Paste(p.composer.ctx, complete); err != nil {
		complete(err)
	}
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
		width := p.footer.Value().editor.Dx() - text.Width(p.theme.Glyphs.Prompt())
		if width <= 0 || text.Width(inserted) <= width*composerMaxRows {
			return
		}
		label = humanize.IBytes(uint64(len(inserted)))
	}
	message, err := p.composer.message()
	if err != nil {
		p.composer.notices.Warn(err.Error())
		return
	}
	if _, _, command := p.completion.commands.parse(message.Text); command || !message.HasTextInput() {
		return
	}
	p.paste = &pastePreview{target: editor.Target(), label: "Pasted " + label}
}

func (p *promptView) pasteCollapsed() bool {
	return p.paste != nil && p.paste.target.Current(p.composer.Controller()) &&
		!p.composer.popup.Open() && !p.composer.popup.Pending()
}

func (p *promptView) drawPaste(frame scene.Frame) {
	editor := p.composer.Controller()
	start, _, end := editor.Session().LastChange().Bounds()
	source := editor.Text()
	width, _ := frame.Size()
	ellipsis := p.theme.Glyphs.Ellipsis
	badge := text.Of(p.theme.Glyphs.Collapsed+" "+p.paste.label, p.theme.Accent)
	left := text.Of(reading.OneLine(source[:start]), p.theme.Text)
	right := text.Of(reading.OneLine(source[end:]), p.theme.Text)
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
	available := width - x - 2
	if len(right) == 0 {
		right = p.excerpt(source[start:end], available)
	} else {
		right = right.Truncate(available, ellipsis)
	}
	right.Draw(frame.View, x+2, 0)
}

func (p *promptView) excerpt(source string, width int) text.Line {
	line := func(s string) text.Line {
		return text.Of(text.Printable(strings.TrimSpace(s)), p.theme.Muted)
	}
	first, rest, multi := strings.Cut(strings.TrimSpace(source), "\n")
	head := line(first)
	ellipsis := p.theme.Glyphs.Ellipsis
	if !multi {
		return head.Truncate(width, ellipsis)
	}
	last := strings.LastIndexByte(rest, '\n')
	tail := line(rest[last+1:])
	headWidth, tailWidth := head.Width(), tail.Width()
	separator := "  " + p.theme.Glyphs.Bullet + "  "
	if last < 0 && headWidth+text.Width(separator)+tailWidth <= width {
		return head.WithSuffix(width, separator+tail.String())
	}

	// Read both lines from the start. Clipping the start of the last
	// instruction could turn "do not run" into "run".
	gap := " " + ellipsis + " "
	room := width - text.Width(gap)
	if room < 4 {
		return head.WithSuffix(width, ellipsis)
	}
	// Keep the shorter line intact when the other can still show a
	// wide character. Share the space when neither line fits.
	switch {
	case headWidth < tailWidth && headWidth+2+text.Width(ellipsis) <= room:
		tailWidth = room - headWidth
	case tailWidth+2 > room:
		tailWidth = room / 2
	}
	return head.WithSuffix(width, gap+tail.Truncate(tailWidth, ellipsis).String())
}

func (p *promptView) expandPaste() {
	p.paste = nil
	p.Element().Invalidate()
}
