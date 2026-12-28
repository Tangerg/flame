package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

const (
	promptPaneMinRows   = 3
	promptPaneMaxRows   = composerMaxRows + 2
	compactShellColumns = 80
	wideShellColumns    = 160
	spacedShellRows     = 24
	tallShellRows       = 30
	shellGutters        = 4
	sidebarGap          = 2
	readingColumns      = 120
	sidebarColumns      = 30
	sidebarMinWidth     = 120
	autoSidebarWidth    = shellGutters + readingColumns + sidebarGap + sidebarColumns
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
	scene.Element
	rows       *scene.Group
	pane       *scene.Group
	transcript *transcriptView
	prompt     *promptView
	sidebar    sidebarMode
	areas      []image.Rectangle
}

type sidebarMode uint8

const (
	sidebarAuto sidebarMode = iota
	sidebarShown
	sidebarHidden
)

func (m sidebarMode) visible(space image.Point) bool {
	if densityForShell(space.X, space.Y).hidesOptionalPanes() {
		return false
	}
	return m == sidebarShown && space.X >= sidebarMinWidth || m == sidebarAuto && space.X >= autoSidebarWidth
}

func (a *app) newShellView(version string) *shellView {
	s := &shellView{transcript: a.transcript, prompt: a.prompt}
	banner := &brandBanner{
		theme: a.appearance.theme, version: version, keys: a.keys.application,
		noModel:    func() bool { return a.missingProvider() != "" },
		noProvider: func() bool { return !a.catalog.Connected() },
	}
	// Modal focus belongs to this pane for the life of the shell. A Runtime
	// refresh can replace its contents while a dialog still has the keyboard.
	s.pane = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Key: "conversation", Focusable: func() bool { return true },
		FocusChanged: func(has bool) { s.transcript.Focus(has) },
		Preview: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if ok && mouse.Action == input.WheelUp {
				return s.transcript.wheel(event)
			}
			// A repaint can overtake a press that still targets this pane.
			// Focus must follow the same press that opens the reader.
			return scene.EventResult{Focus: ok && mouse.Presses(input.ButtonLeft)}
		},
	}})
	s.transcript.mount(s.pane)
	s.rows = scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Items: []scene.Item{
			{Key: transcriptPaneKey, Element: s.pane.Element()},
			{Key: "activity", Element: a.planPanel()},
			{Key: "queue", Element: a.queuePanel()},
			{Key: "status", Element: a.statusPanel()},
			{Key: promptPaneKey, Element: a.prompt.Element()},
			{Element: a.hintPanel()},
			// Paint after the transcript so the pinned question reflects this
			// frame's wraps and scroll position, even on the first frame of a refresh.
			{Key: "header", Element: a.headerPanel()},
			{Element: a.turnSidebar()},
			{Element: banner.element(a)},
			{Element: a.prompt.historyPanel()},
			{Element: a.completion.panel.Element()},
		},
		Element: scene.ElementConfig{
			Enabled: func() bool { return !a.search.bar.Alive() },
			Preview: a.handlePaste,
			Handle:  func(event scene.Event) scene.EventResult { return s.transcript.wheel(event) },
		},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle { return s.areas },
	})
	s.Element = base.NewShortcuts(base.ShortcutsConfig{Content: s.rows.Element(), Keys: a.prompt.focus}).Element()
	return s
}

func (a *app) statusPanel() scene.Element {
	return scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: a.statusRow()}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			area := image.Rectangle{Max: space.Point}
			if chat, ok := space.Area(a.transcript.pane.Element()); ok && chat.Overlaps(area) {
				area.Min.Y = space.Y - 1
				if y := chat.Max.Y + a.transcript.endOffset + 1; y < area.Min.Y && a.completionFollowsReply() {
					area = grid.Area(0, y, min(chat.Max.X, space.X), 1)
				}
			}
			return []image.Rectangle{area}
		},
	}).Element()
}

func (a *app) hintPanel() scene.Element {
	var hints scene.Snapshot[promptHints]
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			hints.Stage(frame, a.prompt.drawHints(frame.View))
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			type hintTarget struct {
				action keymap.Action
				guide  bool
				entry  *transcriptEntry
			}
			target, _ := event.Read(&hints, func(shown promptHints) hintTarget {
				action := controlAt(shown.controls, mouse.Pos)
				if action == shown.guide {
					return hintTarget{action: action, guide: true}
				}
				return hintTarget{action: action, entry: shown.entry}
			})
			switch t := a.transcript; {
			case target.action == "":
				return event.Result(false)
			case target.entry == nil && a.shell.PromptFocused() && a.composer.editSelection(target.action):
				return event.Result(true)
			case target.guide:
				a.handleSessionAction(target.action)
			case t.Focused() && target.entry == t.entries[t.selectedID()]:
				a.handleTranscriptAction(target.action)
			}
			return event.Result(true)
		},
	})
}

func (a *app) headerPanel() scene.Element {
	var shown scene.Snapshot[headerFrame]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(a.header.HeightForWidth),
		Paint: func(frame scene.Frame) {
			header := a.header.draw(frame.View, a.transcript.headerTurn, a.transcript.headerColumns, contextLabel(a.lifecycle.state.contextTokens()), a.prompts.review != nil)
			header.session = a.lifecycle.state.context
			shown.Stage(frame, header)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			type headerTarget struct {
				session          *sessionContextLease
				changes, context bool
				origin           entryOrigin
			}
			target, _ := event.Read(&shown, func(header headerFrame) headerTarget {
				target := headerTarget{session: header.session, changes: mouse.Pos.In(header.changes), context: mouse.Pos.In(header.context)}
				if mouse.Pos.In(header.pin) {
					target.origin = header.origin
				}
				return target
			})
			switch {
			case !target.session.current(a.lifecycle.state.context):
				return event.Result(true)
			case target.changes:
				a.showWorkspaceChanges()
				return event.Result(true)
			case target.context:
				a.runCommand("usage", "", func() {})
				return event.Result(true)
			case target.origin.block != "":
				a.goToTurn(target.origin)
				return event.Result(true)
			}
			return event.Result(false)
		},
	})
}

func (a *app) planPanel() scene.Element {
	var shown scene.Snapshot[*sessionContextLease]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(a.activity.panelRows),
		Paint: func(frame scene.Frame) {
			shown.Stage(frame, a.lifecycle.state.context)
			a.activity.Draw(frame.View)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			current, _ := event.Read(&shown, func(session *sessionContextLease) bool {
				return session.current(a.lifecycle.state.context)
			})
			if current {
				a.showPlan()
			}
			return event.Result(true)
		},
	})
}

// pageColumn centers up to columns of the terminal between its gutters.
func pageColumn(space image.Point, columns int) image.Rectangle {
	gutters := min(shellGutters, max(0, space.X-compactShellColumns))
	width := min(space.X-gutters, columns)
	return grid.Area((space.X-width)/2, 0, width, space.Y)
}

// pageMargin frames the page once its text has rows to spare.
func pageMargin(rows int) int {
	if rows < tallShellRows {
		return 0
	}
	return 1
}

// rowGap sets the conversation and the composer apart from the rows around
// them.
func rowGap(rows int) int {
	if rows < spacedShellRows {
		return 0
	}
	return 1
}

// hintHeight is what the key hints take below the composer.
func hintHeight(width, height int) int {
	switch densityForShell(width, height) {
	case shellDensityMinimal:
		return 0
	case shellDensityShort:
		return 1
	default:
		return 2
	}
}

// belowComposer is what the terminal keeps under the composer's frame.
func belowComposer(space image.Point) int {
	rows := hintHeight(space.X, space.Y)
	if rows > 0 {
		rows += pageMargin(space.Y)
	}
	return rows
}

// inComposerPlace returns a frame of so many rows that ends where the
// composer's does, and the row of its keys.
func inComposerPlace(space image.Point, width, rows int) (frame, keys image.Rectangle) {
	below := belowComposer(space)
	frame = layout.Placement{Anchor: layout.Bottom, Width: width, Height: rows}.In(image.Pt(space.X, space.Y-below))
	if below > 0 {
		margin := textMargin(width)
		keys = grid.Area(frame.Min.X+margin, space.Y-pageMargin(space.Y)-1, width-2*margin, 1)
	}
	return frame, keys
}

// Constrain the whole workbench so the editor, search and reading column share
// their margins.
func (s *shellView) bounds(space image.Point) image.Rectangle {
	columns := wideShellColumns
	if s.sidebar == sidebarAuto && !s.sidebar.visible(space) {
		columns = readingColumns
	}
	return pageColumn(space, columns)
}

// A notice or queue can shrink the editor without a terminal resize. Resolve
// the shell once before painting, while we can still adjust the editor scroll.
func (s *shellView) prepare(space image.Point, finding bool, covered, drawer int) {
	const (
		chat = iota
		plan
		queue
		status
		prompt
		hints
		header
		sidebar
		welcome
		history
		completion
	)
	items := s.rows.Items()
	density := densityForShell(space.X, space.Y)
	empty := s.transcript.content.Len() == 0
	wide := !empty && s.sidebar.visible(space)
	bounds := s.bounds(space)
	space = bounds.Size()
	// Reserve the editor and some conversation before allocating optional rows.
	const conversationMinRows = 3
	margin := textMargin(space.X)
	inner := space.X - 2*margin
	headerRows, queueRows, planRows := 0, 0, 0
	if !density.hidesOptionalPanes() {
		headerRows = items[header].Element.Measure(layout.Down, inner)
		if drawer == 0 {
			queueRows = items[queue].Element.Measure(layout.Down, inner)
		}
		if !wide {
			planRows = items[plan].Element.Measure(layout.Down, inner)
		}
		// Without room for gaps, a list would read as part of the conversation.
		if space.Y < tallShellRows {
			queueRows, planRows = min(queueRows, 1), min(planRows, 1)
		}
	}
	// The composer and the text get breathing room first; taller shells also
	// frame the workbench and separate its other regions.
	textGap, gap, chatGap := rowGap(space.Y), pageMargin(space.Y), 0
	if !density.hidesOptionalPanes() {
		chatGap = 1
	}
	hintRows := hintHeight(space.X, space.Y)
	if finding {
		hintRows = 0
	}
	// Optional panels keep their own distance from the status.
	if queueRows > 0 {
		queueRows += gap
	}
	if planRows > 0 {
		planRows += gap
	}
	budget := space.Y - headerRows - queueRows - hintRows - textGap - 2*gap - chatGap - conversationMinRows
	// A live run and a warning each need a row. Keep at least one row
	// of output and one of input in the smallest windows.
	stateRows := items[status].Element.Measure(layout.Down, inner)
	stateRoom := max(min(2, space.Y-2), budget-max(promptPaneMinRows, drawer))
	statusRows := max(1+textGap, min(stateRows, stateRoom))
	budget -= statusRows
	if finding || space.Y-covered < headerRows+gap+textGap+chatGap+conversationMinRows {
		covered = 0
	}
	if covered > 0 {
		queueRows, planRows, statusRows, hintRows = 0, 0, 0, 0
	}
	planRows = max(0, min(planRows, budget-max(promptPaneMinRows, drawer)))
	var editor layout.Sizing
	switch {
	case finding:
		editor = layout.Fixed(findBarHeight)
	case covered > 0:
		editor = layout.Fixed(covered - gap)
	case density.usesMinimalPrompt():
		// Keep the last line of output and the status above a bare editor.
		room := max(1, space.Y-statusRows-1)
		editor = layout.Fixed(min(room, promptPaneMinRows-1, s.prompt.editorRows(space.X)))
	case drawer > 0:
		editor = layout.Fixed(drawer)
	default:
		// A trailing newline can leave a one-row editor looking empty.
		// Spend a hint row on the preceding line before taking space from chat.
		limit := budget - planRows
		if limit <= promptPaneMinRows && hintRows > 0 {
			if want := s.prompt.HeightForWidth(space.X); want > limit {
				hintRows--
				limit = min(want, promptPaneMinRows+1)
			}
		}
		editor = layout.Measured(1, min(promptPaneMaxRows, limit))
	}
	slots := []layout.Slot{
		chat: {Size: layout.Flex(1)},
		plan: {Size: layout.Fixed(planRows)}, queue: {Size: layout.Fixed(queueRows)},
		status: {Size: layout.Fixed(statusRows)}, prompt: {Size: editor, Of: items[prompt].Element},
		hints: {Size: layout.Fixed(hintRows)},
	}
	areas := make([]image.Rectangle, len(items))
	areas[header] = grid.Area(bounds.Min.X, gap, space.X, headerRows)
	body := bounds
	body.Min.Y += gap + headerRows
	body.Max.Y -= gap
	for i, area := range (layout.Flow{Axis: layout.Down}).Rects(body.Size(), slots) {
		areas[i] = area.Add(body.Min)
	}
	areas[chat].Min.Y += textGap
	areas[chat].Max.Y -= chatGap
	areas[status].Max.Y = min(areas[status].Min.Y+stateRows, areas[status].Max.Y)
	if queueRows > 0 {
		areas[queue].Max.Y -= gap
	}
	if planRows > gap {
		areas[plan].Max.Y -= gap
	}
	if hintRows > 0 {
		areas[hints].Min.Y = areas[hints].Max.Y - 1
	}
	if wide {
		body := areas[chat]
		// Additional columns pay for navigation before the text reflows.
		split := body.Max.X - max(sidebarColumns, body.Dx()-readingColumns-sidebarGap)
		areas[chat].Max.X = split - sidebarGap
		areas[sidebar] = image.Rect(split, body.Min.Y, body.Max.X, body.Max.Y)
	}
	for _, i := range []int{plan, queue, status, hints} {
		areas[i].Min.X += margin
		areas[i].Max.X -= margin
	}
	// Suggestions can cover the conversation, but the running command and
	// its stop control must stay visible and clickable while browsing.
	available := image.Rect(bounds.Min.X, 0, bounds.Max.X, areas[prompt].Min.Y)
	if s.prompt.actions().active {
		available.Max.Y = areas[status].Min.Y
	}
	// Let the final state row sit under a short reply. Its position is
	// known only after the transcript wraps in this frame.
	if !empty && queueRows == 0 && planRows == 0 && areas[status].Dy() == 1 && !areas[chat].Empty() {
		areas[status].Min.Y = areas[chat].Min.Y
	}
	s.areas = areas
	if finding {
		return
	}
	if p := s.prompt; !p.pasteCollapsed() && (!s.TranscriptFocused() || p.composer.Controller().Empty()) {
		field, _ := p.editorArea(areas[prompt].Size(), p.interrupts.shortcut())
		prompts := replyPrompts
		if empty {
			prompts = startPrompts
		}
		p.composer.reflowDraft(field.Size(), p.theme.Glyphs, prompts)
	}
	areas[completion] = s.prompt.completion.area(available)
	if s.prompt.Element().FocusedWithin() && s.prompt.composer.recall != nil {
		_, total := s.prompt.composer.recall.Position()
		rows := min(available.Dy(), historyPanelRows+2, total+2)
		// A single row would only repeat the prompt already in the editor.
		if rows >= 4 {
			areas[history] = grid.Area(available.Min.X, available.Max.Y-rows, space.X, rows)
		}
	}
	if empty && areas[completion].Empty() && areas[history].Empty() {
		areas[welcome] = areas[chat]
	}
}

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
