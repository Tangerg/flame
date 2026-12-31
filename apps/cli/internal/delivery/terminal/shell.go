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

// The panes of the shell, in the order in which they paint.
const (
	chatPane = iota
	planPane
	queuePane
	statusPane
	promptPane
	hintsPane
	headerPane
	sidebarPane
	welcomePane
	historyPane
	completionPane
)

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
		theme: a.look.Theme, version: version, keys: a.keys.application,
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
			if ok && (mouse.Action == input.WheelUp || mouse.Action == input.WheelDown) {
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
			chatPane:   {Key: transcriptPaneKey, Element: s.pane.Element()},
			planPane:   {Key: "activity", Element: a.planPanel()},
			queuePane:  {Key: "queue", Element: a.queuePanel()},
			statusPane: {Key: "status", Element: a.statusPanel()},
			promptPane: {Key: promptPaneKey, Element: a.prompt.Element()},
			hintsPane:  {Element: a.hintPanel()},
			// Paint after the transcript so the pinned question reflects this
			// frame's wraps and scroll position, even on the first frame of a refresh.
			headerPane:     {Key: "header", Element: a.headerPanel()},
			sidebarPane:    {Element: a.turnSidebar()},
			welcomePane:    {Element: banner.element(a)},
			historyPane:    {Element: a.prompt.historyPanel()},
			completionPane: {Element: a.completion.panel.Element()},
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
			header := a.header.draw(frame.View, a.transcript.headerTurn, a.transcript.headerColumns, contextLabel(a.session.contextTokens()), a.prompts.review != nil)
			header.session = a.session.context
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
			case !target.session.current(a.session.context):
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
			shown.Stage(frame, a.session.context)
			a.activity.Draw(frame.View)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			current, _ := event.Read(&shown, func(session *sessionContextLease) bool {
				return session.current(a.session.context)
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

// shellClaims is what else wants the editor's place: the search bar takes it, a
// decision covers it with rows of its own, and the queue editor opens there.
type shellClaims struct {
	finding bool
	covered int
	drawer  int
}

// A notice or queue can shrink the editor without a terminal resize. Resolve
// the shell once before painting, while we can still adjust the editor scroll.
func (s *shellView) prepare(space image.Point, claims shellClaims) {
	empty := s.transcript.content.Len() == 0
	wide := !empty && s.sidebar.visible(space)
	bounds := s.bounds(space)
	gaps := gapsForShell(bounds.Size())
	rows := s.measurePanes(bounds.Size(), gaps, wide, claims)
	areas := arrangePanes(bounds, gaps, rows, s.rows.Items())
	if wide {
		reading := areas[chatPane]
		// Additional columns pay for navigation before the text reflows.
		split := reading.Max.X - max(sidebarColumns, reading.Dx()-readingColumns-sidebarGap)
		areas[chatPane].Max.X = split - sidebarGap
		areas[sidebarPane] = image.Rect(split, reading.Min.Y, reading.Max.X, reading.Max.Y)
	}
	// Suggestions can cover the conversation, but the running command and
	// its stop control must stay visible and clickable while browsing.
	available := image.Rect(bounds.Min.X, 0, bounds.Max.X, areas[promptPane].Min.Y)
	if s.prompt.actions().active {
		available.Max.Y = areas[statusPane].Min.Y
	}
	// Let the final state row sit under a short reply. Its position is
	// known only after the transcript wraps in this frame.
	if !empty && rows.queue == 0 && rows.plan == 0 && areas[statusPane].Dy() == 1 && !areas[chatPane].Empty() {
		areas[statusPane].Min.Y = areas[chatPane].Min.Y
	}
	s.areas = areas
	s.transcript.page.Lay(areas[chatPane].Size())
	if claims.finding {
		return
	}
	if p := s.prompt; !p.pasteCollapsed() && (!s.TranscriptFocused() || p.composer.Controller().Empty()) {
		field, _ := p.editorArea(areas[promptPane].Size(), p.interrupts.shortcut())
		prompts := replyPrompts
		if empty {
			prompts = startPrompts
		}
		p.composer.reflowDraft(field.Size(), p.theme.Glyphs, prompts)
	}
	areas[completionPane] = s.prompt.completion.area(available)
	if s.prompt.Element().FocusedWithin() && s.prompt.composer.recall != nil {
		_, total := s.prompt.composer.recall.Position()
		rows := min(available.Dy(), historyPanelRows+2, total+2)
		// A single row would only repeat the prompt already in the editor.
		if rows >= 4 {
			areas[historyPane] = grid.Area(available.Min.X, available.Max.Y-rows, available.Dx(), rows)
		}
	}
	if empty && areas[completionPane].Empty() && areas[historyPane].Empty() {
		areas[welcomePane] = areas[chatPane]
	}
}

// shellGaps is the empty space that a shell of one size can afford.
type shellGaps struct {
	margin int // beside the text
	page   int // around the workbench and between its regions
	text   int // above the conversation and the status
	chat   int // below the conversation
}

// The composer and the text get breathing room first; taller shells also
// frame the workbench and separate its other regions.
func gapsForShell(space image.Point) shellGaps {
	gaps := shellGaps{margin: textMargin(space.X), page: pageMargin(space.Y), text: rowGap(space.Y)}
	if !densityForShell(space.X, space.Y).hidesOptionalPanes() {
		gaps.chat = 1
	}
	return gaps
}

// paneRows is the height of every pane but the conversation, which takes the
// rest. A pane that opens a region counts the gap beside it.
type paneRows struct {
	header, queue, plan, status, hints int
	state                              int // what the status has to say, without its gap
	editor                             layout.Sizing
}

func (s *shellView) measurePanes(space image.Point, gaps shellGaps, wide bool, claims shellClaims) paneRows {
	// Reserve the editor and some conversation before allocating optional rows.
	const conversationMinRows = 3
	items := s.rows.Items()
	measure := func(pane int) int { return items[pane].Element.Measure(layout.Down, space.X-2*gaps.margin) }
	density := densityForShell(space.X, space.Y)
	var rows paneRows
	if !density.hidesOptionalPanes() {
		rows.header = measure(headerPane)
		if claims.drawer == 0 {
			rows.queue = measure(queuePane)
		}
		if !wide {
			rows.plan = measure(planPane)
		}
		// Without room for gaps, a queue would read as part of the conversation.
		if space.Y < tallShellRows {
			rows.queue = min(rows.queue, 1)
		}
	}
	if !claims.finding {
		rows.hints = hintHeight(space.X, space.Y)
	}
	// Optional panels keep their own distance from the status.
	if rows.queue > 0 {
		rows.queue += gaps.page
	}
	if rows.plan > 0 {
		rows.plan += gaps.page
	}
	budget := space.Y - rows.header - rows.queue - rows.hints - gaps.text - 2*gaps.page - gaps.chat - conversationMinRows
	// A live run and a warning each need a row. Keep at least one row
	// of output and one of input in the smallest windows.
	rows.state = measure(statusPane)
	stateRoom := max(min(2, space.Y-2), budget-max(promptPaneMinRows, claims.drawer))
	rows.status = max(1+gaps.text, min(rows.state, stateRoom))
	budget -= rows.status
	covered := claims.covered
	if claims.finding || space.Y-covered < rows.header+gaps.page+gaps.text+gaps.chat+conversationMinRows {
		covered = 0
	}
	if covered > 0 {
		rows.queue, rows.plan, rows.status, rows.hints = 0, 0, 0, 0
	}
	rows.plan = max(0, min(rows.plan, budget-max(promptPaneMinRows, claims.drawer)))
	switch {
	case claims.finding:
		rows.editor = layout.Fixed(findBarHeight)
	case covered > 0:
		rows.editor = layout.Fixed(covered - gaps.page)
	case density.usesMinimalPrompt():
		// Keep the last line of output and the status above a bare editor.
		room := max(1, space.Y-rows.status-1)
		rows.editor = layout.Fixed(min(room, promptPaneMinRows-1, s.prompt.editorRows(space.X)))
	case claims.drawer > 0:
		rows.editor = layout.Fixed(claims.drawer)
	default:
		// A trailing newline can leave a one-row editor looking empty.
		// Spend a hint row on the preceding line before taking space from chat.
		limit := budget - rows.plan
		if limit <= promptPaneMinRows && rows.hints > 0 {
			if want := s.prompt.HeightForWidth(space.X); want > limit {
				rows.hints--
				limit = min(want, promptPaneMinRows+1)
			}
		}
		rows.editor = layout.Measured(1, min(promptPaneMaxRows, limit))
	}
	return rows
}

func arrangePanes(bounds image.Rectangle, gaps shellGaps, rows paneRows, items []scene.Item) []image.Rectangle {
	slots := []layout.Slot{
		chatPane:   {Size: layout.Flex(1)},
		planPane:   {Size: layout.Fixed(rows.plan)},
		queuePane:  {Size: layout.Fixed(rows.queue)},
		statusPane: {Size: layout.Fixed(rows.status)},
		promptPane: {Size: rows.editor, Of: items[promptPane].Element},
		hintsPane:  {Size: layout.Fixed(rows.hints)},
	}
	areas := make([]image.Rectangle, len(items))
	areas[headerPane] = grid.Area(bounds.Min.X, gaps.page, bounds.Dx(), rows.header)
	body := bounds
	body.Min.Y += gaps.page + rows.header
	body.Max.Y -= gaps.page
	for i, area := range (layout.Flow{Axis: layout.Down}).Rects(body.Size(), slots) {
		areas[i] = area.Add(body.Min)
	}
	areas[chatPane].Min.Y += gaps.text
	areas[chatPane].Max.Y -= gaps.chat
	areas[statusPane].Max.Y = min(areas[statusPane].Min.Y+rows.state, areas[statusPane].Max.Y)
	if rows.queue > 0 {
		areas[queuePane].Max.Y -= gaps.page
	}
	if rows.plan > gaps.page {
		areas[planPane].Max.Y -= gaps.page
	}
	if rows.hints > 0 {
		areas[hintsPane].Min.Y = areas[hintsPane].Max.Y - 1
	}
	for _, pane := range []int{planPane, queuePane, statusPane, hintsPane} {
		areas[pane].Min.X += gaps.margin
		areas[pane].Max.X -= gaps.margin
	}
	return areas
}

func (s *shellView) PromptFocused() bool     { return s.prompt.Element().FocusedWithin() }
func (s *shellView) TranscriptFocused() bool { return s.transcript.Focused() }
func (s *shellView) FocusPrompt() error      { return s.prompt.Element().RequestFocusFirst() }
func (s *shellView) FocusTranscript() error  { return s.pane.Element().RequestFocusFirst() }

func (s *shellView) promptIdle() bool {
	// Paging through earlier output can leave the caret in an empty prompt.
	return s.prompt.composer.Controller().Empty() && (s.transcript.scroll.FollowingEnd() || s.transcript.page.Waiting())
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
