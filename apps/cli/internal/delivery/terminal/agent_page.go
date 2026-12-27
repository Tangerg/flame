package terminal

import (
	"fmt"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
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
	dashboardTitle    = "Agent Dashboard"
	dashboardCountGap = 3
	// dashboardMinRows are what the list keeps beside the rows around it.
	dashboardMinRows = 3
	// splitDashboardColumns are enough for the list and the preview side by side.
	splitDashboardColumns = 84
	stackedPreviewRows    = 10

	toggleAgentGuide keymap.Action = "toggle-agent-guide"
)

// The dashboard is a page like the conversation: its composer and keys stand
// where the conversation has its own.
func (s *sessionCenterPane) page() scene.Element {
	d := s.dashboard
	paint := func(draw func(grid.View)) scene.Item {
		return scene.Item{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { draw(frame.View) }})}
	}
	s.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{
			paint(s.drawDashboardHeader), {Element: s.picker.Element()}, paint(s.drawAgent), paint(d.drawNotice), {Element: s.agentInput()},
			{Element: newKeyHintRow(s.theme, s.dashboardHints, s.dashboardGuideHint, s.clickHint)}, {Element: d.completion.panel.Element()},
		},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle { return d.areas },
		Element: scene.ElementConfig{
			Paint:    func(frame scene.Frame) { frame.Fill(frame.Bounds(), grid.Style{}) },
			Shortcut: onKey(s.handleKey),
			Preview: func(event scene.Event) scene.EventResult {
				if key, ok := event.Input().(input.Key); ok && key.Down() && d.said.read() {
					d.said = notice{}
				}
				return event.Result(false)
			},
		},
	})
	return s.group.Element()
}

func (s *sessionCenterPane) prepareDashboard(space image.Point) {
	d := s.dashboard
	margin, gap := textMargin(space.X), rowGap(space.Y)
	page := pageColumn(space, wideShellColumns)
	page.Min.Y, page.Max.Y = pageMargin(space.Y), space.Y-pageMargin(space.Y)
	row := func(y, rows int) image.Rectangle {
		return image.Rect(page.Min.X+margin, y, page.Max.X-margin, y+max(rows, 0))
	}
	hintRows := hintHeight(space.X, space.Y)
	overhead, width := s.inputBox().Overhead(), page.Dx()
	inputRows := overhead.Y + d.editor.HeightForWidth(max(0, width-overhead.X))
	headerRows, noticeRows := 1+gap, d.noticeText().HeightForWidth(row(0, 1).Dx())
	if page.Dy() < headerRows+dashboardMinRows+noticeRows+inputRows+hintRows {
		headerRows = 0
	}
	room := page.Dy() - headerRows - hintRows
	// Keep the recipient above the draft even when a warning takes the
	// space of the list. Tab brings the list back.
	inputMin := overhead.Y + 1
	if inputRows > inputMin && room > inputMin+1 {
		inputMin++
	}
	noticeRows = min(noticeRows, max(0, room-inputMin))
	room -= noticeRows
	if !d.editor.Element().FocusedWithin() || room >= dashboardMinRows+inputMin {
		room -= dashboardMinRows
	}
	inputRows = min(inputRows, max(1, room))
	inputTop := page.Max.Y - hintRows - inputRows
	body := row(page.Min.Y+headerRows, inputTop-noticeRows-page.Min.Y-headerRows)
	list, preview := body, body
	switch {
	case body.Dx() >= splitDashboardColumns:
		list.Max.X = body.Min.X + body.Dx()*9/20
		preview.Min.X = list.Max.X + controlGap
	case d.help:
		list.Max.Y = min(body.Min.Y+1, body.Max.Y)
		preview.Min.Y = min(list.Max.Y+gap, body.Max.Y)
	case body.Dy() < dashboardMinRows+2:
		// The title alone would only repeat the selected row.
		preview = image.Rectangle{}
	default:
		preview.Min.Y = body.Max.Y - min(stackedPreviewRows, body.Dy()/2)
		list.Max.Y = max(preview.Min.Y-gap, body.Min.Y)
	}
	input := image.Rect(page.Min.X, inputTop, page.Max.X, inputTop+inputRows)
	prompts := replyPrompts
	switch {
	case d.target.workspace != "":
		prompts = startPrompts
	case d.target == (agentTarget{}):
		prompts = []string{"Select an agent to reply", "Select an agent", "No agent"}
	}
	d.editor.reflowDraft(s.agentEditorArea(input.Size()).Size(), d.theme.Glyphs, prompts)
	d.areas = []image.Rectangle{
		row(page.Min.Y, min(headerRows, 1)), list, preview, row(inputTop-noticeRows, noticeRows),
		input, row(page.Max.Y-1, min(hintRows, 1)),
		d.completion.area(image.Rect(page.Min.X, page.Min.Y+headerRows, page.Max.X, inputTop)),
	}
}

func (s *sessionCenterPane) drawDashboardHeader(view grid.View) {
	x := view.Text(0, 0, dashboardTitle, s.theme.Strong) + controlGap
	counts := make(map[protocol.SessionStatus]int)
	for _, session := range s.listed() {
		counts[s.standing(session)]++
	}
	for _, state := range []struct {
		status protocol.SessionStatus
		style  grid.Style
	}{
		{protocol.SessionStatusWaiting, s.theme.Warning},
		{protocol.SessionStatusRunning, s.theme.Accent},
		{protocol.SessionStatusStopping, s.theme.Warning},
		{protocol.SessionStatusRecovering, s.theme.Warning},
		{protocol.SessionStatusIdle, s.theme.Muted},
	} {
		if n := counts[state.status]; n != 0 {
			x += view.Text(x, 0, fmt.Sprintf("%d %s", n, state.status), state.style) + dashboardCountGap
		}
	}
	width, _ := view.Size()
	place := "Dispatch in " + workspaceName(s.dashboard.workspace)
	if left := width - text.Width(place); left >= x {
		view.Text(left, 0, place, s.theme.Subtle)
	}
}

func (d *agentDashboard) noticeText() markedText {
	return d.said.current().paragraph(d.theme, "", d.theme.Text)
}

func (d *agentDashboard) drawNotice(view grid.View) {
	drawNotice(view, d.noticeText())
}

// drawAgent shows the current agent, or the keys of the dashboard in its place.
func (s *sessionCenterPane) drawAgent(view grid.View) {
	if s.dashboard.help {
		s.drawDashboardGuide(view)
		return
	}
	session, ok := s.picker.List().Current()
	if !ok || session.ID == "" {
		return
	}
	width, height := view.Size()
	gap := kit.Gap(0)
	if height > stackedPreviewRows {
		gap = 1
	}
	rows := kit.Stack{
		s.previewLine(s.title(session), s.theme.Strong),
		s.previewLine(fitWorkspace(session.Workspace, width, s.theme.Glyphs.Ellipsis), s.theme.Subtle),
	}
	if facts := s.facts(session); facts != "" {
		rows = append(rows, s.previewLine(facts, s.theme.Subtle))
	}
	if activity := s.activity(gap); len(activity) > 0 {
		rows = append(append(rows, gap), activity...)
	}
	rows.Draw(view)
}

func (s *sessionCenterPane) inputBox() kit.Box {
	return kit.Box{Theme: quietFrame(s.theme), Frame: kit.Frame{Padding: layout.Symmetric(0, 1), FooterAlign: layout.End}}
}

func (s *sessionCenterPane) agentEditorArea(space image.Point) image.Rectangle {
	box := s.inputBox()
	if space.Y <= box.Overhead().Y {
		return image.Rectangle{Max: space}
	}
	return box.InnerRect(space)
}

func (s *sessionCenterPane) agentInput() scene.Element {
	d := s.dashboard
	d.editor.Controller().Element().SetPaint(func(frame scene.Frame) {
		d.editor.drawDraft(frame)
		d.completion.drawUsage(frame)
	})
	group := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: d.editor.Element()}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			return []image.Rectangle{s.agentEditorArea(space.Point)}
		},
		Element: scene.ElementConfig{Paint: func(frame scene.Frame) {
			box := s.inputBox()
			if _, height := frame.Size(); height <= box.Overhead().Y {
				return
			}
			box.Theme.Surface = grid.Style{}
			if d.editor.Element().FocusedWithin() {
				box.Theme.Border = box.Theme.Accent
			}
			width := frame.Bounds().Dx() - box.Overhead().X - 2
			title, model := s.inputTitle(width)
			files := attachmentCount(len(d.editor.Controller().Elements()), width)
			if files != "" {
				width -= text.Width(files + statusLabelGap)
			}
			box.Title, box.Footer = title, joinStatusLabels(files, model.fit(width))
			for _, label := range []*string{&box.Title, &box.Footer} {
				if *label != "" {
					*label = " " + *label + " "
				}
			}
			box.Draw(frame.View)
		}},
	})
	return group.Element()
}

// inputTitle says who gets the draft, and the footer who answers it.
func (s *sessionCenterPane) inputTitle(width int) (title string, footer modelCaption) {
	d := s.dashboard
	if d.target.workspace != "" {
		lead := "New agent in "
		if width < text.Width(lead)+text.Width(workspaceName(d.target.workspace))+2 {
			lead = "New in "
		}
		path := text.Of(statusLineText(d.target.workspace), d.theme.Strong)
		return lead + pathEnd(path, width-text.Width(lead), d.theme.Glyphs.Ellipsis).String(), d.model
	}
	session, ok := s.picker.List().Current()
	if !ok || session.ID == "" {
		return "", footer
	}
	footer.full = session.DefaultModel().Model
	switch session.Activity {
	case protocol.SessionStatusWaiting:
		return "Waiting for you", footer
	case protocol.SessionStatusRunning:
		return "Queue a reply to " + d.title(session), footer
	default:
		return "Reply to " + d.title(session), footer
	}
}

func (s *sessionCenterPane) clickHint(action keymap.Action) {
	switch action {
	case toggleAgentGuide:
		s.toggleGuide()
	case base.Activate:
		s.picker.activate(action)
	default:
		s.handleDashboardAction(action)
	}
}

func (s *sessionCenterPane) toggleGuide() {
	s.dashboard.help = !s.dashboard.help
	s.group.Element().Invalidate()
}

func (s *sessionCenterPane) dashboardGuideHint() keyHint {
	switch {
	case s.dashboard.editor.popup.Pending():
		return findingFiles
	case s.dashboard.editor.Element().FocusedWithin():
		return keyHint{}
	case s.dashboard.help:
		return keyHint{key: "?", label: "hide shortcuts", action: toggleAgentGuide}
	default:
		return keyHint{key: "?", label: "shortcuts", action: toggleAgentGuide}
	}
}

func (s *sessionCenterPane) dashboardHints() []keyHint {
	d := s.dashboard
	var hints []keyHint
	hint := func(action keymap.Action, label string) {
		hints = append(hints, keyHint{key: firstKey(d.keys, action), label: label, action: action})
	}
	if d.editor.Element().FocusedWithin() {
		token, open := d.editor.popup.Token()
		switch {
		case d.editor.popup.Pending():
			hint(agentBack, "dismiss")
		case !open:
			if name, argument, command := d.editor.slashCommand(); command {
				if d.commands.acceptsArguments(name, argument) {
					hint(sendPrompt, "run")
				}
			} else if !d.editor.Controller().Empty() {
				hint(sendPrompt, "send")
				hint(agentOpenAfterSend, "send and open")
			} else if d.target.workspace == "" {
				hint(sendPrompt, "open")
			}
			hint(agentSwitch, "list")
			if s.canChooseWorktree() {
				hint(agentWorktree, "worktree")
			}
			hint(agentBack, "back")
		default:
			hints = d.completion.hints()
			if token.Trigger.Prefix == fileCompletionPrefix {
				hint(agentAttach, "attach local file")
			}
			hint(agentBack, "dismiss")
		}
		return hints
	}
	if d.help {
		hint(agentBack, "back")
		return hints
	}
	hints = append(hints, s.picker.hints(func(conversation.Session) string { return "open" })...)
	selected, ok := s.picker.List().Current()
	if ok && selected.Activity == protocol.SessionStatusWaiting {
		hint(agentSwitch, "review")
	} else {
		hint(agentSwitch, "reply")
	}
	hint(newSession, "new")
	if ok && d.stoppable(selected) {
		hint(agentStop, "stop")
	}
	if s.catalog.traversal.Cursor() != "" {
		hint(agentMore, "more")
	}
	hint(agentBack, "back")
	return hints
}

func (s *sessionCenterPane) drawDashboardGuide(view grid.View) {
	var rows []keyHint
	column := 0
	pair := func(key, label string) {
		if key != "" {
			rows = append(rows, keyHint{key: key, label: label})
			column = max(column, text.Width(key)+controlGap)
		}
	}
	add := func(action keymap.Action, label string) { pair(firstKey(s.dashboard.keys, action), label) }
	add(newSession, "Dispatch a new agent")
	add(agentSwitch, "Reply, review or go back")
	add(sendPrompt, "Send a draft")
	add(insertNewline, "Insert a line break")
	add(agentOpenAfterSend, "Send and open the agent")
	pair("@", "Reference a workspace file")
	add(agentAttach, "Attach a local file")
	add(commandPalette, "Search commands")
	add(voiceInput, "Dictate at the caret")
	add(agentWorkspace, "Choose workspace")
	if s.dashboard.chooseWorktree != nil {
		add(agentWorktree, "Choose a Git worktree")
	}
	if s.dashboard.vim {
		pair("j/k", "Move through the list")
	}
	add(searchTranscript, "Filter agents")
	add(agentGroup, "Group agents")
	add(agentFavorite, "Toggle favorite")
	add(agentRename, "Rename agent")
	add(agentStop, "Stop or delete")
	add(agentPending, "Pending new agents")
	add(agentMore, "Load more sessions")
	view.Text(0, 0, "Agent shortcuts", s.theme.Strong)
	w, h := view.Size()
	view = view.Sub(grid.Area(0, 1, w, h-1))
	h--
	lines := len(rows)
	if h < lines && w >= 60 {
		lines = (lines + 1) / 2
		w /= 2
	}
	for i, row := range rows {
		if y := i % lines; y < h {
			x := i / lines * w
			view.Text(x, y, row.key, s.theme.Muted)
			text.Of(row.label, s.theme.Text).Truncate(w-column-columnGap, s.theme.Glyphs.Ellipsis).Draw(view, x+column, y)
		}
	}
}
