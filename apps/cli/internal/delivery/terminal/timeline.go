package terminal

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const forkRun keymap.Action = "fork-run"

const timelineDialogHeight = 20

type timelineEntry struct {
	Run          conversation.Run
	RootPosition int
	RootTotal    int
	Depth        int
}

type timelinePane struct {
	group  *scene.Group
	theme  kit.Theme
	glyphs kit.Glyphs
	picker *picker[timelineEntry]
	keys   keymap.Map
	fork   func(timelineEntry)
	live   bool
}

func newTimelinePane(theme kit.Theme, glyphs kit.Glyphs, jump func(timelineEntry), fork func(timelineEntry)) *timelinePane {
	pane := &timelinePane{theme: theme, glyphs: glyphs, fork: fork}
	pane.keys.Bind(forkRun, input.Alt.Rune('f'))
	pane.keys.SetPressOnly(forkRun, true)
	pane.picker = newPicker(theme, glyphs, pickerConfig[timelineEntry]{
		placeholder: "search runs",
		label: func(entry timelineEntry) string {
			if entry.Depth > 0 {
				return strings.Repeat("  ", entry.Depth-1) + glyphs.Bullet + " Subagent · " + shortIdentity(entry.Run.ID)
			}
			return fmt.Sprintf("Run %d of %d · %s", entry.RootPosition, entry.RootTotal, shortIdentity(entry.Run.ID))
		},
		detail: func(entry timelineEntry) string {
			detail := cmp.Or(string(entry.Run.Outcome.Kind), string(entry.Run.Status))
			if entry.Run.Model != "" {
				detail = entry.Run.Model + format.Separator + detail
			}
			if entry.Depth > 0 {
				detail += " · parent " + shortIdentity(entry.Run.Lineage.ParentRunID())
			}
			return detail
		},
		same:   func(a, b timelineEntry) bool { return a.Run.ID == b.Run.ID },
		choose: jump,
	})
	pane.picker.hint = "runs"
	return pane
}

func (t *timelinePane) SetRuns(runs []conversation.Run) {
	t.picker.Reset()
	t.picker.SetItems(buildTimelineEntries(runs))
}

func (t *timelinePane) RefreshRuns(runs []conversation.Run) {
	t.picker.SetItems(buildTimelineEntries(runs))
}

func (t *timelinePane) SetLive(live bool) { t.live = live }

func buildTimelineEntries(runs []conversation.Run) []timelineEntry {
	children := make(map[string][]conversation.Run)
	var roots []conversation.Run
	for _, run := range runs {
		if run.Lineage.IsRoot() {
			roots = append(roots, run)
		} else {
			children[run.Lineage.ParentRunID()] = append(children[run.Lineage.ParentRunID()], run)
		}
	}
	entries := make([]timelineEntry, 0, len(runs))
	for index := len(roots) - 1; index >= 0; index-- {
		root := roots[index]
		entries = append(entries, timelineEntry{
			Run: root.Clone(), RootPosition: index + 1, RootTotal: len(roots),
		})
		appendTimelineDescendants(&entries, children, root.ID, index+1, len(roots), 1)
	}
	return entries
}

func appendTimelineDescendants(
	entries *[]timelineEntry,
	children map[string][]conversation.Run,
	parentID string,
	rootPosition, rootTotal, depth int,
) {
	for _, child := range children[parentID] {
		*entries = append(*entries, timelineEntry{
			Run: child.Clone(), RootPosition: rootPosition, RootTotal: rootTotal, Depth: depth,
		})
		appendTimelineDescendants(entries, children, child.ID, rootPosition, rootTotal, depth+1)
	}
}

func (t *timelinePane) Element() scene.Element {
	if t.group == nil {
		footer := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			hint := "enter view run output"
			if t.live {
				hint = "live run tree · " + hint
			} else {
				hint += " · " + firstKey(&t.keys, forkRun) + " fork from run"
			}
			kit.Label{Text: hint + " · esc close", Style: t.theme.Subtle, Ellipsis: t.glyphs.Ellipsis}.Draw(frame.View)
		}})
		t.group = scene.NewGroup(scene.GroupConfig{
			Axis:  layout.Down,
			Items: []scene.Item{{Element: t.picker.Element(), Size: layout.Flex(1)}, {Element: footer, Size: layout.Fixed(1)}},
			Element: scene.ElementConfig{
				Measure: layout.MeasureRows(func(int) int { return pickerRows(t.picker.Filter().Len()) + 1 }),
				Preview: func(event scene.Event) scene.EventResult { return scene.EventResult{Consumed: t.Handle(event.Input())} },
			},
		})
	}
	return t.group.Element()
}

func (t *timelinePane) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok {
		return false
	}
	var matcher keymap.Matcher
	_, handled := matcher.Handle(&t.keys, key, nil, func(keymap.Action) bool {
		if entry, visible := t.picker.Filter().PresentedCurrent(); visible && !t.live {
			t.fork(entry)
		}
		return true
	})
	return handled
}

type timelineDialog struct {
	pane   *timelinePane
	dialog *base.Dialog
	runs   []conversation.Run
}

func newTimelineDialog(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, jump, fork func(timelineEntry)) *timelineDialog {
	t := &timelineDialog{}
	chosen := func(act func(timelineEntry)) func(timelineEntry) {
		return func(entry timelineEntry) {
			if t.dialog.Open() {
				act(entry)
			}
		}
	}
	t.pane = newTimelinePane(theme, glyphs, chosen(jump), chosen(fork))
	t.dialog = stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Current session timeline",
			Content: t.pane.Element(),
			Dismissed: func() {
				t.runs = nil
				t.pane.SetRuns(nil)
			},
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Where:  layout.Placement{Width: standardDialogWidth, Height: timelineDialogHeight},
		Fit:    true,
	})
	return t
}

func (t *timelineDialog) show(runs []conversation.Run, live bool) {
	t.runs = runs
	t.pane.SetLive(live)
	t.pane.SetRuns(runs)
	t.dialog.Show()
}

func (t *timelineDialog) refresh(runs []conversation.Run, live bool) {
	if !t.dialog.Open() {
		return
	}
	positions := make(map[string]int, len(t.runs))
	for position, run := range t.runs {
		positions[run.ID] = position
	}
	for _, run := range runs {
		if position, found := positions[run.ID]; found {
			t.runs[position] = run
		} else {
			t.runs = append(t.runs, run)
		}
	}
	t.pane.SetLive(live)
	t.pane.RefreshRuns(t.runs)
}

func (a *app) buildTimeline(theme kit.Theme, glyphs kit.Glyphs) {
	a.timeline = newTimelineDialog(&a.stack, theme, glyphs,
		func(entry timelineEntry) {
			a.timeline.dialog.Dismiss()
			if entry.Run.Status != protocol.RunStatusFinished && a.transcript.JumpToRun(entry.Run.ID) {
				if err := a.shell.FocusTranscript(); err != nil {
					a.message("could not focus the transcript: " + err.Error())
				}
				return
			}
			a.showSavedRunTranscript(entry.Run)
		},
		func(entry timelineEntry) {
			if a.runs.blocksAdmission() {
				a.message("finish or cancel the current run before forking")
				return
			}
			a.timeline.dialog.Dismiss()
			a.lifecycle.forkSessionFromRun(entry.Run.ID)
		},
	)
}

func (a *app) ShowTimeline() {
	sessionID := a.lifecycle.state.current.ID
	if !a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) ([]conversation.Run, error) {
			return a.runtime.ReadSessionRuns(ctx, sessionID)
		},
		func(runs []conversation.Run, err error) {
			if err != nil {
				a.message("could not read the session timeline: " + err.Error())
				return
			}
			if len(runs) == 0 {
				a.message("the current session has no runs")
				return
			}
			a.timeline.show(runs, a.runs.blocksAdmission())
		},
	) {
		a.message(sessionOutputOperation.busy().Error())
	}
}

func (a *app) refreshOpenTimeline() {
	a.timeline.refresh(a.runs.conversation().Runs(), a.runs.blocksAdmission())
}

const shortIdentityLength = 12

func shortIdentity(identity string) string {
	identity = strings.TrimSpace(identity)
	if len(identity) <= shortIdentityLength {
		return identity
	}
	return identity[:shortIdentityLength]
}
