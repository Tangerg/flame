package terminal

import (
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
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

type welcomeAction struct {
	key          keymap.Action
	label, short string
	setup        bool
}

type welcomeMenu struct {
	area    image.Rectangle
	actions []welcomeAction
}

type brandBanner struct {
	theme   kit.Theme
	version string
	keys    *keymap.Map
	// noModel reports that the current model cannot answer yet, and
	// noProvider that no other one can either.
	noModel, noProvider func() bool
	menu                scene.Snapshot[welcomeMenu]
	hovered             keymap.Action
}

// The catalog can arrive after the first frame. Keep every action on its row.
func (b *brandBanner) actions(idle, wide bool) []welcomeAction {
	model := welcomeAction{key: chooseModel, label: "Choose a model", short: "Model", setup: b.noModel()}
	if model.setup && b.noProvider() {
		model.label, model.short = connectLabel, "Connect"
	}
	if !idle {
		if model.setup {
			return []welcomeAction{model}
		}
		return nil
	}
	items := []welcomeAction{
		model,
		{key: showSessions, label: "Resume a session", short: "Resume"},
		{key: showDashboard, label: "Agent dashboard", short: "Agents"},
		{key: commandPalette, label: "Find a command", short: "Commands"},
	}
	if !wide {
		return items
	}
	return append(items,
		welcomeAction{key: promptHistory, label: "Search prompts", short: "History"},
		welcomeAction{key: toggleMultiline, label: "Toggle multiline", short: "Multiline"})
}

const (
	welcomeMenuWidth = 35
	welcomeGap       = 7
	connectLabel     = "Connect a provider"
)

func (b *brandBanner) element(a *app) scene.Element {
	var banner scene.Element
	banner = scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) { b.paint(frame, a.composer.Controller().Empty()) },
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok {
				return event.Result(false)
			}
			action, _ := event.Read(&b.menu, func(menu welcomeMenu) keymap.Action {
				if mouse.Action == input.MouseLeave || !mouse.Pos.In(menu.area) {
					return ""
				}
				return menu.actions[mouse.Pos.Y-menu.area.Min.Y].key
			})
			if b.hovered != action {
				b.hovered = action
				banner.Invalidate()
			}
			if action != "" && mouse.Presses(input.ButtonLeft) && a.transcript.content.Len() == 0 &&
				(a.composer.Controller().Empty() || b.noModel() && action == chooseModel) && a.focusPrompt() {
				a.handleSessionAction(action)
				return event.Result(true)
			}
			return event.Result(false)
		},
	})
	return banner
}

func (b *brandBanner) title(width int) text.Line {
	name := "Flame CLI"
	if text.Width(name) > width {
		name = "Flame"
	}
	title := text.Of(name, b.theme.Heading)
	if text.Width(name+"  "+b.version) <= width {
		title = append(title, text.Of("  "+b.version, b.theme.Subtle)...)
	}
	return title
}

func (b *brandBanner) paint(frame scene.Frame, idle bool) {
	menu := b.menu.Stage(frame, welcomeMenu{})
	view := frame.View
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	markWidth := text.Width(brandMark[0])
	wide := idle && width >= markWidth+welcomeGap+welcomeMenuWidth && height >= len(brandMark)+2
	actions := b.actions(idle, wide)
	if len(actions) == 0 {
		return
	}
	menuWidth := min(welcomeMenuWidth, width)
	menuX := (width - menuWidth) / 2
	inset := 2
	if menuWidth < welcomeMenuWidth {
		inset = 1
	}
	space := menuWidth - inset
	if slices.ContainsFunc(actions, func(item welcomeAction) bool { return text.Width(item.short) > space }) {
		title := b.title(width)
		title.Draw(view, max((width-title.Width())/2, 0), height/2)
		return
	}
	var menuY int
	if wide {
		brand := grid.Style{FG: b.theme.Accent.FG, Attr: grid.Bold}
		title := b.title(markWidth)
		menuY = (height - len(brandMark) - 2) / 2
		left := (width - markWidth - welcomeGap - menuWidth) / 2
		for i, line := range brandMark {
			brand.FG = b.theme.Accent.FG.Blend(b.theme.Warning.FG, 0.6*float64(i)/float64(len(brandMark)-1))
			view.Text(left, menuY+i, strings.ReplaceAll(line, "█", b.theme.Glyphs.BarFull.String()), brand)
		}
		title.Draw(view, left+max((markWidth-title.Width())/2, 0), menuY+len(brandMark)+1)
		menuX = left + markWidth + welcomeGap
		for row := range len(actions) + 1 {
			view.Text(menuX-4, menuY+row, b.theme.Glyphs.Vertical.String(), b.theme.Divider)
		}
		view.Text(menuX+inset, menuY, "Quick actions", b.theme.Heading)
		menuY++
	} else if height >= len(actions)+2 {
		title := b.title(width)
		menuY = (height - len(actions) - 2) / 2
		title.Draw(view, (width-title.Width())/2, menuY)
		menuY += 2
	}
	actions = actions[:min(len(actions), height-menuY)]
	menu.Set(welcomeMenu{grid.Area(menuX, menuY, menuWidth, len(actions)), actions})
	short := slices.ContainsFunc(actions, func(item welcomeAction) bool {
		label := item.label
		if item.key == chooseModel {
			label = connectLabel
		}
		return text.Width(label)+inset+text.Width(control.FirstKey(b.keys, item.key)) > space
	})
	for i, action := range actions {
		label, keys := action.label, control.FirstKey(b.keys, action.key)
		if short {
			label = action.short
		}
		if text.Width(label)+inset+text.Width(keys) > space {
			keys = ""
		}
		row := view.Sub(grid.Area(menuX, menuY+i, menuWidth, 1))
		style, keyStyle := b.theme.Text, b.theme.Muted
		if action.setup {
			style = b.theme.Warning
		}
		if b.hovered == action.key {
			style, keyStyle = style.Merge(b.theme.Selection), keyStyle.Merge(b.theme.Selection)
			row.Fill(row.Bounds(), style)
			row.Text(0, 0, b.theme.Glyphs.Marker, keyStyle)
		}
		kit.Split{
			Start: text.Of(label, style),
			End:   text.Of(keys, keyStyle),
			Gap:   inset, Ellipsis: b.theme.Glyphs.Ellipsis,
		}.Draw(row.Sub(grid.Area(inset, 0, space, 1)))
	}
}
