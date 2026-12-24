package terminal

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const forkRun keymap.Action = "fork-run"

const timelineDialogHeight = 20

const goalRoundLabel = "Goal round"

type timelineEntry struct {
	Run    conversation.Run
	Prompt string
	// Previous is the root before this one, or empty for the first.
	Previous string
	Depth    int
}

func (e timelineEntry) label(glyphs kit.Glyphs) string {
	if e.Depth > 0 {
		task := cmp.Or(statusLineText(e.Run.TaskLabel), "Subagent "+shortIdentity(e.Run.ID))
		return strings.Repeat("  ", e.Depth-1) + glyphs.Bullet + " " + task
	}
	if prompt := statusLineText(e.Prompt); prompt != "" {
		return prompt
	}
	if e.Run.GoalID != "" {
		return goalRoundLabel
	}
	return "Run " + shortIdentity(e.Run.ID)
}

func (e timelineEntry) detail() string {
	age := compactRelativeAge(e.Run.CreatedAt)
	if e.Run.Outcome.Kind == runoutcome.Completed {
		return age
	}
	return cmp.Or(string(e.Run.Outcome.Kind), string(e.Run.Status)) + format.Separator + age
}

type timelinePane struct {
	group  *scene.Group
	picker *picker[timelineEntry]
	keys   keymap.Map
	fork   func(timelineEntry)
	live   bool
}

func newTimelinePane(theme kit.Theme, glyphs kit.Glyphs, jump func(timelineEntry), fork func(timelineEntry)) *timelinePane {
	pane := &timelinePane{fork: fork}
	pane.keys.Bind(forkRun, input.Alt.Rune('f'))
	pane.keys.SetPressOnly(forkRun, true)
	pane.picker = newPicker(theme, glyphs, pickerConfig[timelineEntry]{
		placeholder: "search prompts",
		label:       func(entry timelineEntry) string { return entry.label(glyphs) },
		detail:      timelineEntry.detail,
		same:        func(a, b timelineEntry) bool { return a.Run.ID == b.Run.ID },
		choose:      jump,
	})
	return pane
}

func (t *timelinePane) SetLive(live bool) {
	t.live = live
	t.picker.hint = "· enter open"
	if !live {
		t.picker.hint += format.Separator + firstKey(&t.keys, forkRun) + " fork"
	}
	t.picker.hint += " · esc close"
}

func buildTimelineEntries(runs []conversation.Run, prompts map[string]string) []timelineEntry {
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
	for i, root := range slices.Backward(roots) {
		entry := timelineEntry{Run: root.Clone(), Prompt: prompts[root.ID]}
		if i > 0 {
			entry.Previous = roots[i-1].ID
		}
		entries = append(entries, entry)
		appendTimelineDescendants(&entries, children, root.ID, 1)
	}
	return entries
}

func appendTimelineDescendants(entries *[]timelineEntry, children map[string][]conversation.Run, parentID string, depth int) {
	for _, child := range children[parentID] {
		*entries = append(*entries, timelineEntry{Run: child.Clone(), Depth: depth})
		appendTimelineDescendants(entries, children, child.ID, depth+1)
	}
}

func (t *timelinePane) Element() scene.Element {
	if t.group == nil {
		t.group = scene.NewGroup(scene.GroupConfig{
			Items: []scene.Item{{Element: t.picker.Element(), Size: layout.Flex(1)}},
			Element: scene.ElementConfig{
				Measure: layout.MeasureRows(t.picker.rows),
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
	pane    *timelinePane
	dialog  *base.Dialog
	runs    []conversation.Run
	prompts map[string]string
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
			Title:   "Timeline",
			Content: t.pane.Element(),
			Dismissed: func() {
				t.runs, t.prompts = nil, nil
				t.pane.picker.Reset()
				t.present()
			},
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Where:  layout.Placement{Width: standardDialogWidth, Height: timelineDialogHeight},
		Fit:    true,
	})
	return t
}

func (t *timelineDialog) present() {
	t.pane.picker.SetItems(buildTimelineEntries(t.runs, t.prompts))
}

func (t *timelineDialog) show(history timelineHistory, live bool) {
	t.runs, t.prompts = history.runs, history.prompts
	t.pane.SetLive(live)
	t.pane.picker.Reset()
	t.present()
	t.dialog.Show()
}

func (t *timelineDialog) refresh(runs []conversation.Run, turns []turnChoice, live bool) {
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
	for _, turn := range turns {
		if t.prompts[turn.origin.run] == "" {
			t.prompts[turn.origin.run] = turn.source
		}
	}
	t.pane.SetLive(live)
	t.present()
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

type timelineHistory struct {
	runs    []conversation.Run
	prompts map[string]string
}

func (a *app) ShowTimeline() {
	a.readTimeline(func(history timelineHistory) { a.timeline.show(history, a.runs.blocksAdmission()) })
}

func (a *app) readTimeline(show func(timelineHistory)) {
	key := a.lifecycle.state.current.Key()
	if !a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (timelineHistory, error) {
			runs, err := a.runtime.ReadSessionRuns(ctx, key.SessionID)
			if err != nil || len(runs) == 0 {
				return timelineHistory{}, err
			}
			prompts, err := a.runtime.ReadOpeningPrompts(ctx, key)
			return timelineHistory{runs: runs, prompts: prompts}, err
		},
		func(history timelineHistory, err error) {
			if err != nil {
				a.message("could not read the session timeline: " + err.Error())
				return
			}
			if len(history.runs) == 0 {
				a.message("the current session has no runs")
				return
			}
			show(history)
		},
	) {
		a.message(sessionOutputOperation.busy().Error())
	}
}

func (a *app) refreshOpenTimeline() {
	if !a.timeline.dialog.Open() {
		return
	}
	a.timeline.refresh(a.runs.conversation().Runs(), a.transcript.turns(), a.runs.blocksAdmission())
}

const shortIdentityLength = 12

func shortIdentity(identity string) string {
	identity = strings.TrimSpace(identity)
	if len(identity) <= shortIdentityLength {
		return identity
	}
	return identity[:shortIdentityLength]
}
