package terminal

import (
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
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
	{showDashboard, "Agent dashboard"},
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
	menu    scene.Snapshot[image.Rectangle]
}

const (
	welcomeMenuWidth = 33
	welcomeGap       = 7
)

func (b *brandBanner) HeightForWidth(width int) int {
	if width >= text.Width(brandMark[0])+welcomeGap+welcomeMenuWidth {
		return max(len(brandMark)+2, len(welcomeActions))
	}
	return len(welcomeActions) + 2
}

func (b *brandBanner) element(a *app) scene.Element {
	return scene.NewElement(scene.ElementConfig{
		Paint: b.paint,
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			area, shown := event.Read(&b.menu)
			if shown && mouse.Pos.In(area) && a.transcript.content.Len() == 0 && a.focusPrompt() {
				a.handleSessionAction(welcomeActions[mouse.Pos.Y-area.Min.Y].key)
			}
			return event.Result(true)
		},
	})
}

func (b *brandBanner) paint(frame scene.Frame) {
	view := frame.View
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	brand := grid.Style{FG: b.theme.Accent.FG, Attr: grid.Bold}
	markWidth := text.Width(brandMark[0])
	title := append(text.Of("Flame CLI", b.theme.Heading), text.Of("  "+b.version, b.theme.Subtle)...)
	menuWidth := min(welcomeMenuWidth, width)
	menuX := (width - menuWidth) / 2
	menuY := max((height-b.HeightForWidth(width))/2, 0)
	if width >= markWidth+welcomeGap+menuWidth && height >= len(brandMark)+2 {
		left := (width - markWidth - welcomeGap - menuWidth) / 2
		for i, line := range brandMark {
			brand.FG = b.theme.Accent.FG.Blend(b.theme.Warning.FG, 0.6*float64(i)/float64(len(brandMark)-1))
			view.Text(left, menuY+i, strings.ReplaceAll(line, "█", b.glyphs.BarFull.String()), brand)
		}
		title.Truncate(markWidth, b.glyphs.Ellipsis).Draw(view, left+max((markWidth-title.Width())/2, 0), menuY+len(brandMark)+1)
		menuX = left + markWidth + welcomeGap
	} else {
		title.Truncate(width, b.glyphs.Ellipsis).Draw(view, max((width-title.Width())/2, 0), menuY)
		menuY += 2
	}
	if menuWidth <= 8 {
		return
	}
	b.menu.Stage(frame, grid.Area(menuX, menuY, menuWidth, len(welcomeActions)))
	for i, action := range welcomeActions {
		if menuY+i >= height {
			break
		}
		keys := firstKey(b.keys, action.key)
		if text.Width(keys)+4 >= menuWidth {
			keys = ""
		}
		kit.Split{
			Start: text.Of(action.label, b.theme.Text),
			End:   text.Of(keys, b.theme.Accent),
			Gap:   2, Ellipsis: b.glyphs.Ellipsis,
		}.Draw(view.Sub(grid.Area(menuX, menuY+i, menuWidth, 1)))
	}
}
