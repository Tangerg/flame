package terminal

import (
	"fmt"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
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
	dashboardTitle     = "Agent Dashboard"
	dashboardListIndex = 1
	dashboardCountGap  = 3
	// dashboardMinRows are what the list keeps beside the rows around it.
	dashboardMinRows = 3
	// Search, one agent and the decision it needs.
	compactAgentRows = 2 + control.MinPreviewRows
	// splitDashboardColumns are enough for the list and the preview side by side.
	splitDashboardColumns = 84
	stackedPreviewRows    = 10
)

// The dashboard is a page like the conversation: its composer and keys stand
// where the conversation has its own.
func (s *sessionCenterPane) page(stack *control.Stack, front func() bool) scene.Element {
	d := s.dashboard
	// Continuing to type can keep the same row selected. Its late form
	// must not take the next keystroke from the filter.
	s.picker.Query().Session().Subscribe(func(base.ChangeMap) { d.openingReview = nil })
	paint := func(draw func(grid.View)) scene.Item {
		return scene.Item{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { draw(frame.View) }})}
	}
	s.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{
			paint(s.drawDashboardHeader), {Element: s.picker.Element()}, paint(s.drawAgent), paint(d.drawNotice), {Element: s.agentInput()},
			{Element: scene.NewElement(stack.HintRow(front, s.dashboardHints, s.clickHint))}, {Element: d.completion.panel.Element()},
		},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle { return d.areas },
		Element: scene.ElementConfig{
			Paint:    func(frame scene.Frame) { frame.Fill(frame.Bounds(), grid.Style{}) },
			Shortcut: control.OnKey(s.handleKey),
			Preview: func(event scene.Event) scene.EventResult {
				if key, ok := event.Input().(input.Key); ok && key.Down() && d.said.Read() {
					d.said = control.Notice{}
				}
				return event.Result(false)
			},
		},
	})
	return s.group.Element()
}

func (s *sessionCenterPane) prepareDashboard(space image.Point) {
	d := s.dashboard
	margin, gap := textMargin(space.X), control.RowGap(space.Y)
	page := control.PageColumn(space, wideShellColumns)
	page.Min.Y, page.Max.Y = pageMargin(space.Y), space.Y-pageMargin(space.Y)
	row := func(y, rows int) image.Rectangle {
		return image.Rect(page.Min.X+margin, y, page.Max.X-margin, y+max(rows, 0))
	}
	hintRows := hintHeight(space.X, space.Y)
	overhead, width := s.inputBox().Overhead(), page.Dx()
	inputRows := overhead.Y + d.editor.HeightForWidth(max(0, width-overhead.X))
	headerRows, noticeRows := 1+gap, d.noticeText().HeightForWidth(row(0, 1).Dx())
	notice := d.said.Current()
	needed := headerRows + dashboardMinRows + inputRows + hintRows
	sideBySide := row(0, 1).Dx() >= splitDashboardColumns
	if !sideBySide {
		needed += control.MinPreviewRows
	}
	if notice.Empty() && page.Dy() < needed+noticeRows {
		noticeRows = 0
	}
	if page.Dy() < needed+noticeRows {
		headerRows = 0
	}
	room := page.Dy() - headerRows - hintRows
	// A dispatch receipt must not displace the decision that followed it.
	if !sideBySide && s.preview != nil && len(s.preview.view.Interrupts) > 0 && !notice.Warning {
		noticeRows = min(noticeRows, max(0, room-inputRows-compactAgentRows))
	}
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
	case sideBySide:
		list.Max.X = body.Min.X + body.Dx()*9/20
		preview.Min.X = list.Max.X + control.HintGap
	case body.Dy() < compactAgentRows:
		// Keep the search field and at least one agent in view.
		preview = image.Rectangle{}
	default:
		preview.Min.Y = body.Max.Y - min(stackedPreviewRows, body.Dy()/2)
		list.Max.Y = max(preview.Min.Y-gap, body.Min.Y)
	}
	// Only follow a selection the user could see. The wheel can deliberately
	// leave it behind while they browse other agents.
	if d.areas != nil && list.Dy() < d.areas[dashboardListIndex].Dy() {
		agents := s.picker.List()
		if _, shown := chosenSession(s.picker.Visible()); shown {
			agents.Scroll().Reveal(agents.Selected(), agents.Selected())
		}
	}
	inputArea := image.Rect(page.Min.X, inputTop, page.Max.X, inputTop+inputRows)
	prompts := replyPrompts
	switch {
	case d.target.workspace != "":
		prompts = startPrompts
	case d.target == (agentTarget{}):
		prompts = []string{"Select an agent to reply", "Select an agent", "No agent"}
	}
	d.editor.reflowDraft(s.agentEditorArea(inputArea.Size()).Size(), d.theme.Glyphs, prompts)
	var hints image.Rectangle
	if s.group.Element().FocusedWithin() {
		hints = row(page.Max.Y-1, min(hintRows, 1))
	}
	d.areas = []image.Rectangle{
		row(page.Min.Y, min(headerRows, 1)),
		dashboardListIndex: list,
		preview, row(inputTop-noticeRows, noticeRows), inputArea, hints,
		d.completion.area(image.Rect(page.Min.X, page.Min.Y+headerRows, page.Max.X, inputTop)),
	}
}

func (s *sessionCenterPane) drawDashboardHeader(view grid.View) {
	width, _ := view.Size()
	title := dashboardTitle
	if text.Width(title) > width {
		title = "Agents"
	}
	x := view.Text(0, 0, title, s.theme.Strong) + control.HintGap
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
			label := fmt.Sprintf("%d %s", n, state.status)
			if x+text.Width(label) > width {
				break
			}
			x += view.Text(x, 0, label, state.style) + dashboardCountGap
		}
	}
	place := "Dispatch in " + workspaceName(s.dashboard.workspace)
	if left := width - text.Width(place); left >= x {
		view.Text(left, 0, place, s.theme.Subtle)
	}
}

func (d *agentDashboard) noticeText() reading.Marked {
	return d.said.Current().Paragraph(d.theme, "", d.theme.Text)
}

func (d *agentDashboard) drawNotice(view grid.View) {
	control.DrawNotice(view, d.noticeText())
}

func (s *sessionCenterPane) drawAgent(view grid.View) {
	session, ok := chosenSession(s.picker.List().Current())
	if !ok {
		return
	}
	width, height := view.Size()
	var rows kit.Stack
	gap := kit.Gap(0)
	if height > stackedPreviewRows {
		gap = 1
	}
	if _, visible := chosenSession(s.picker.Visible()); !visible || s.dashboard.target.sessionID != session.ID {
		rows = append(rows, s.previewLine(s.title(session), s.theme.Strong), gap)
	}
	// A short preview may have only enough room for the decision and its tool.
	if activity := s.activity(gap, image.Pt(width, height-rows.HeightForWidth(width))); len(activity) > 0 {
		rows = append(rows, activity...)
		rows = append(rows, gap)
	}
	place := fitWorkspace(session.Workspace, width, s.theme.Glyphs.Ellipsis)
	rows = append(rows, s.previewLine(place, s.theme.Subtle))
	if facts := s.facts(session); facts != "" {
		rows = append(rows, s.previewLine(facts, s.theme.Subtle))
	}
	rows.Draw(view)
}

func (s *sessionCenterPane) inputBox() kit.Box {
	return kit.Box{Theme: control.QuietFrame(s.theme), Frame: kit.Frame{Padding: layout.Symmetric(0, 1), FooterAlign: layout.End}}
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
				width -= text.Width(files + control.LabelGap)
			}
			box.Title, box.Footer = title, control.JoinLabels(files, model.fit(width))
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
		name := workspaceName(d.target.workspace)
		if text.Width(lead+name)+2 > width {
			lead = "New in "
		}
		location := reading.OneLine(d.target.workspace)
		if text.Width(lead+name)+2 > width {
			location = name
			if text.Width(lead+name) > width {
				lead = "New "
			}
		}
		path := text.Of(location, d.theme.Strong)
		return lead + control.PathEnd(path, width-text.Width(lead), d.theme.Glyphs.Ellipsis).String(), d.model
	}
	session, ok := s.replyAgent()
	if !ok {
		return "", footer
	}
	footer.full = session.DefaultModel().Model
	name := d.title(session)
	lead, short := "Reply to ", "To "
	switch {
	case session.Activity == protocol.SessionStatusWaiting:
		lead, short = "Waiting for you  ", "Waiting "
	case session.Activity != protocol.SessionStatusIdle:
		lead, short = "Queue a reply to ", "Queue "
	}
	if text.Width(lead+name) > width {
		lead = short
	}
	return lead + name, footer
}

func (s *sessionCenterPane) clickHint(action keymap.Action) {
	if d := s.dashboard; d.editor.Element().FocusedWithin() && d.editor.editSelection(action) {
		return
	}
	switch action {
	case base.Activate:
		s.picker.Activate(action)
	default:
		s.handleDashboardAction(action)
	}
}

func (s *sessionCenterPane) dashboardGuideHint() control.Hint {
	switch {
	case s.dashboard.editor.popup.Pending():
		return findingFiles
	case s.dashboard.editor.Element().FocusedWithin():
		return control.Hint{}
	case !s.picker.Query().Empty():
		if s.dashboard.mouse {
			return control.Hint{Label: "[shortcuts]", Action: showShortcuts, Optional: true}
		}
		return control.Hint{}
	default:
		return control.Hint{Key: "?", Label: "shortcuts", Action: showShortcuts, Optional: true}
	}
}

func (s *sessionCenterPane) agentSendVerb() string {
	if s.dashboard.target.workspace != "" {
		return "send"
	}
	session, ok := s.replyAgent()
	switch {
	case !ok || session.Activity == protocol.SessionStatusWaiting:
		return ""
	case session.Activity == protocol.SessionStatusIdle:
		return "send"
	default:
		return "queue"
	}
}

func (s *sessionCenterPane) dashboardHints(width int) ([]control.Hint, control.Hint) {
	d := s.dashboard
	var hints []control.Hint
	hint := func(action keymap.Action, label string) {
		hints = append(hints, control.Hint{Key: control.FirstKey(d.keys, action), Label: label, Action: action})
	}
	if d.openingReview != nil {
		hint(agentBack, "cancel")
		return hints, control.Hint{Label: "opening review"}
	}
	if d.editor.Element().FocusedWithin() {
		if _, _, selected := d.editor.Controller().Selection(); selected {
			return d.completion.selectionHints(width, agentBack)
		}
		token, open := d.editor.popup.Token()
		switch {
		case d.editor.popup.Pending():
			hint(agentBack, "dismiss")
		case !open:
			message, err := d.editor.message()
			if err != nil {
				return []control.Hint{{Label: reading.OneLine(err.Error())}}, s.dashboardGuideHint()
			}
			var alternate string
			if name, argument, command := parseSlashCommand(message.Text); command {
				if d.commands.acceptsArguments(name, argument) {
					hint(sendPrompt, "run")
				}
			} else if message.IsEmpty() {
				_, targeted := s.replyAgent()
				if _, visible := chosenSession(s.picker.Visible()); targeted && visible {
					hint(sendPrompt, "open")
				}
			} else if verb := s.agentSendVerb(); message.HasInput() && verb != "" {
				hint(sendPrompt, verb)
				alternate = verb + " and open"
			}
			if enter, _ := d.keys.Action(input.Chord{Code: input.Enter}); enter == insertNewline && !message.IsEmpty() {
				hint(insertNewline, "newline")
			}
			if control.FirstKey(d.keys, agentSwitch) != "" {
				hint(agentSwitch, "list")
			} else {
				hint(agentBack, "back")
			}
			if alternate != "" {
				hint(agentOpenAfterSend, alternate)
			}
			if s.canChooseWorktree() {
				hint(agentWorktree, "worktree")
			}
		default:
			hints = d.completion.hints()
			if token.Trigger.Prefix == fileCompletionPrefix {
				hint(agentAttach, "attach local file")
			}
			hint(agentBack, "dismiss")
		}
		return hints, s.dashboardGuideHint()
	}
	selected, visible := chosenSession(s.picker.Visible())
	waiting := visible && selected.Activity == protocol.SessionStatusWaiting
	if waiting {
		hint(agentSwitch, "review")
	}
	hints = append(hints, s.picker.Hints(control.Always[sessionRow]("open"))...)
	empty := s.picker.Query().Empty()
	filtering := d.searching || !empty
	switch {
	case !empty:
		hint(agentBack, "clear")
	case d.searching:
		hint(agentBack, "cancel")
	}
	switch {
	case s.picker.List().Shown() == 0:
		if control.FirstKey(d.keys, agentSwitch) != "" {
			hint(agentSwitch, "new")
		} else {
			hint(newSession, "new")
		}
	case visible:
		if !waiting {
			hint(agentSwitch, "reply")
		}
		if _, ready := s.stopTarget(selected); ready {
			hint(agentStop, "stop")
		} else if !filtering {
			hint(newSession, "new")
		}
	case !filtering:
		hint(newSession, "new")
	}
	if s.catalog.traversal.Cursor() != "" && s.picker.ShowsEnd() {
		hint(agentMore, "more")
	}
	if !filtering {
		hint(agentBack, "back")
	}
	return hints, s.dashboardGuideHint()
}
