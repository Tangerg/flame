package terminal

import (
	"cmp"
	"fmt"
	"image"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	tokensPerThousand        = 1_000
	tokensPerMillion         = 1_000_000
	fractionalThousandsLimit = 10 * tokensPerThousand
	narrowActivityWidth      = 60
	narrowActivityMaxRows    = 4
)

// textMargin sets the rows around the composer on the columns of the text
// inside its frame.
func textMargin(width int) int {
	if width < headerMinWidth {
		return 0
	}
	return 2
}

const (
	headerMinWidth   = 32
	activityMinWidth = 28
	activityMaxRows  = 6
)

type sessionHeader struct {
	theme   kit.Theme
	session conversation.Session
	goal    *protocol.Goal
	changes []workspace.FileDiff
}

func newSessionHeader(theme kit.Theme, session conversation.Session) *sessionHeader {
	return &sessionHeader{theme: theme, session: session}
}

func (s *sessionHeader) SetSession(session conversation.Session) { s.session = session }

func (s *sessionHeader) SetGoal(current *protocol.Goal) {
	if current == nil {
		s.goal = nil
		return
	}
	goal := *current
	s.goal = &goal
}

func (s *sessionHeader) SetWorkspaceChanges(files []workspace.FileDiff) {
	s.changes = files
}

func (s *sessionHeader) HeightForWidth(width int) int {
	if width < headerMinWidth {
		return 0
	}
	if s.goal != nil {
		return 2
	}
	return 1
}

type headerFrame struct {
	session *sessionContextLease
	origin  entryOrigin
	pin     image.Rectangle
	changes image.Rectangle
	context image.Rectangle
}

// column is the width of the entries below. A pinned prompt keeps the look and
// the column it has there, so it never reads as the reply's first line. While
// a Run waits for a decision, only that decision lets the Goal go on.
func (s *sessionHeader) draw(view grid.View, turn turnChoice, column int, context string, deciding bool) (shown headerFrame) {
	width, height := view.Size()
	if width < headerMinWidth || height <= 0 {
		return
	}
	if height > 1 {
		s.drawGoal(view.Sub(grid.Area(0, 1, width, 1)), deciding)
	}
	theme := s.theme
	if turn.id != 0 {
		width = min(column, width)
		view = view.Sub(grid.Area(0, 0, width, 1))
		view.Fill(view.Bounds(), theme.Sunken)
		theme = onSurface(theme, theme.Sunken)
	}
	available := width
	place := func(label string) image.Rectangle {
		used := text.Width(label)
		if used == 0 || used+controlGap+headerMinWidth > available {
			return image.Rectangle{}
		}
		area := grid.Area(available-used, 0, used, 1)
		view.Text(area.Min.X, 0, label, theme.Muted)
		available = area.Min.X - controlGap
		return area
	}
	shown.context = place(context)
	if len(s.changes) > 0 {
		shown.changes = place(countedNoun(len(s.changes), "change"))
	}
	if turn.id != 0 {
		first, _, _ := strings.Cut(strings.TrimSpace(turn.prompt), "\n")
		label := append(text.Of(s.theme.Glyphs.Ascending+" ", theme.Accent), text.Of(statusLineText(first), theme.Text)...)
		label.Truncate(available, s.theme.Glyphs.Ellipsis).Draw(view, 0, 0)
		shown.pin, shown.origin = grid.Area(0, 0, available, 1), turn.origin
		return
	}
	gap := "  " + s.theme.Glyphs.Bullet + "  "
	title := text.Of("Flame", s.theme.Accent)
	if name := statusLineText(s.session.Title); name != "" {
		// A session title can contain most of the opening prompt. Leave room
		// for the workspace even before the session has a shorter name.
		title = append(title, text.Of("  "+name, s.theme.Text)...)
		title = title.Truncate(min(available, max(headerMinWidth, available/2)), s.theme.Glyphs.Ellipsis)
	}
	workspace := fitWorkspace(s.session.Workspace, available-title.Width()-text.Width(gap), s.theme.Glyphs.Ellipsis)
	used := title.Draw(view, 0, 0)
	if remaining := available - used - text.Width(gap); remaining > text.Width(s.theme.Glyphs.Ellipsis) {
		used += view.Text(used, 0, gap, s.theme.Subtle)
		text.Of(workspace, s.theme.Muted).Truncate(remaining, s.theme.Glyphs.Ellipsis).Draw(view, used, 0)
	}
	return shown
}

func (s *sessionHeader) drawGoal(view grid.View, deciding bool) {
	if s.goal == nil {
		return
	}
	width, _ := view.Size()
	prefix, style := text.Of("Goal", s.theme.Strong), s.theme.Accent
	switch s.goal.Status {
	case protocol.GoalPaused:
		style = s.theme.Warning
	case protocol.GoalBlocked:
		style = s.theme.Danger
	case protocol.GoalActive, protocol.GoalCompleting:
	}
	prefix = append(prefix, text.Of("  "+string(s.goal.Status), style)...)
	right := goalUsageLabel(s.goal.Used, format.Cost)
	if s.goal.Actions.Resume && !deciding {
		right = "/goal-resume to continue"
	}
	rightWidth := text.Width(right)
	available := width
	if rightWidth > 0 && rightWidth < width {
		view.Text(width-rightWidth, 0, right, s.theme.Subtle)
		available -= rightWidth + 2
	}
	if available <= 0 {
		return
	}
	subject := text.Of(statusLineText(s.goal.Objective), s.theme.Muted)
	if reason := s.goal.Reason; reason != nil && reason.Code != goalworkflow.GoalReasonStoppedByUser {
		subject = text.Of(statusLineText(goalReason(*reason)), s.theme.Text)
	}
	x := prefix.Truncate(available, s.theme.Glyphs.Ellipsis).Draw(view, 0, 0)
	remaining := available - x
	if remaining > 2 {
		subject.Truncate(remaining-2, s.theme.Glyphs.Ellipsis).Draw(view, x+2, 0)
	}
}

func goalUsageLabel(used protocol.GoalUsage, amount func(protocol.Money) string) string {
	var parts []string
	for _, metric := range []struct{ count, name string }{{used.Runs, "run"}, {used.Calls, "call"}} {
		if metric.count == "0" {
			continue
		}
		name := metric.name
		if metric.count != "1" {
			name += "s"
		}
		parts = append(parts, metric.count+" "+name)
	}
	if cost := used.Usage.Cost; cost != nil {
		parts = append(parts, amount(*cost))
	}
	return strings.Join(parts, "  ")
}

func displayWorkspace(value workspace.Workspace) string {
	path := value.Path
	if path == "." || path == "" {
		return "workspace"
	}
	if !value.IsAvailable() {
		return path + "  ·  missing"
	}
	return path
}

// fitWorkspace keeps the directory's own name when the whole path has no room.
func fitWorkspace(value workspace.Workspace, width int, ellipsis string) string {
	label := statusLineText(displayWorkspace(value))
	leaf := path.Base(strings.ReplaceAll(value.Path, "\\", "/"))
	if text.Width(label) <= width || leaf == "." || leaf == "/" || leaf == value.Path {
		return label
	}
	value.Path = ellipsis + "/" + leaf
	return statusLineText(displayWorkspace(value))
}

func compactUsageLabel(usage conversation.Usage, glyphs kit.Glyphs) string {
	var parts []string
	if usage.Tokens.Input != "" {
		parts = append(parts, glyphs.Ascending+compactTokens(usage.Tokens.Input))
	}
	if usage.Tokens.Output != "" {
		parts = append(parts, glyphs.Descending+compactTokens(usage.Tokens.Output))
	}
	if len(parts) > 0 && usage.Tokens.Completeness != protocol.UsageComplete {
		parts = append(parts, string(usage.Tokens.Completeness))
	}
	return strings.Join(parts, "  ")
}

func compactTokens(value string) string {
	tokens, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return value
	}
	magnitude := float64(tokens)
	if magnitude < 0 {
		magnitude = -magnitude
	}
	switch {
	case magnitude < tokensPerThousand:
		return strconv.FormatInt(tokens, 10)
	case magnitude < fractionalThousandsLimit:
		return strconv.FormatFloat(float64(tokens)/tokensPerThousand, 'f', 1, 64) + "k"
	case magnitude < tokensPerMillion:
		return strconv.FormatInt(tokens/tokensPerThousand, 10) + "k"
	default:
		return strconv.FormatFloat(float64(tokens)/tokensPerMillion, 'f', 1, 64) + "m"
	}
}

type activityView struct {
	theme  kit.Theme
	items  []protocol.PlanStep
	reader *readerSurface
	plan   readerQuery
	// working reports a Run that can go on with the steps.
	working func() bool
}

func newActivityView(theme kit.Theme) *activityView {
	return &activityView{theme: theme}
}

func (a *activityView) Set(items []protocol.PlanStep) {
	a.items = items
	if a.reader.showing(&a.plan) {
		if len(items) == 0 {
			a.reader.dismiss()
		} else {
			a.reader.update(&a.plan, a.document())
		}
	}
}

func (a *activityView) Reset() { a.Set(nil) }

func (a *app) showPlan() {
	if len(a.activity.items) == 0 {
		a.status.tell("there is no plan in this session")
		return
	}
	a.reader.open(&a.activity.plan, a.activity.document())
}

func (a *activityView) document() readerDocument {
	done, _ := activityProgress(a.items)
	return readerDocument{
		Title: "Session plan", Detail: fmt.Sprintf("%d/%d completed", done, len(a.items)),
		body: planSteps(a.theme, a.items), prose: true,
	}
}

func planSteps(theme kit.Theme, items []protocol.PlanStep) kit.Stack {
	steps := make(kit.Stack, 0, len(items))
	for _, item := range items {
		mark, markStyle := planStepMark(theme, item.Status)
		style := theme.Text
		if item.Status == protocol.PlanStatusCompleted {
			style = theme.Muted
		}
		steps = append(steps, newMarkedText(text.Of(mark+" ", markStyle), item.Description, style))
	}
	return steps
}

func planStepMark(theme kit.Theme, status protocol.PlanStatus) (string, grid.Style) {
	switch status {
	case protocol.PlanStatusInProgress:
		return theme.Glyphs.Marker, theme.Accent
	case protocol.PlanStatusCompleted:
		return theme.Glyphs.Taken, theme.Success
	default:
		return theme.Glyphs.Free, theme.Muted
	}
}

func (a *activityView) HeightForWidth(width int) int {
	// A finished plan has nothing left to follow.
	if done, _ := activityProgress(a.items); done == len(a.items) || width < activityMinWidth {
		return 0
	}
	maximum := activityMaxRows
	if width < narrowActivityWidth {
		maximum = narrowActivityMaxRows
	}
	return min(len(a.items)+1, maximum)
}

// panelRows leaves the page to the conversation between Runs, when the status
// row says where the plan stopped.
func (a *activityView) panelRows(width int) int {
	if !a.working() {
		return 0
	}
	return a.HeightForWidth(width)
}

func (a *activityView) stoppedAt() string {
	done, active := activityProgress(a.items)
	switch {
	case a.working() || done == len(a.items):
		return ""
	case active < 0:
		return fmt.Sprintf("Plan %d/%d", done, len(a.items))
	default:
		return fmt.Sprintf("Plan step %d/%d%s%s", active+1, len(a.items), format.Separator, statusLineText(a.items[active].Description))
	}
}

// Draw lists the steps around the active one. A single row names that step.
func (a *activityView) Draw(view grid.View) {
	width, height := view.Size()
	if len(a.items) == 0 || width < activityMinWidth || height <= 0 {
		return
	}
	done, active := activityProgress(a.items)
	progress := fmt.Sprintf("%d/%d", done, len(a.items))
	if active >= 0 {
		progress = fmt.Sprintf("step %d/%d", active+1, len(a.items))
	}
	current, marker := a.theme.Text, a.theme.Accent
	if !a.working() {
		current, marker = a.theme.Muted, a.theme.Muted
	}
	heading := append(text.Of("Plan", a.theme.Strong), text.Of("  "+progress, a.theme.Subtle)...)
	if height == 1 && active >= 0 {
		heading = append(heading, text.Of("  "+statusLineText(a.items[active].Description), current)...)
	}
	heading.Truncate(width, a.theme.Glyphs.Ellipsis).Draw(view, 0, 0)

	capacity := height - 1
	start, end := centeredWindow(len(a.items), capacity, active)
	for row, index := 1, start; row < height && index < end; row, index = row+1, index+1 {
		item := a.items[index]
		mark, markStyle := planStepMark(a.theme, item.Status)
		style := a.theme.Muted
		if index == active {
			style, markStyle = current, marker
		}
		line := append(text.Of(mark+" ", markStyle), text.Of(statusLineText(item.Description), style)...)
		line.Truncate(width, a.theme.Glyphs.Ellipsis).Draw(view, 0, row)
	}
}

func activityProgress(items []protocol.PlanStep) (done, active int) {
	active = -1
	for index, item := range items {
		switch item.Status {
		case protocol.PlanStatusCompleted:
			done++
		case protocol.PlanStatusInProgress:
			active = index
		case protocol.PlanStatusPending:
		}
	}
	return done, active
}

func centeredWindow(total, capacity, active int) (start, end int) {
	if total <= 0 || capacity <= 0 {
		return 0, 0
	}
	capacity = min(capacity, total)
	if active < 0 {
		return 0, capacity
	}
	start = active - capacity/2
	start = min(max(start, 0), total-capacity)
	return start, start + capacity
}

type statusView struct {
	theme              kit.Theme
	doing              string
	notice             notice
	problem            string
	offline            bool
	elapsed            string
	usage              conversation.Usage
	contextTokens      string
	outcome            conversation.Outcome
	status             kit.Status
	phase              statusPhase
	runningDescendants int
}

type statusPhase uint8

const (
	statusIdle statusPhase = iota
	statusActive
	statusFailed
)

const idleActivity = "ready"

func newStatusView(theme kit.Theme) *statusView {
	return &statusView{theme: theme, doing: idleActivity}
}

func (s *statusView) Reset() {
	*s = statusView{theme: s.theme, doing: idleActivity, problem: s.problem, offline: s.offline}
}

// stopControl names the key only while it stops the Run at once. With a draft
// the same key first clears the text, which leaves the stop to a click.
func (a *app) stopControl(clickable bool) keyHint {
	key := firstKey(a.keys.application, cancelRun)
	switch {
	case a.runs.stopping(), a.status.stopping():
	case key != "" && (a.composer.vacant() || a.runs.preparingSteer()):
		return keyHint{key: key, label: "stop"}
	case clickable:
		return keyHint{label: "[stop]"}
	}
	return keyHint{}
}

func (a *app) liveControl() keyHint {
	if key := firstKey(a.keys.application, showLiveOutput); key != "" {
		return keyHint{key: key, label: "live"}
	}
	if a.settings.UI.Mouse {
		return keyHint{label: "[live]"}
	}
	return keyHint{}
}

// The status row speaks only of the Run: its state, then the keys that act on
// it. The session's facts are in the header and the draft's keys below it.
func (a *app) statusPanel() scene.Element {
	const openShells, openUsage keymap.Action = "shells", "usage"
	type statusTarget struct {
		session        *sessionContextLease
		action         keymap.Action
		run, condition string
		entry          *transcriptEntry
	}
	type statusControl struct {
		statusTarget
		area image.Rectangle
	}
	var shown scene.Snapshot[[]statusControl]
	finding := func() bool { return a.search.bar.Alive() }
	canStop := func() bool {
		current := a.runs.conversation()
		return current.CancelCondition() != "" && (a.runs.following() || current.Phase() == conversation.Waiting) &&
			!a.runs.stopping() && !a.operations.Active(inputPreparationOperation)
	}
	type keyControl struct {
		statusControl
		line text.Line
	}
	// keys stand at the right end. The state keeps some cells beside each.
	keys := func(width int) (placed []keyControl, room int) {
		room = width
		place := func(hint keyHint, state int, target statusTarget) {
			line := hint.line(a.status.theme)
			used := line.Width()
			if used == 0 || used+controlGap+state > room {
				return
			}
			target.session = a.lifecycle.state.context
			placed = append(placed, keyControl{statusControl{target, grid.Area(room-used, 0, used, 1)}, line})
			room -= used + controlGap
		}
		current := a.runs.conversation()
		if a.runs.stoppable() {
			place(a.stopControl(a.settings.UI.Mouse && canStop()), 12, statusTarget{action: cancelRun, run: current.RunID(), condition: current.CancelCondition()})
			if entry := a.transcript.liveEntry(); entry != nil && !a.prompts.parked() {
				place(a.liveControl(), 24, statusTarget{action: showLiveOutput, entry: entry})
			}
		}
		if running := a.shellPicker.running(); running > 0 {
			place(keyHint{label: "[" + countedNoun(running, "shell") + "]"}, 24, statusTarget{action: openShells})
		}
		return placed, room
	}
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(func(width int) int {
			_, room := keys(width)
			return a.status.rows(width, room, finding())
		}),
		Paint: func(frame scene.Frame) {
			var controls []statusControl
			add := func(area image.Rectangle, target statusTarget) {
				target.session = a.lifecycle.state.context
				controls = append(controls, statusControl{target, area})
			}
			width, _ := frame.Size()
			placed, room := keys(width)
			for _, key := range placed {
				key.line.Draw(frame.View, key.area.Min.X, 0)
				controls = append(controls, key.statusControl)
			}
			used, cost := a.status.draw(frame.View, room, finding(), a.transcript.rowsBelow == 0)
			add(cost, statusTarget{action: openUsage})
			if stopped := a.activity.stoppedAt(); stopped != "" && !finding() && !a.shell.sidebar.visible(image.Pt(a.loop.Size())) {
				at := statusTextColumn
				if used > 0 {
					at = used + controlGap
				}
				line := text.Of(stopped, a.status.theme.Muted).Truncate(max(room-at, 0), a.status.theme.Glyphs.Ellipsis)
				add(grid.Area(at, 0, line.Draw(frame.View, at, 0), 1), statusTarget{action: showPlan})
			}
			shown.Stage(frame, controls)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			target, _ := event.Read(&shown, func(controls []statusControl) statusTarget {
				for _, control := range controls {
					if mouse.Pos.In(control.area) {
						return control.statusTarget
					}
				}
				return statusTarget{}
			})
			if !a.lifecycle.state.context.current(target.session) {
				return event.Result(true)
			}
			switch target.action {
			case showPlan:
				a.showPlan()
			case openShells:
				a.showShells()
			case openUsage:
				a.runCommand("usage", "", func() {})
			case cancelRun:
				// A queued turn may have started since the button was drawn.
				current := a.runs.conversation()
				if target.run == current.RunID() && target.condition == current.CancelCondition() && canStop() {
					a.runs.cancel()
				}
			case showLiveOutput:
				if entry := a.transcript.liveEntry(); entry == target.entry {
					a.readEntry(entry, readerOutput)
				}
			}
			return event.Result(true)
		},
	})
}

// statusTextColumn leaves room for the mark before a state.
const statusTextColumn = 2

// live reports a state that a notice must not cover.
func (s *statusView) live() bool { return s.offline || s.phase == statusActive }

// said is the notice, or else the problem that lasts. The search bar reports
// its own count, so it stands in for a notice as well.
func (s *statusView) said(finding bool) (markedText, bool) {
	latest := s.notice
	if latest.empty() || finding {
		latest = newWarning(s.problem)
	}
	return latest.paragraph(s.theme, "  ", s.theme.Muted), !latest.empty()
}

// rows are those of the state and of a notice, which stands below a live state
// and in the place of any other.
func (s *statusView) rows(width, room int, finding bool) int {
	said, noticed := s.said(finding)
	switch {
	case !noticed:
		return 1
	case s.live():
		return 1 + said.HeightForWidth(width)
	default:
		return said.HeightForWidth(room)
	}
}

// draw leaves the cells after the room to the keys. It returns how much of the
// first row it took and the cells of the turn's cost. Every line starts on the
// text column, and only a mark stands before it. At the end of the conversation
// the last entry already tells of a turn without its answer.
func (s *statusView) draw(view grid.View, room int, finding, atEnd bool) (used int, cost image.Rectangle) {
	width, height := view.Size()
	if room <= 0 || height <= 0 {
		return 0, cost
	}
	if said, noticed := s.said(finding); noticed {
		if !s.live() {
			drawNotice(view.Sub(grid.Area(0, 0, room, height)), said)
			return room, cost
		}
		drawNotice(view.Sub(grid.Area(0, 1, width, height-1)), said)
	}
	view, width = view.Sub(grid.Area(0, 0, room, 1)), room
	ellipsis := s.theme.Glyphs.Ellipsis
	switch {
	case s.offline:
		retrying := ", trying again"
		if s.stopping() {
			retrying = ", still trying to stop"
		}
		line := append(text.Of("! ", s.theme.Danger), text.Of(conversation.ErrDisconnected.Error()+retrying, s.theme.Text)...)
		used = line.Truncate(width, ellipsis).Draw(view, 0, 0)
	case s.phase == statusActive:
		status := s.status
		status.Theme = s.theme
		status.Label, status.Elapsed = statusLineText(s.doing), s.elapsed
		used = min(width, status.Width()+1)
		status.Draw(view.Sub(grid.Area(0, 0, used, 1)))
		if label := runningDescendantsLabel(s.runningDescendants); label != "" && used+controlGap+text.Width(label) <= width {
			used += controlGap + view.Text(used+controlGap, 0, label, s.theme.Subtle)
		}
	case atEnd && (s.outcome.Unanswered() || s.phase == statusFailed):
	default:
		used = s.runState().Truncate(width, ellipsis).Draw(view, 0, 0)
		if summary := s.usageSummary(); summary != "" && used > 0 && used+2+text.Width(summary) <= width {
			cost = grid.Area(used+2, 0, text.Width(summary), 1)
			view.Text(cost.Min.X, 0, summary, s.theme.Subtle)
			used = cost.Max.X
		}
	}
	return used, cost
}

func (s *statusView) runState() text.Line {
	label := statusLineText(s.doing)
	var state text.Line
	switch s.outcome.Kind {
	case runoutcome.Completed:
		state = append(text.Of(s.theme.Glyphs.Taken+" ", s.theme.Success), text.Of(label, s.theme.Muted)...)
	case runoutcome.Canceled, runoutcome.TimedOut:
		state = text.Of(s.theme.Glyphs.Free+" "+label, outcomeStyle(s.theme, s.outcome.Kind))
	case runoutcome.Failed, runoutcome.Lost:
		state = text.Of("! "+label, s.theme.Danger)
	default:
		if s.phase == statusFailed {
			return text.Of("! "+label, s.theme.Danger)
		} else if s.doing == idleActivity {
			return nil
		}
		return text.Of("  "+label, s.theme.Muted)
	}
	if s.usage.Duration > 0 {
		state = append(state, text.Of("  "+format.Duration(s.usage.Duration), s.theme.Subtle)...)
	}
	return state
}

func (s *statusView) usageSummary() string {
	tokens := s.usage.Tokens
	if s.outcome.Kind == "" || tokens.Cost == nil {
		return ""
	}
	cost := format.Cost(*tokens.Cost)
	if tokens.Completeness != protocol.UsageComplete {
		cost += " " + string(tokens.Completeness)
	}
	return cost
}

// outcomeStyle leaves the color of a warning to what still needs the user, who
// knows about a cancellation.
func outcomeStyle(theme kit.Theme, outcome runoutcome.Kind) grid.Style {
	switch outcome {
	case runoutcome.Completed:
		return theme.Success
	case runoutcome.TimedOut:
		return theme.Warning
	case runoutcome.Failed, runoutcome.Lost:
		return theme.Danger
	default:
		return theme.Muted
	}
}

func (s *statusView) setProblem(problem string) { s.problem = strings.TrimSpace(problem) }

// unreachable outlasts the notices of everything that fails for this reason.
func (s *statusView) unreachable() { s.offline = true }

// reached drops them, because whatever they were about is read again.
func (s *statusView) reached() {
	if s.offline {
		s.offline, s.notice = false, notice{}
	}
}

func (s *statusView) setRunningDescendants(count int) {
	s.runningDescendants = max(count, 0)
}

func runningDescendantsLabel(count int) string {
	if count <= 0 {
		return ""
	}
	return countedNoun(count, "subagent") + " active"
}

const statusLabelGap = "  "

func joinStatusLabels(labels ...string) string {
	return strings.Join(slices.DeleteFunc(labels, func(label string) bool { return label == "" }), statusLabelGap)
}

// fitStatusLabels leaves out the last labels rather than cut into one.
func fitStatusLabels(joined string, width int) string {
	for text.Width(joined) > width {
		end := strings.LastIndex(joined, statusLabelGap)
		if end < 0 {
			break
		}
		joined = joined[:end]
	}
	return joined
}

func statusLineText(value string) string {
	return text.Printable(strings.Join(strings.Fields(value), " "))
}

func contextLabel(contextTokens string) string {
	if contextTokens == "" {
		return ""
	}
	return compactTokens(contextTokens) + " context"
}

func modelLabel(options authoring.RunOptions) string {
	if options.Provider != "" && options.Model != "" {
		label := options.Provider + "/" + options.Model
		if options.ReasoningEffort != "" {
			label += " · reasoning " + options.ReasoningEffort
		}
		return label
	}
	return "runtime default"
}

func (s *statusView) tick(elapsed time.Duration) {
	s.status.Tick()
	if elapsed == 0 {
		s.elapsed = ""
	} else if elapsed >= time.Minute {
		s.elapsed = elapsed.Truncate(time.Second).String()
	} else {
		s.elapsed = fmt.Sprintf("%.1fs", elapsed.Seconds())
	}
}

func (s *statusView) settled(run conversation.Run) {
	if s.phase == statusActive {
		s.dropReadNotice()
	}
	s.observeRun(run)
	s.outcome, s.elapsed = run.Outcome.Clone(), ""
	s.phase = statusIdle
	s.runningDescendants = 0
	s.doing = outcomeActivity(run.Outcome)
}

func outcomeWarning(outcome conversation.Outcome) string {
	if outcome.Kind == runoutcome.Failed || outcome.Kind == runoutcome.Lost {
		return outcomeSummary(outcome)
	}
	return ""
}

func outcomeActivity(outcome conversation.Outcome) string {
	return cmp.Or(conversation.Ending(outcome.Kind), idleActivity)
}

func (s *statusView) beginRun(label string) {
	s.usage = conversation.Usage{}
	s.elapsed = ""
	s.active(label)
}

func (s *statusView) observeRun(run conversation.Run) {
	s.usage = run.Usage.Clone()
	// A new Run starts from the context that the last one left.
	if run.ContextTokens != "" {
		s.contextTokens = run.ContextTokens
	}
}

func (s *statusView) active(label string) {
	s.doing = label
	s.outcome = conversation.Outcome{}
	s.phase = statusActive
}

func (s *statusView) stopping() bool { return s.phase == statusActive && s.doing == statusStopping }

// note replaces the state of the Run. Anything else the user asked for tells
// about itself.
func (s *statusView) note(label string) {
	s.doing, s.notice = label, notice{}
	s.outcome = conversation.Outcome{}
	s.phase = statusIdle
}

func (s *statusView) tell(message string) { s.notice = newNotice(message) }

func (s *statusView) warn(message string) { s.notice = newWarning(message) }

// dropReadNotice keeps a notice from covering an outcome for longer than it is
// news.
func (s *statusView) dropReadNotice() {
	if s.notice.read() {
		s.notice = notice{}
	}
}

// fail leaves the reason to the conversation.
func (s *statusView) fail(busy bool) {
	s.doing, s.notice = "failed", notice{}
	s.outcome = conversation.Outcome{}
	s.elapsed = ""
	s.phase = statusFailed
	if busy {
		s.phase = statusActive
	}
}
