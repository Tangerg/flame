package terminal

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

var flameOrange = grid.RGBColor(251, 110, 48)

var brandMark = [...]string{
	"█████ █      ███  █   █ █████",
	"█     █     █   █ ██ ██ █    ",
	"████  █     █████ █ █ █ ████ ",
	"█     █     █   █ █   █ █    ",
	"█     █████ █   █ █   █ █████",
}

var welcomeActions = [...]struct {
	key   keymap.Action
	label string
}{
	{showSessions, "Resume a session"},
	{commandPalette, "Find a command"},
	{chooseModel, "Choose a model"},
	{promptHistory, "Search prompts"},
	{showShortcuts, "Keyboard shortcuts"},
}

type brandBanner struct {
	theme   kit.Theme
	glyphs  kit.Glyphs
	version string
	keys    *keymap.Map
}

const (
	welcomeMenuWidth = 33
	welcomeGap       = 7
)

func (b *brandBanner) HeightForWidth(width int) int {
	if width >= text.Width(brandMark[0])+welcomeGap+welcomeMenuWidth {
		return len(brandMark)
	}
	return len(welcomeActions) + 2
}

func (b *brandBanner) Draw(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	brand := grid.Style{FG: flameOrange, Attr: grid.Bold}
	markWidth := text.Width(brandMark[0])
	title := append(text.Of("Flame CLI", b.theme.Heading), text.Of("  "+b.version, b.theme.Subtle)...)
	menuWidth := min(welcomeMenuWidth, width)
	menuX := (width - menuWidth) / 2
	menuY := max((height-b.HeightForWidth(width))/2, 0)
	if width >= markWidth+welcomeGap+menuWidth && height >= len(brandMark) {
		left := (width - markWidth - welcomeGap - menuWidth) / 2
		for i, line := range brandMark {
			view.Text(left, menuY+i, strings.ReplaceAll(line, "█", b.glyphs.BarFull.String()), brand)
		}
		if height >= len(brandMark)+2 {
			title.Truncate(markWidth, b.glyphs.Ellipsis).Draw(view, left+max((markWidth-title.Width())/2, 0), menuY+len(brandMark)+1)
		}
		menuX = left + markWidth + welcomeGap
	} else {
		title.Truncate(width, b.glyphs.Ellipsis).Draw(view, max((width-title.Width())/2, 0), menuY)
		menuY += 2
	}
	for i, action := range welcomeActions {
		if menuY+i >= height {
			break
		}
		keys := firstKey(b.keys, action.key)
		if text.Width(keys)+4 >= menuWidth {
			continue
		}
		kit.Split{
			Start: text.Of(action.label, b.theme.Text),
			End:   text.Of(keys, b.theme.Accent),
			Gap:   2, Ellipsis: b.glyphs.Ellipsis,
		}.Draw(view.Sub(grid.Area(menuX, menuY+i, menuWidth, 1)))
	}
}
