package terminal

import (
	"fmt"
	"image"
	"path"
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
	contentGutter            = 2
)

const (
	headerMinWidth   = 32
	activityMinWidth = 28
	activityMaxRows  = 6
)

type sessionHeader struct {
	theme   kit.Theme
	session conversation.Session
	goal    *protocol.Goal
	changes []workspace.Change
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

func (s *sessionHeader) SetWorkspaceChanges(changes []workspace.Change) {
	s.changes = changes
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
}

// column is the width of the transcript below. A pinned prompt keeps the look
// and the column it has there, so it never reads as the reply's first line. While
// a Run waits for a decision, only that decision lets the Goal go on.
func (s *sessionHeader) draw(view grid.View, turn turnChoice, column int, deciding bool) (shown headerFrame) {
	width, height := view.Size()
	if width < headerMinWidth || height <= 0 {
		return
	}
	if height > 1 {
		s.drawGoal(view.Sub(grid.Area(0, 1, width, 1)), deciding)
	}
	theme := s.theme
	if turn.id != 0 {
		width = min(column, width) - contentGutter
		view = view.Sub(grid.Area(contentGutter, 0, width, 1))
		view.Fill(view.Bounds(), theme.Sunken)
		theme = onSurface(theme, theme.Sunken)
	}
	available := width
	if len(s.changes) > 0 {
		changes := countedNoun(len(s.changes), "change")
		if used := text.Width(changes); used+headerMinWidth <= width {
			available -= used
			view.Text(available, 0, changes, theme.Muted)
			shown.changes = grid.Area(available, 0, used, 1)
			available -= 2
		}
	}
	if turn.id != 0 {
		first, _, _ := strings.Cut(strings.TrimSpace(turn.source), "\n")
		label := append(text.Of(s.theme.Glyphs.Ascending+" ", theme.Accent), text.Of(statusLineText(first), theme.Text)...)
		label.Truncate(available, s.theme.Glyphs.Ellipsis).Draw(view, 0, 0)
		pinned := image.Pt(contentGutter, 0)
		shown.pin, shown.changes = grid.Area(0, 0, available, 1).Add(pinned), shown.changes.Add(pinned)
		shown.origin = turn.origin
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
	if !usage.Empty() && usage.Tokens.Completeness != protocol.UsageComplete {
		if len(parts) == 0 {
			return "usage " + string(usage.Tokens.Completeness)
		}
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
		a.message("no plan for this session")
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
	if len(a.items) == 0 || width < activityMinWidth {
		return 0
	}
	// A finished plan has nothing left to follow; keep its count within reach.
	if done, _ := activityProgress(a.items); done == len(a.items) {
		return 1
	}
	maximum := activityMaxRows
	if width < narrowActivityWidth {
		maximum = narrowActivityMaxRows
	}
	return min(len(a.items)+1, maximum)
}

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
	append(text.Of("Plan", a.theme.Strong), text.Of("  "+progress, a.theme.Subtle)...).Draw(view, 0, 0)

	capacity := height - 1
	start, end := centeredWindow(len(a.items), capacity, active)
	for row, index := 1, start; row < height && index < end; row, index = row+1, index+1 {
		item := a.items[index]
		mark, markStyle := planStepMark(a.theme, item.Status)
		style := a.theme.Muted
		if index == active {
			style = a.theme.Text
		}
		x := contentGutter + view.Text(contentGutter, row, mark+" ", markStyle)
		text.Of(item.Description, style).Truncate(max(width-x, 1), a.theme.Glyphs.Ellipsis).Draw(view, x, row)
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
	notice             string
	problem            string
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
	*s = statusView{theme: s.theme, doing: idleActivity, problem: s.problem}
}

func (a *app) liveOutputLabel() string {
	if key := firstKey(a.keys.application, showLiveOutput); key != "" {
		return key + " live"
	}
	if a.settings.UI.Mouse {
		return "[live]"
	}
	return ""
}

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
	canStop := func() bool {
		current := a.runs.conversation()
		return current.Phase() == conversation.Running && current.CancelCondition() != "" && a.runs.following() &&
			!a.runs.cancelPending() && !a.prompts.answering() && !a.operations.Active(inputPreparationOperation)
	}
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			w, _ := frame.Size()
			var controls []statusControl
			add := func(area image.Rectangle, target statusTarget) {
				target.session = a.lifecycle.state.context
				controls = append(controls, statusControl{target, area})
			}
			place := func(label string, target statusTarget) {
				area := grid.Area(w-text.Width(label), 0, text.Width(label), 1)
				frame.Text(area.Min.X, 0, label, a.status.theme.Muted)
				add(area, target)
				w = area.Min.X - 2
			}
			current := a.runs.conversation()
			if w >= 24 && current.Busy() && !a.prompts.parked() {
				if a.settings.UI.Mouse && canStop() {
					place("[stop]", statusTarget{action: cancelRun, run: current.RunID(), condition: current.CancelCondition()})
				}
				if entry := a.transcript.liveEntry(); entry != nil {
					if link := a.liveOutputLabel(); link != "" && w >= text.Width(link)+24 {
						place(link, statusTarget{action: showLiveOutput, entry: entry})
					}
				}
			}
			if running := a.shellPicker.running(); running > 0 {
				if label := "[" + countedNoun(running, "shell") + "]"; w >= len(label)+24 {
					place(label, statusTarget{action: openShells})
				}
			}
			add(a.status.draw(frame.View.Sub(grid.Area(0, 0, w, 1)), a.search.bar.Alive()), statusTarget{action: openUsage})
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
			if !a.lifecycle.state.context.current(target.session) || a.prompts.parked() {
				return event.Result(true)
			}
			switch target.action {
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

func (s *statusView) draw(view grid.View, finding bool) image.Rectangle {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return image.Rectangle{}
	}
	if s.problem != "" {
		kit.Label{Text: statusLineText(s.problem), Style: s.theme.Danger, Ellipsis: s.theme.Glyphs.Ellipsis}.Draw(view)
		return image.Rectangle{}
	}
	if s.phase == statusActive {
		// Cost waits for the settled turn; context decides whether to steer now.
		summary := contextLabel(s.contextTokens)
		status := s.status
		status.Theme = s.theme
		status.Label, status.Elapsed = statusLineText(s.doing), s.elapsed
		space := width - status.Width() - 3
		descendants := runningDescendantsLabel(s.theme.Glyphs, s.runningDescendants)
		right := joinStatusLabels(descendants, summary)
		if text.Width(right) > space {
			right, summary = descendants, ""
		}
		if text.Width(right) > space {
			right = ""
		}
		available := width
		if right != "" {
			available -= text.Width(right) + 2
			view.Text(available+2, 0, right, s.theme.Muted)
		}
		status.Draw(view.Sub(grid.Area(0, 0, min(available, status.Width()+1), 1)))
		return usageArea(width, summary)
	}
	// The search bar reports its own count, so it replaces notices as well.
	left := s.runState()
	if s.notice != "" && !finding {
		left = text.Of(statusLineText(s.notice), s.theme.Muted)
	}
	// Keep the result legible in narrow panes. The usage reader retains the
	// exact cost even when the summary no longer has room for it.
	summary := s.usageSummary()
	if space := min(width/2, width-left.Width()-2); text.Width(summary) > space {
		summary = contextLabel(s.contextTokens)
		if text.Width(summary) > space {
			summary = ""
		}
	}
	kit.Split{Start: left, End: text.Of(summary, s.theme.Subtle), Gap: 2, Ellipsis: s.theme.Glyphs.Ellipsis}.Draw(view)
	return usageArea(width, summary)
}

func (s *statusView) runState() text.Line {
	label := statusLineText(s.doing)
	var state text.Line
	switch s.outcome.Kind {
	case runoutcome.Completed:
		state = append(text.Of(s.theme.Glyphs.Taken+" ", s.theme.Success), text.Of(label, s.theme.Muted)...)
	case runoutcome.Canceled, runoutcome.TimedOut:
		state = text.Of(s.theme.Glyphs.Free+" "+label, s.theme.Warning)
	case runoutcome.Failed, runoutcome.Lost:
		state = text.Of("! "+label, s.theme.Danger)
	default:
		if s.phase == statusFailed {
			return text.Of(label, s.theme.Danger)
		} else if s.doing == idleActivity {
			return nil
		}
		return text.Of(label, s.theme.Muted)
	}
	if s.usage.Duration > 0 {
		state = append(state, text.Of("  "+format.Duration(s.usage.Duration), s.theme.Subtle)...)
	}
	return state
}

func usageArea(width int, summary string) image.Rectangle {
	used := text.Width(summary)
	return grid.Area(width-used, 0, used, 1)
}

func (s *statusView) usageSummary() string {
	tokens, context := s.usage.Tokens, contextLabel(s.contextTokens)
	if context == "" && tokens.Cost == nil {
		return compactUsageLabel(s.usage, s.theme.Glyphs)
	}
	var cost, completeness string
	if tokens.Cost != nil {
		cost = format.Cost(*tokens.Cost)
	}
	if !s.usage.Empty() && tokens.Completeness != protocol.UsageComplete {
		completeness = string(tokens.Completeness)
	}
	return joinStatusLabels(context, cost, completeness)
}

func outcomeStyle(theme kit.Theme, outcome runoutcome.Kind) grid.Style {
	switch outcome {
	case runoutcome.Completed:
		return theme.Success
	case runoutcome.Canceled, runoutcome.TimedOut:
		return theme.Warning
	case runoutcome.Failed, runoutcome.Lost:
		return theme.Danger
	default:
		return theme.Muted
	}
}

func (s *statusView) setProblem(problem string) { s.problem = strings.TrimSpace(problem) }

func (s *statusView) setRunningDescendants(count int) {
	s.runningDescendants = max(count, 0)
}

func runningDescendantsLabel(glyphs kit.Glyphs, count int) string {
	if count <= 0 {
		return ""
	}
	return glyphs.Bullet + " " + countedNoun(count, "subagent") + " active"
}

func joinStatusLabels(labels ...string) string {
	var joined string
	for _, label := range labels {
		if label == "" {
			continue
		}
		if joined != "" {
			joined += "  "
		}
		joined += label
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
	s.observeRun(run)
	s.outcome, s.elapsed = run.Outcome.Clone(), ""
	s.phase = statusIdle
	s.runningDescendants = 0
	s.doing = outcomeActivity(run.Outcome)
}

func outcomeWarning(outcome conversation.Outcome) string {
	if outcome.Kind == runoutcome.Failed || outcome.Kind == runoutcome.Lost || len(outcome.Unresolved) != 0 {
		return outcomeSummary(outcome)
	}
	return ""
}

func outcomeActivity(outcome conversation.Outcome) string {
	switch outcome.Kind {
	case runoutcome.Completed:
		return "completed"
	case runoutcome.Canceled:
		return "canceled"
	case runoutcome.TimedOut:
		return "timed out"
	case runoutcome.Failed, runoutcome.Lost:
		return string(outcome.Kind)
	default:
		return idleActivity
	}
}

func (s *statusView) beginRun(label string) {
	s.usage = conversation.Usage{}
	s.contextTokens = ""
	s.elapsed = ""
	s.active(label)
}

func (s *statusView) observeRun(run conversation.Run) {
	s.usage = run.Usage.Clone()
	s.contextTokens = run.ContextTokens
}

func (s *statusView) active(label string) {
	s.doing, s.notice = label, ""
	s.outcome = conversation.Outcome{}
	s.phase = statusActive
}

// note replaces the state of the Run. Anything else the user asked for reports
// through notify.
func (s *statusView) note(label string) {
	s.doing, s.notice = label, ""
	s.outcome = conversation.Outcome{}
	s.phase = statusIdle
}

// notify covers the last outcome only until the next key, so that opening a
// picker or renaming a session cannot erase how the turn ended.
func (s *statusView) notify(label string) { s.notice = label }

func (s *statusView) fail(detail string, busy bool) {
	s.doing, s.notice = "client failed: "+detail, ""
	s.outcome = conversation.Outcome{}
	s.elapsed = ""
	s.phase = statusFailed
	if busy {
		s.phase = statusActive
	}
}
