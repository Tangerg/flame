package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

const (
	promptPaneMinRows = 4
	promptPaneMaxRows = 9
)

const (
	transcriptPaneKey  = "transcript"
	promptPaneKey      = "prompt"
	shortShellHeight   = 16
	minimalShellHeight = 8
	minimalShellWidth  = 12
)

type shellDensity uint8

const (
	shellDensityNormal shellDensity = iota + 1
	shellDensityShort
	shellDensityMinimal
)

func densityForShell(width, height int) shellDensity {
	switch {
	case height < minimalShellHeight || width < minimalShellWidth:
		return shellDensityMinimal
	case height <= shortShellHeight:
		return shellDensityShort
	default:
		return shellDensityNormal
	}
}

func (d shellDensity) hidesOptionalPanes() bool {
	return d == shellDensityShort || d == shellDensityMinimal
}

func (d shellDensity) usesMinimalPrompt() bool { return d == shellDensityMinimal }

type shellView struct {
	rows        *scene.Group
	pane        *scene.Group
	transcript  *transcriptView
	prompt      *promptView
	hideSidebar bool
}

func (a *app) newShellView(version string) *shellView {
	s := &shellView{transcript: a.transcript, prompt: a.prompt}
	banner := &brandBanner{theme: a.appearance.theme, glyphs: a.appearance.glyphs, version: version, keys: a.keys.application}
	// Modal focus belongs to this pane for the life of the shell. A Runtime
	// refresh can replace its contents while a dialog still has the keyboard.
	s.pane = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Key: "conversation", Focusable: func() bool { return true },
		FocusChanged: func(has bool) { s.transcript.Focus(has) },
		Preview: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			// A repaint can overtake a press that still targets this pane.
			// Focus must follow the same press that opens the reader.
			return scene.EventResult{Focus: ok && mouse.Presses(input.ButtonLeft)}
		},
	}})
	s.transcript.mount(s.pane)
	s.rows = scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Items: []scene.Item{
			{Key: "header", Element: a.headerPanel()},
			{Key: transcriptPaneKey, Element: s.pane.Element()},
			{Key: "activity", Element: a.planPanel()},
			{Key: "queue", Element: a.queuePanel()},
			{Key: "status", Element: a.statusPanel()},
			{Key: promptPaneKey, Element: a.prompt.Element()},
			{Element: a.turnSidebar()},
			{Element: banner.element(a)},
			{Element: a.prompt.historyPanel()},
			{Element: a.completion.panel.Element()},
		},
		Element: scene.ElementConfig{
			Enabled: func() bool { return !a.search.bar.Alive() },
			Preview: a.stack.preview, Handle: func(event scene.Event) scene.EventResult {
				key, ok := event.Input().(input.Key)
				if ok {
					action, _ := s.prompt.focus.ActionFor(key)
					switch action {
					case base.FocusPrev:
						return event.Result(event.FocusPrev())
					case base.FocusNext:
						return event.Result(event.FocusNext())
					}
				}
				return scene.EventResult{}
			},
		},
		Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
			return s.layout(space, items, a.search.bar.Alive())
		},
	})
	return s
}

func (a *app) headerPanel() scene.Element {
	var shown scene.Snapshot[entryOrigin]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(a.header.HeightForWidth),
		Paint: func(frame scene.Frame) {
			turn := a.transcript.pinnedTurn()
			shown.Stage(frame, turn.origin)
			a.header.draw(frame.View, turn)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) || mouse.Pos.Y != 0 {
				return event.Result(false)
			}
			if origin, ok := event.Read(&shown); ok && origin.block != "" {
				a.goToTurn(origin)
				return event.Result(true)
			}
			return event.Result(false)
		},
	})
}

func (a *app) planPanel() scene.Element {
	var shown scene.Snapshot[*sessionContextLease]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(a.activity.HeightForWidth),
		Paint: func(frame scene.Frame) {
			shown.Stage(frame, a.lifecycle.state.context)
			a.activity.Draw(frame.View)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			if session, ok := event.Read(&shown); ok && session.current(a.lifecycle.state.context) {
				a.showPlan()
			}
			return event.Result(true)
		},
	})
}

func (s *shellView) layout(space image.Point, items []scene.Item, finding bool) []image.Rectangle {
	const (
		header = iota
		chat
		plan
		queue
		status
		prompt
		sidebar
		welcome
		history
		completion
	)
	density := densityForShell(space.X, space.Y)
	empty := s.transcript.content.Len() == 0
	wide := !empty && !s.hideSidebar && space.X >= sidebarMinWidth && !density.hidesOptionalPanes()
	// Reserve the editor and some conversation before allocating optional rows.
	const conversationMinRows = 3
	headerRows, queueRows, planRows := 0, 0, 0
	if !density.hidesOptionalPanes() {
		headerRows = items[header].Element.Measure(layout.Down, space.X)
		queueRows = items[queue].Element.Measure(layout.Down, space.X)
		if !wide {
			planRows = items[plan].Element.Measure(layout.Down, space.X)
		}
	}
	budget := space.Y - headerRows - queueRows - 1 - conversationMinRows
	planRows = max(0, min(planRows, budget-promptPaneMinRows))
	editor := layout.Fixed(1)
	if finding {
		editor = layout.Fixed(findBarHeight)
	} else if !density.usesMinimalPrompt() {
		editor = layout.Measured(promptPaneMinRows, min(promptPaneMaxRows, budget-planRows))
	}
	slots := []layout.Slot{
		header: {Size: layout.Fixed(headerRows)}, chat: {Size: layout.Flex(1)},
		plan: {Size: layout.Fixed(planRows)}, queue: {Size: layout.Fixed(queueRows)},
		status: {Size: layout.Fixed(1)}, prompt: {Size: editor, Of: items[prompt].Element},
	}
	areas := make([]image.Rectangle, len(items))
	copy(areas, (layout.Flow{Axis: layout.Down}).Rects(space, slots))
	if wide {
		body := areas[chat]
		split := space.X - min(42, space.X/4)
		areas[chat].Max.X = split
		areas[sidebar] = grid.Area(split, body.Min.Y, space.X-split, body.Dy())
	}
	if finding {
		return areas
	}
	available := image.Rect(0, 0, space.X, areas[prompt].Min.Y)
	areas[completion] = s.prompt.completion.area(available)
	if s.prompt.Element().FocusedWithin() && s.prompt.composer.recall != nil {
		_, total := s.prompt.composer.recall.Position()
		rows := min(available.Dy(), historyPanelRows+2, total+2)
		if rows >= 3 {
			areas[history] = grid.Area(0, available.Max.Y-rows, space.X, rows)
		}
	}
	if empty && areas[completion].Empty() && areas[history].Empty() {
		areas[welcome] = areas[chat]
	}
	return areas
}

func (s *shellView) Element() scene.Element  { return s.rows.Element() }
func (s *shellView) PromptFocused() bool     { return s.prompt.Element().FocusedWithin() }
func (s *shellView) TranscriptFocused() bool { return s.transcript.Focused() }
func (s *shellView) FocusPrompt() error      { return s.prompt.Element().RequestFocusFirst() }
func (s *shellView) FocusTranscript() error  { return s.pane.Element().RequestFocusFirst() }

func (s *shellView) promptIdle() bool {
	// Paging through earlier output can leave the caret in an empty prompt.
	return s.prompt.composer.Controller().Empty() && s.transcript.scroll.FollowingEnd()
}

func (s *shellView) SetTranscript(transcript *transcriptView) error {
	s.transcript.pane = nil
	s.transcript = transcript
	transcript.mount(s.pane)
	if s.TranscriptFocused() && transcript.selectedID() == 0 {
		return s.FocusPrompt()
	}
	return nil
}
