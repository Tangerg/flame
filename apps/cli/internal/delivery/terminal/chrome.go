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
	session *sessionState
	changes []workspace.FileDiff
}

func (s *sessionHeader) SetWorkspaceChanges(files []workspace.FileDiff) {
	s.changes = files
}

func (s *sessionHeader) HeightForWidth(width int) int {
	if width < headerMinWidth {
		return 0
	}
	if s.session.Info.Current.Goal != nil {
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
	margin := textMargin(width)
	if width-2*margin < headerMinWidth || height <= 0 {
		return
	}
	if height > 1 {
		s.drawGoal(view.Sub(grid.Area(margin, 1, width-2*margin, 1)), deciding)
	}
	theme := s.theme
	if turn.id != 0 {
		width = min(column, width)
		view.Fill(grid.Area(0, 0, width, 1), theme.Sunken)
		theme = onSurface(theme, theme.Sunken)
	}
	available := width - 2*margin
	view = view.Sub(grid.Area(margin, 0, available, 1))
	place := func(label string) image.Rectangle {
		used := text.Width(label)
		if used == 0 || used+controlGap+headerMinWidth > available {
			return image.Rectangle{}
		}
		area := grid.Area(available-used, 0, used, 1)
		view.Text(area.Min.X, 0, label, theme.Muted)
		available = area.Min.X - controlGap
		return area.Add(image.Pt(margin, 0))
	}
	shown.context = place(context)
	if len(s.changes) > 0 {
		shown.changes = place(countedNoun(len(s.changes), "change"))
	}
	if turn.id != 0 {
		first, _, _ := strings.Cut(strings.TrimSpace(turn.prompt), "\n")
		label := append(text.Of(s.theme.Glyphs.Ascending+" ", theme.Accent), text.Of(statusLineText(first), theme.Text)...)
		label.Truncate(available, s.theme.Glyphs.Ellipsis).Draw(view, 0, 0)
		shown.pin, shown.origin = grid.Area(0, 0, margin+available, 1), turn.origin
		return
	}
	gap := "  " + s.theme.Glyphs.Bullet + "  "
	title := text.Of("Flame", s.theme.Accent)
	if name := statusLineText(s.session.Info.Title); name != "" {
		// A session title can contain most of the opening prompt. Leave room
		// for the workspace even before the session has a shorter name.
		title = append(title, text.Of("  "+name, s.theme.Text)...)
		title = title.Truncate(min(available, max(headerMinWidth, available/2)), s.theme.Glyphs.Ellipsis)
	}
	location := fitWorkspace(s.session.Workspace, available-title.Width()-text.Width(gap), s.theme.Glyphs.Ellipsis)
	used := title.Draw(view, 0, 0)
	if remaining := available - used - text.Width(gap); remaining > text.Width(s.theme.Glyphs.Ellipsis) {
		used += view.Text(used, 0, gap, s.theme.Subtle)
		text.Of(location, s.theme.Muted).Truncate(remaining, s.theme.Glyphs.Ellipsis).Draw(view, used, 0)
	}
	return shown
}

func (s *sessionHeader) drawGoal(view grid.View, deciding bool) {
	goal := s.session.Info.Current.Goal
	if goal == nil {
		return
	}
	width, _ := view.Size()
	prefix, style := text.Of("Goal", s.theme.Strong), s.theme.Accent
	switch goal.Status {
	case protocol.GoalPaused:
		style = s.theme.Warning
	case protocol.GoalBlocked:
		style = s.theme.Danger
	case protocol.GoalActive, protocol.GoalCompleting:
	}
	prefix = append(prefix, text.Of("  "+string(goal.Status), style)...)
	right := goalUsageLabel(goal.Used, format.Cost)
	if goal.Actions.Resume && !deciding {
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
	subject := text.Of(statusLineText(goal.Objective), s.theme.Muted)
	if reason := goal.Reason; reason != nil && reason.Code != goalworkflow.GoalReasonStoppedByUser {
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
	for _, metric := range []struct {
		count int
		noun  string
	}{{used.Runs, "run"}, {int(used.Calls), "call"}} {
		if metric.count > 0 {
			parts = append(parts, countedNoun(metric.count, metric.noun))
		}
	}
	if cost := used.Cost; cost != nil {
		parts = append(parts, amount(*cost))
	}
	return strings.Join(parts, "  ")
}

func displayWorkspace(value workspace.Binding) string {
	directory := value.Path
	if directory == "." || directory == "" {
		return "workspace"
	}
	if !value.IsAvailable() {
		return directory + "  ·  missing"
	}
	return directory
}

// fitWorkspace keeps the directory's own name when the whole path has no room.
func fitWorkspace(value workspace.Binding, width int, ellipsis string) string {
	label := statusLineText(displayWorkspace(value))
	leaf := path.Base(strings.ReplaceAll(value.Path, "\\", "/"))
	if text.Width(label) <= width || leaf == "." || leaf == "/" || leaf == value.Path {
		return label
	}
	value.Path = ellipsis + "/" + leaf
	return statusLineText(displayWorkspace(value))
}

func compactUsageLabel(usage protocol.UsageSummary, glyphs kit.Glyphs) string {
	tokens := usage.Tokens
	if tokens == nil {
		return ""
	}
	label := glyphs.Ascending + compactTokens(tokens.Input) + "  " + glyphs.Descending + compactTokens(tokens.Output)
	if usage.Reported < usage.Calls {
		label += "  " + format.Partial
	}
	return label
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
	theme   kit.Theme
	session *sessionState
	reader  *readerSurface
	plan    readerQuery
}

func (a *activityView) items() []protocol.PlanStep {
	if plan := a.session.Info.Current.Plan; plan != nil && !a.session.cleared {
		return plan.Steps
	}
	return nil
}

func (a *activityView) refresh() {
	if a.reader.showing(&a.plan) {
		if len(a.items()) == 0 {
			a.reader.dismiss()
		} else {
			a.reader.update(&a.plan, a.document())
		}
	}
}

func (a *app) showPlan() {
	if len(a.activity.items()) == 0 {
		a.status.tell("there is no plan in this session")
		return
	}
	a.reader.open(&a.activity.plan, a.activity.document())
}

func (a *activityView) document() readerDocument {
	items := a.items()
	done, _ := activityProgress(items)
	return readerDocument{
		Title: "Session plan", Detail: fmt.Sprintf("%d/%d completed", done, len(items)),
		body: planSteps(a.theme, items), prose: true,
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
	items := a.items()
	// A finished plan has nothing left to follow.
	if done, _ := activityProgress(items); done == len(items) || width < activityMinWidth {
		return 0
	}
	maximum := activityMaxRows
	if width < narrowActivityWidth {
		maximum = narrowActivityMaxRows
	}
	return min(len(items)+1, maximum)
}

// Keep the current step above the composer. The sidebar and the plan reader
// have room for the surrounding steps without displacing the conversation.
func (a *activityView) panelRows(width int) int {
	if !a.session.busy() {
		return 0
	}
	return min(1, a.HeightForWidth(width))
}

func (a *activityView) stoppedAt() string {
	items := a.items()
	done, active := activityProgress(items)
	switch {
	case a.session.busy() || done == len(items):
		return ""
	case active < 0:
		return fmt.Sprintf("Plan %d/%d", done, len(items))
	default:
		return fmt.Sprintf("Plan step %d/%d%s%s", active+1, len(items), format.Separator, statusLineText(items[active].Description))
	}
}

// Draw lists the steps around the active one. A single row names that step.
func (a *activityView) Draw(view grid.View) {
	items := a.items()
	width, height := view.Size()
	if len(items) == 0 || width < activityMinWidth || height <= 0 {
		return
	}
	done, active := activityProgress(items)
	progress := fmt.Sprintf("%d/%d", done, len(items))
	if active >= 0 {
		progress = fmt.Sprintf("step %d/%d", active+1, len(items))
	}
	current, marker := a.theme.Text, a.theme.Accent
	if !a.session.busy() {
		current, marker = a.theme.Muted, a.theme.Muted
	}
	heading := append(text.Of("Plan", a.theme.Strong), text.Of("  "+progress, a.theme.Subtle)...)
	if height == 1 && active >= 0 {
		heading = append(heading, text.Of("  "+statusLineText(items[active].Description), current)...)
	}
	heading.Truncate(width, a.theme.Glyphs.Ellipsis).Draw(view, 0, 0)

	capacity := height - 1
	start, end := centeredWindow(len(items), capacity, active)
	for row, index := 1, start; row < height && index < end; row, index = row+1, index+1 {
		item := items[index]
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
	theme   kit.Theme
	doing   string
	notice  notice
	problem string
	offline bool
	elapsed string
	session *sessionState
	status  kit.Status
	phase   statusPhase
}

type statusPhase uint8

const (
	statusIdle statusPhase = iota
	statusSettled
	statusActive
	statusFailed
)

const idleActivity = "ready"

func (s *statusView) Reset() {
	*s = statusView{theme: s.theme, session: s.session, doing: idleActivity, problem: s.problem, offline: s.offline}
}

func (a *app) offersStop() bool {
	return a.runs.stoppable() && !a.runs.stopping() && !a.status.stopping()
}

// The stop key clears a draft first, except while the files of a
// steering message are being read and the text is still in the editor.
func (a *app) cancelClearsDraft() bool {
	return !a.composer.vacant() && !a.runs.preparingSteer()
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

// Keep notices, live controls and unfinished plans beside the composer.
func (a *app) completionFollowsReply() bool {
	if a.status.offline || a.status.outcome().Kind != runoutcome.Completed {
		return false
	}
	_, noticed := a.status.said(a.search.bar.Alive())
	return !noticed && a.shellPicker.running() == 0 && a.activity.stoppedAt() == ""
}

// A kept query or a bare editor leaves no border for reading feedback.
func (a *app) readingStatus() string {
	label := a.prompt.notice.receipt
	if label == "" || a.search.bar.Alive() || a.status.offline || a.activity.stoppedAt() != "" {
		return ""
	}
	if _, noticed := a.status.said(false); noticed {
		return ""
	}
	// With an empty draft the one-row reading strip survives even here.
	bare := densityForShell(a.loop.Size()).usesMinimalPrompt() && a.prompt.readingRows() != 1
	if bare || a.transcript.search.Query() != "" {
		return label
	}
	return ""
}

// Run controls keep their place on the right, even during brief feedback.
func (a *app) statusRow() scene.Element {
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
		current := a.runs.session
		return current.cancelCondition() != "" &&
			!a.runs.stopping() && !a.operations.Active(inputPreparationOperation)
	}
	type keyControl struct {
		statusControl
		line text.Line
	}
	// keys stand at the right end. The state keeps some cells beside each.
	keys := func(width int) (placed []keyControl, room int) {
		room = width
		place := func(hint keyHint, state int, target statusTarget) bool {
			line := hint.line(a.status.theme)
			used := line.Width()
			gap := min(controlGap, room-used-state)
			if used == 0 || gap < 2 {
				return false
			}
			target.session = a.lifecycle.state.context
			placed = append(placed, keyControl{statusControl{target, grid.Area(room-used, 0, used, 1)}, line})
			room -= used + gap
			return true
		}
		current := a.runs.session
		if a.offersStop() {
			stop := statusTarget{action: cancelRun, run: current.runID(), condition: current.cancelCondition()}
			const minimumState = 10
			shownKey := false
			if key := firstKey(a.keys.application, cancelRun); key != "" && !a.cancelClearsDraft() {
				shownKey = place(keyHint{key: key, label: "stop"}, minimumState, stop)
			}
			if !shownKey && a.settings.UI.Mouse && canStop() {
				place(keyHint{label: "[stop]"}, minimumState, stop)
			}
		}
		if a.runs.stoppable() && !a.prompts.parked() {
			if entry := a.transcript.liveEntry(); entry != nil {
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
			edge := width
			for _, key := range placed {
				edge = key.area.Min.X
				key.line.Draw(frame.View, key.area.Min.X, 0)
				controls = append(controls, key.statusControl)
			}
			receipt := a.readingStatus()
			atEnd := a.transcript.endOffset <= 0
			right := edge - text.Width(receipt)
			if receipt != "" && !a.status.live() {
				// Only optional detail may give way to the confirmation.
				available := right - 2
				if edge < width {
					available -= 2
				}
				if available > 0 && a.status.runState(available, atEnd).Width() <= available {
					room = min(room, available)
				}
			}
			used, cost := a.status.draw(frame.View, room, finding(), atEnd)
			if receipt != "" && right-used >= 2 {
				if edge < width {
					right -= min(controlGap, (right-used)/2)
				}
				frame.Text(right, 0, receipt, a.status.theme.Muted)
			}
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
				current := a.runs.session
				if target.run == current.runID() && target.condition == current.cancelCondition() && canStop() {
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
	latest := s.notice.current()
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
		n := status.Width()
		if n > width && status.Elapsed != "" {
			status.Elapsed = ""
			n = status.Width()
		}
		used = min(width, n+1)
		status.Draw(view.Sub(grid.Area(0, 0, used, 1)))
		if label := runningDescendantsLabel(s.session.RunningDescendants()); label != "" && used+controlGap+text.Width(label) <= width {
			used += controlGap + view.Text(used+controlGap, 0, label, s.theme.Subtle)
		}
	case atEnd && (s.outcome().Unanswered() || s.phase == statusFailed):
	default:
		used = s.runState(width, atEnd).Truncate(width, ellipsis).Draw(view, 0, 0)
		if !atEnd {
			break
		}
		if summary := s.usageSummary(); summary != "" && used > 0 && used+2+text.Width(summary) <= width {
			cost = grid.Area(used+2, 0, text.Width(summary), 1)
			view.Text(cost.Min.X, 0, summary, s.theme.Subtle)
			used = cost.Max.X
		}
	}
	return used, cost
}

func (s *statusView) runState(width int, atEnd bool) text.Line {
	outcome := s.outcome()
	label := statusLineText(s.doing)
	if s.phase == statusSettled {
		label = cmp.Or(conversation.Ending(outcome.Kind), idleActivity)
		if latest := "Latest run " + label; !atEnd && outcome.Kind != "" && statusTextColumn+text.Width(latest) <= width {
			label = latest
		}
	} else if label == statusWaitingForAnswers && statusTextColumn+text.Width(label) > width {
		label = "waiting"
	}
	var state text.Line
	switch outcome.Kind {
	case runoutcome.Completed:
		state = append(text.Of(s.theme.Glyphs.Taken+" ", s.theme.Success), text.Of(label, s.theme.Muted)...)
	case runoutcome.Canceled, runoutcome.TimedOut:
		state = text.Of(s.theme.Glyphs.Free+" "+label, outcomeStyle(s.theme, outcome.Kind))
	case runoutcome.Failed, runoutcome.Lost:
		state = text.Of("! "+label, s.theme.Danger)
	default:
		if s.phase == statusFailed {
			return text.Of("! "+label, s.theme.Danger)
		} else if label == idleActivity {
			return nil
		}
		return text.Of("  "+label, s.theme.Muted)
	}
	if !atEnd {
		return state
	}
	run, _ := s.session.currentRun()
	active, err := conversation.ActiveDuration(run)
	if err != nil {
		return text.Of(err.Error(), s.theme.Danger)
	}
	if active > 0 {
		duration := text.Of("  "+format.Duration(active), s.theme.Subtle)
		if state.Width()+duration.Width() <= width {
			state = append(state, duration...)
		}
	}
	return state
}

func (s *statusView) usageSummary() string {
	run, _ := s.session.currentRun()
	usage := run.Usage
	if s.phase != statusSettled || usage.Cost == nil {
		return ""
	}
	cost := format.Cost(*usage.Cost)
	if usage.Priced < usage.Calls {
		cost += " " + format.Partial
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
	label := options.Provider + "/" + options.Model
	if options.ReasoningEffort != "" {
		label += " · reasoning " + options.ReasoningEffort
	}
	return label
}

// A truncated provider prefix can look the same for every model it serves.
// Keep the model ID intact even when it contains its own slashes.
type modelCaption struct {
	full, compact string
}

func composerModel(options authoring.RunOptions, missing string) modelCaption {
	if missing != "" {
		return modelCaption{full: notConnected(missing), compact: "Not connected"}
	}
	return modelCaption{full: modelLabel(options), compact: options.Model}
}

func (m modelCaption) fit(width int) string {
	if text.Width(m.full) <= width {
		return m.full
	}
	if text.Width(m.compact) <= width {
		return m.compact
	}
	return ""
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

func (s *statusView) settled() {
	if s.phase == statusActive {
		s.dropReadNotice()
	}
	s.elapsed = ""
	s.phase = statusSettled
	s.doing = ""
}

func (s *statusView) outcome() conversation.Outcome {
	if s.phase != statusSettled {
		return conversation.Outcome{}
	}
	return s.session.outcome()
}

func outcomeWarning(outcome conversation.Outcome) string {
	if outcome.Kind == runoutcome.Failed || outcome.Kind == runoutcome.Lost {
		return outcomeSummary(outcome)
	}
	return ""
}

func (s *statusView) beginRun(label string) {
	s.elapsed = ""
	s.active(label)
}

func (s *statusView) active(label string) {
	s.doing = label
	s.phase = statusActive
}

func (s *statusView) stopping() bool { return s.phase == statusActive && s.doing == statusStopping }

// note replaces the state of the Run. Anything else the user asked for tells
// about itself.
func (s *statusView) note(label string) {
	s.doing, s.notice = label, notice{}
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
	s.elapsed = ""
	s.phase = statusFailed
	if busy {
		s.phase = statusActive
	}
}
