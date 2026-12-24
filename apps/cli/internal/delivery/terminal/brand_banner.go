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
	version string
	keys    *keymap.Map
	menu    scene.Snapshot[image.Rectangle]
	hovered keymap.Action
}

const (
	welcomeMenuWidth = 35
	welcomeGap       = 7
)

func (b *brandBanner) HeightForWidth(width int) int {
	if width >= text.Width(brandMark[0])+welcomeGap+welcomeMenuWidth {
		return max(len(brandMark)+2, len(welcomeActions))
	}
	return len(welcomeActions) + 2
}

func (b *brandBanner) element(a *app) scene.Element {
	var banner scene.Element
	banner = scene.NewElement(scene.ElementConfig{
		Paint: b.paint,
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok {
				return event.Result(false)
			}
			action, _ := event.Read(&b.menu, func(area image.Rectangle) keymap.Action {
				if mouse.Action == input.MouseLeave || !mouse.Pos.In(area) {
					return ""
				}
				return welcomeActions[mouse.Pos.Y-area.Min.Y].key
			})
			if b.hovered != action {
				b.hovered = action
				banner.Invalidate()
			}
			if action != "" && mouse.Presses(input.ButtonLeft) && a.transcript.content.Len() == 0 && a.focusPrompt() {
				a.handleSessionAction(action)
				return event.Result(true)
			}
			return event.Result(false)
		},
	})
	return banner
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
			view.Text(left, menuY+i, strings.ReplaceAll(line, "█", b.theme.Glyphs.BarFull.String()), brand)
		}
		title.Truncate(markWidth, b.theme.Glyphs.Ellipsis).Draw(view, left+max((markWidth-title.Width())/2, 0), menuY+len(brandMark)+1)
		menuX = left + markWidth + welcomeGap
		for row := range len(welcomeActions) + 1 {
			view.Text(menuX-4, menuY+row, b.theme.Glyphs.Vertical.String(), b.theme.Divider)
		}
		view.Text(menuX+2, menuY, "Quick actions", b.theme.Heading)
		menuY++
	} else {
		title.Truncate(width, b.theme.Glyphs.Ellipsis).Draw(view, max((width-title.Width())/2, 0), menuY)
		menuY += min(2, max(1, height-len(welcomeActions)))
	}
	if menuWidth <= 8 {
		return
	}
	b.menu.Stage(frame, grid.Area(menuX, menuY, menuWidth, len(welcomeActions)).Intersect(view.Bounds()))
	for i, action := range welcomeActions {
		if menuY+i >= height {
			break
		}
		keys := firstKey(b.keys, action.key)
		if text.Width(keys)+4 >= menuWidth {
			keys = ""
		}
		row := view.Sub(grid.Area(menuX, menuY+i, menuWidth, 1))
		style, keyStyle := b.theme.Text, b.theme.Muted
		if b.hovered == action.key {
			style, keyStyle = style.Merge(b.theme.Selection), keyStyle.Merge(b.theme.Selection)
			row.Fill(row.Bounds(), style)
			row.Text(0, 0, b.theme.Glyphs.Marker, keyStyle)
		}
		kit.Split{
			Start: text.Of(action.label, style),
			End:   text.Of(keys, keyStyle),
			Gap:   2, Ellipsis: b.theme.Glyphs.Ellipsis,
		}.Draw(row.Sub(grid.Area(2, 0, menuWidth-2, 1)))
	}
}
