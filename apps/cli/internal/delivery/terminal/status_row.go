package terminal

import (
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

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

type statusKey struct {
	statusControl
	line text.Line
}

// Run controls keep their place on the right, even during brief feedback.
func (a *app) statusRow() scene.Element {
	var shown scene.Snapshot[[]statusControl]
	return scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(func(width int) int {
			_, room := a.statusKeys(width)
			return a.status.rows(width, room, a.search.bar.Alive())
		}),
		Paint: func(frame scene.Frame) { shown.Stage(frame, a.drawStatusRow(frame.View)) },
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			target, _ := event.Read(&shown, func(controls []statusControl) statusTarget {
				for _, shown := range controls {
					if mouse.Pos.In(shown.area) {
						return shown.statusTarget
					}
				}
				return statusTarget{}
			})
			if a.session.context.current(target.session) {
				a.followStatusTarget(target)
			}
			return event.Result(true)
		},
	})
}

// statusKeys stand at the right end. The state keeps some cells beside each.
func (a *app) statusKeys(width int) (placed []statusKey, room int) {
	room = width
	place := func(hint control.Hint, state int, target statusTarget) bool {
		line := hint.Line(a.status.theme)
		used := line.Width()
		gap := min(control.HintGap, room-used-state)
		if used == 0 || gap < 2 {
			return false
		}
		target.session = a.session.context
		placed = append(placed, statusKey{statusControl{target, grid.Area(room-used, 0, used, 1)}, line})
		room -= used + gap
		return true
	}
	if a.offersStop() {
		current := a.runs.session
		stop := statusTarget{action: cancelRun, run: current.runID(), condition: current.cancelCondition()}
		const minimumState = 10
		shownKey := false
		if key := control.FirstKey(a.keys.application, cancelRun); key != "" && !a.cancelClearsDraft() {
			shownKey = place(control.Hint{Key: key, Label: "stop"}, minimumState, stop)
		}
		if !shownKey && a.settings.UI.Mouse && a.canStop() {
			place(control.Hint{Label: "[stop]"}, minimumState, stop)
		}
	}
	if a.runs.stoppable() && !a.prompts.parked() {
		if entry := a.transcript.liveEntry(); entry != nil {
			place(a.liveControl(), 24, statusTarget{action: showLiveOutput, entry: entry})
		}
	}
	if running := a.shellPicker.running(); running > 0 {
		place(control.Hint{Label: "[" + countedNoun(running, "shell") + "]"}, 24, statusTarget{action: openShells})
	}
	return placed, room
}

func (a *app) drawStatusRow(view grid.View) []statusControl {
	var controls []statusControl
	add := func(area image.Rectangle, action keymap.Action) {
		controls = append(controls, statusControl{statusTarget{session: a.session.context, action: action}, area})
	}
	width, _ := view.Size()
	placed, room := a.statusKeys(width)
	edge := width
	for _, key := range placed {
		edge = key.area.Min.X
		key.line.Draw(view, key.area.Min.X, 0)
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
	finding := a.search.bar.Alive()
	used, cost := a.status.draw(view, room, finding, atEnd)
	if receipt != "" && right-used >= 2 {
		if edge < width {
			right -= min(control.HintGap, (right-used)/2)
		}
		view.Text(right, 0, receipt, a.status.theme.Muted)
	}
	add(cost, openUsage)
	if stopped := a.activity.stoppedAt(); stopped != "" && !finding && !a.shell.sidebar.visible(image.Pt(a.loop.Size())) {
		at := statusTextColumn
		if used > 0 {
			at = used + control.HintGap
		}
		line := text.Of(stopped, a.status.theme.Muted).Truncate(max(room-at, 0), a.status.theme.Glyphs.Ellipsis)
		add(grid.Area(at, 0, line.Draw(view, at, 0), 1), showPlan)
	}
	return controls
}

func (a *app) followStatusTarget(target statusTarget) {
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
		if target.run == current.runID() && target.condition == current.cancelCondition() && a.canStop() {
			a.runs.cancel()
		}
	case showLiveOutput:
		if entry := a.transcript.liveEntry(); entry == target.entry {
			a.readEntry(entry, readerOutput)
		}
	}
}
