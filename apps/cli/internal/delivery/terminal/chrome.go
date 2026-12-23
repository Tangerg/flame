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
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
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
	activityGutter           = 2
	activityLabelGap         = 2
)

const (
	headerMinWidth   = 32
	activityMinWidth = 28
	activityMaxRows  = 6
)

type sessionHeader struct {
	theme   kit.Theme
	glyphs  kit.Glyphs
	session conversation.Session
	goal    *protocol.Goal
	changes []workspace.Change
}

func newSessionHeader(theme kit.Theme, glyphs kit.Glyphs, session conversation.Session) *sessionHeader {
	return &sessionHeader{theme: theme, glyphs: glyphs, session: session}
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

func (s *sessionHeader) draw(view grid.View, turn turnChoice) (shown headerFrame) {
	width, height := view.Size()
	if width < headerMinWidth || height <= 0 {
		return
	}
	if height > 1 {
		s.drawGoal(view.Sub(grid.Area(0, 1, width, 1)))
	}
	identity := shortIdentity(s.session.ID)
	var changes string
	if len(s.changes) > 0 {
		changes = countedNoun(len(s.changes), "change")
	}
	available := width
	if used := text.Width(joinStatusLabels(changes, identity)); identity != "" && used+headerMinWidth <= width {
		available -= text.Width(identity)
		view.Text(available, 0, identity, s.theme.Subtle)
		available -= 2
	}
	if used := text.Width(changes); used > 0 && used+headerMinWidth <= available {
		available -= used
		view.Text(available, 0, changes, s.theme.Muted)
		shown.changes = grid.Area(available, 0, used, 1)
		available -= 2
	}
	if turn.id != 0 {
		first, _, _ := strings.Cut(strings.TrimSpace(turn.source), "\n")
		label := text.Of(s.glyphs.Ascending+" You  ", s.theme.Accent)
		label = append(label, text.Of(statusLineText(first), s.theme.Strong)...)
		used := label.Truncate(available, s.glyphs.Ellipsis).Draw(view, 0, 0)
		shown.pin = grid.Area(0, 0, used, 1)
		shown.origin = turn.origin
		return
	}
	gap := "  " + s.glyphs.Bullet + "  "
	title := text.Of("Flame", s.theme.Accent)
	if name := statusLineText(s.session.Title); name != "" {
		// A session title can contain most of the opening prompt. Leave room
		// for the workspace even before the session has a shorter name.
		title = append(title, text.Of("  "+name, s.theme.Text)...)
		title = title.Truncate(min(available, max(headerMinWidth, available/2)), s.glyphs.Ellipsis)
	}
	workspace := statusLineText(displayWorkspace(s.session.Workspace))
	if title.Width()+text.Width(gap)+text.Width(workspace) > available {
		short := s.session.Workspace
		leaf := path.Base(strings.ReplaceAll(short.Path, "\\", "/"))
		if leaf != "." && leaf != "/" && leaf != short.Path {
			short.Path = s.glyphs.Ellipsis + "/" + leaf
			workspace = statusLineText(displayWorkspace(short))
		}
	}
	used := title.Draw(view, 0, 0)
	if remaining := available - used - text.Width(gap); remaining > text.Width(s.glyphs.Ellipsis) {
		used += view.Text(used, 0, gap, s.theme.Subtle)
		text.Of(workspace, s.theme.Muted).Truncate(remaining, s.glyphs.Ellipsis).Draw(view, used, 0)
	}
	return shown
}

func (s *sessionHeader) drawGoal(view grid.View) {
	if s.goal == nil {
		return
	}
	width, _ := view.Size()
	state := string(s.goal.Status)
	prefix := "[Goal: " + state + "]"
	style := s.theme.Accent
	switch s.goal.Status {
	case protocol.GoalPaused:
		style = s.theme.Warning
	case protocol.GoalBlocked:
		style = s.theme.Danger
	case protocol.GoalActive, protocol.GoalCompleting:
	}
	right := goalUsageLabel(s.goal.Used)
	rightWidth := text.Width(right)
	available := width
	if rightWidth > 0 && rightWidth < width {
		view.Text(width-rightWidth, 0, right, s.theme.Subtle)
		available -= rightWidth + 2
	}
	if available <= 0 {
		return
	}
	x := text.Of(prefix, style).Truncate(available, s.glyphs.Ellipsis).Draw(view, 0, 0)
	remaining := available - x
	if remaining > 2 {
		text.Of(s.goal.Objective, s.theme.Muted).Truncate(remaining-2, s.glyphs.Ellipsis).Draw(view, x+2, 0)
	}
}

func goalUsageLabel(used protocol.GoalUsage) string {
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
		parts = append(parts, cost.Currency+" "+cost.Amount)
	} else if used.Runs != "0" {
		parts = append(parts, costUnavailable)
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
	glyphs kit.Glyphs
	items  []protocol.PlanStep
	reader *readerSurface
	plan   readerQuery
}

func newActivityView(theme kit.Theme, glyphs kit.Glyphs) *activityView {
	return &activityView{theme: theme, glyphs: glyphs}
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
	doc := readerDocument{Title: "Session plan", Detail: fmt.Sprintf("%d/%d completed", done, len(a.items))}
	for i, item := range a.items {
		mark, status, _ := a.stepStyle(item.Status)
		doc.Sections = append(doc.Sections, toolSection{
			Title: fmt.Sprintf("%s Step %d · %s", mark, i+1, status), Text: item.Description, Style: toolSectionParagraph,
		})
	}
	return doc
}

func (a *activityView) stepStyle(status protocol.PlanStatus) (string, string, grid.Style) {
	switch status {
	case protocol.PlanStatusInProgress:
		return a.glyphs.Marker, "active", a.theme.Accent
	case protocol.PlanStatusCompleted:
		return a.glyphs.Taken, "done", a.theme.Success
	default:
		return a.glyphs.Free, "pending", a.theme.Muted
	}
}

func (a *activityView) HeightForWidth(width int) int {
	if len(a.items) == 0 || width < activityMinWidth {
		return 0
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
	header := a.glyphs.Expanded + " Plan"
	view.Text(0, 0, header, a.theme.Heading)
	progress := fmt.Sprintf("%d/%d", done, len(a.items))
	if active >= 0 {
		progress = fmt.Sprintf("step %d/%d", active+1, len(a.items))
	}
	if progressWidth := text.Width(progress); progressWidth+text.Width(header)+2 <= width {
		view.Text(width-progressWidth, 0, progress, a.theme.Subtle)
		if barWidth := min(width-progressWidth-text.Width(header)-4, 16); barWidth >= 4 {
			bar := kit.Progress{Theme: a.theme, Glyphs: a.glyphs, Done: done, Total: len(a.items)}
			bar.Draw(view.Sub(grid.Area(width-progressWidth-barWidth-2, 0, barWidth, 1)))
		}
	}

	capacity := height - 1
	start, end := centeredWindow(len(a.items), capacity, active)
	for row, index := 1, start; row < height && index < end; row, index = row+1, index+1 {
		item := a.items[index]
		mark, label, style := a.stepStyle(item.Status)
		view.Text(0, row, a.glyphs.Vertical.String(), a.theme.Divider)
		labelWidth := text.Width(label)
		x := activityGutter + view.Text(activityGutter, row, mark+" ", style)
		contentWidth := max(width-labelWidth-x-activityLabelGap, 1)
		text.Of(item.Description, style).Truncate(contentWidth, a.glyphs.Ellipsis).Draw(view, x, row)
		if labelWidth+activityGutter+activityLabelGap < width {
			view.Text(width-labelWidth, row, label, style)
		}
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
	glyphs             kit.Glyphs
	doing              string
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

func newStatusView(theme kit.Theme, glyphs kit.Glyphs) *statusView {
	return &statusView{theme: theme, glyphs: glyphs, doing: idleActivity}
}

func (s *statusView) Reset() {
	*s = statusView{theme: s.theme, glyphs: s.glyphs, doing: idleActivity, problem: s.problem}
}

func (a *app) liveOutputLabel(entry *transcriptEntry, room int) string {
	key := firstKey(a.keys.application, showLiveOutput)
	if !a.settings.UI.Mouse {
		if key == "" {
			return ""
		}
		return key + " live"
	}
	link := "[live]"
	if _, tool := entry.content.(*toolBlock); tool {
		link = "[" + countedNoun(len(a.transcript.tools), "tool") + "]"
		if key != "" {
			key += " live"
		}
	}
	if key != "" && text.Width(key+" "+link) <= room {
		return key + " " + link
	}
	return link
}

func (a *app) statusPanel() scene.Element {
	type statusFrame struct {
		session           *sessionContextLease
		run, condition    string
		entry             *transcriptEntry
		stop, live, usage image.Rectangle
		shells            image.Rectangle
	}
	var shown scene.Snapshot[statusFrame]
	canStop := func() bool {
		current := a.runs.conversation()
		return current.Phase() == conversation.Running && current.CancelCondition() != "" && a.runs.following() &&
			!a.runs.cancelPending() && !a.prompts.answering() && !a.operations.Active(inputPreparationOperation)
	}
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			w, _ := frame.Size()
			panel := statusFrame{session: a.lifecycle.state.context}
			current := a.runs.conversation()
			if w >= 24 && current.Busy() && !a.prompts.parked() {
				panel.run, panel.condition = current.RunID(), current.CancelCondition()
				if a.settings.UI.Mouse && canStop() {
					const label = "[stop]"
					panel.stop = grid.Area(w-len(label), 0, len(label), 1)
					frame.Text(panel.stop.Min.X, 0, label, a.status.theme.Danger)
					w = panel.stop.Min.X - 2
				}
				if entry := a.transcript.liveEntry(); entry != nil {
					link := a.liveOutputLabel(entry, w-24)
					if size := text.Width(link); size > 0 && w >= size+24 {
						panel.entry = entry
						panel.live = grid.Area(w-size, 0, size, 1)
						frame.Text(panel.live.Min.X, 0, link, a.status.theme.Accent)
						w = panel.live.Min.X - 2
					}
				}
			}
			if running := a.shellPicker.running(); running > 0 {
				label := "[" + countedNoun(running, "shell") + "]"
				if w >= len(label)+24 {
					panel.shells = grid.Area(w-len(label), 0, len(label), 1)
					frame.Text(panel.shells.Min.X, 0, label, a.status.theme.Info)
					w = panel.shells.Min.X - 2
				}
			}
			panel.usage = a.status.draw(frame.View.Sub(grid.Area(0, 0, w, 1)), a.search.bar.Alive())
			shown.Stage(frame, panel)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			panel, ok := event.Read(&shown)
			if !ok || !a.lifecycle.state.context.current(panel.session) || a.prompts.parked() {
				return event.Result(true)
			}
			if mouse.Pos.In(panel.shells) {
				a.showShells()
				return event.Result(true)
			}
			if mouse.Pos.In(panel.usage) {
				a.runCommand("usage", "", func() {})
				return event.Result(true)
			}
			// A queued turn may have started since these buttons were drawn.
			current := a.runs.conversation()
			if panel.run == current.RunID() && panel.condition == current.CancelCondition() {
				switch {
				case mouse.Pos.In(panel.stop) && canStop():
					a.runs.cancel()
				case mouse.Pos.In(panel.live):
					if entry := a.transcript.liveEntry(); entry == panel.entry {
						a.readEntry(entry, readerOutput)
					}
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
		kit.Label{Text: statusLineText(s.problem), Style: s.theme.Danger, Ellipsis: s.glyphs.Ellipsis}.Draw(view)
		return image.Rectangle{}
	}
	if s.phase == statusActive {
		status := s.status
		status.Theme, status.Glyphs = s.theme, s.glyphs
		status.Label, status.Elapsed = statusLineText(s.doing), s.elapsed
		space := width - status.Width() - 2
		descendants := runningDescendantsLabel(s.glyphs, s.runningDescendants)
		context := contextLabel(s.contextTokens)
		var tokens string
		if s.usage.Tokens.Input != "" || s.usage.Tokens.Output != "" {
			tokens = compactUsageLabel(s.usage, s.glyphs)
		}
		right := joinStatusLabels(descendants, context, tokens)
		if text.Width(right) > space {
			right = joinStatusLabels(descendants, context)
		}
		if text.Width(right) > space {
			right = descendants
		}
		rightWidth := text.Width(right)
		if right == "" || rightWidth > space {
			status.Draw(view)
			return image.Rectangle{}
		}
		status.Draw(view.Sub(grid.Area(0, 0, width-rightWidth-2, 1)))
		view.Text(width-rightWidth, 0, right, s.theme.Muted)
		start := width - rightWidth
		if descendants != "" {
			start += text.Width(descendants) + 2
		}
		return grid.Area(start, 0, max(0, width-start), 1)
	}
	style := outcomeStyle(s.theme, s.outcome.Kind)
	if s.phase == statusFailed {
		style = s.theme.Danger
	}
	left := statusLineText(s.doing)
	switch s.outcome.Kind {
	case runoutcome.Completed:
		left = s.glyphs.Taken + " " + left
	case runoutcome.Canceled, runoutcome.TimedOut:
		left = s.glyphs.Free + " " + left
	case runoutcome.Failed, runoutcome.Lost:
		left = "! " + left
	default:
		// The search bar replaces idle notices, including the last query's count.
		if finding && s.phase == statusIdle {
			left = ""
		}
	}
	tokens, context := compactUsageLabel(s.usage, s.glyphs), contextLabel(s.contextTokens)
	var cost, elapsed string
	if amount := s.usage.Tokens.Cost; amount != nil {
		cost = amount.Currency + " " + amount.Amount
	}
	if s.usage.Duration > 0 {
		elapsed = format.Duration(s.usage.Duration)
	}
	// Keep the result legible in narrow panes. The usage reader retains the
	// exact cost even when the summary no longer has room for it.
	space := min(width/2, width-text.Width(left)-2)
	var right string
	for _, detail := range []string{
		joinStatusLabels(context, tokens, cost, elapsed), joinStatusLabels(context, tokens, elapsed),
		joinStatusLabels(tokens, elapsed), tokens,
	} {
		if text.Width(detail) <= space {
			right = detail
			break
		}
	}
	kit.Split{Start: text.Of(left, style), End: text.Of(right, s.theme.Muted), Gap: 2, Ellipsis: s.glyphs.Ellipsis}.Draw(view)
	used := text.Width(right)
	return grid.Area(width-used, 0, used, 1)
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
	return "ctx " + compactTokens(contextTokens)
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
		return outcome.Explanation()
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
	case runoutcome.Failed:
		if problem := outcome.Problem; problem != nil && problem.Code == protocol.ProblemProviderRejected {
			return "model call failed · see /status"
		}
		return "failed: " + outcome.Explanation()
	case runoutcome.Lost:
		return "lost: " + outcome.Explanation()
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
	s.doing = label
	s.outcome = conversation.Outcome{}
	s.phase = statusActive
}

func (s *statusView) note(label string) {
	s.doing = label
	s.outcome = conversation.Outcome{}
	s.phase = statusIdle
}

func (s *statusView) fail(detail string, busy bool) {
	s.doing = "client failed: " + detail
	s.outcome = conversation.Outcome{}
	s.elapsed = ""
	s.phase = statusFailed
	if busy {
		s.phase = statusActive
	}
}
