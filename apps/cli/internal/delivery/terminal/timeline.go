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
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const forkRun keymap.Action = "fork-run"

const goalRoundLabel = "Goal round"

// forkTitleColumns leaves the title of a fork as much of its prompt as a list
// of sessions shows.
const forkTitleColumns = 60

type timelineEntry struct {
	Run    protocol.Run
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
	if conversation.OutcomeOf(e.Run).Kind == runoutcome.Completed {
		return age
	}
	return cmp.Or(conversation.Ending(conversation.OutcomeOf(e.Run).Kind), string(e.Run.Status)) + format.Separator + age
}

func buildTimelineEntries(runs []protocol.Run, prompts map[string]string) []timelineEntry {
	children := make(map[string][]protocol.Run)
	var roots []protocol.Run
	for _, run := range runs {
		if run.ParentRunID == "" {
			roots = append(roots, run)
		} else {
			children[run.ParentRunID] = append(children[run.ParentRunID], run)
		}
	}
	entries := make([]timelineEntry, 0, len(runs))
	for i, root := range slices.Backward(roots) {
		entry := timelineEntry{Run: root, Prompt: prompts[root.ID]}
		if i > 0 {
			entry.Previous = roots[i-1].ID
		}
		entries = append(entries, entry)
		appendTimelineDescendants(&entries, children, root.ID, 1)
	}
	return entries
}

func appendTimelineDescendants(entries *[]timelineEntry, children map[string][]protocol.Run, parentID string, depth int) {
	for _, child := range children[parentID] {
		*entries = append(*entries, timelineEntry{Run: child, Depth: depth})
		appendTimelineDescendants(entries, children, child.ID, depth+1)
	}
}

type timelineDialog struct {
	*pickerDialog[timelineEntry]
	keys    keymap.Map
	runs    []protocol.Run
	prompts map[string]string
	live    bool
}

func newTimelineDialog(stack *workspaceScene, jump, fork func(timelineEntry)) *timelineDialog {
	t := &timelineDialog{}
	t.keys.Bind(forkRun, input.Alt.Rune('f'))
	t.keys.SetPressOnly(forkRun, true)
	t.pickerDialog = newPickerDialog(pickerDialogConfig[timelineEntry]{
		stack: stack, title: "Timeline", verb: always[timelineEntry]("open"),
		pickerConfig: pickerConfig[timelineEntry]{
			placeholder: "search prompts",
			label:       func(entry timelineEntry) string { return entry.label(stack.theme.Glyphs) },
			detail:      timelineEntry.detail,
			key:         func(entry timelineEntry) string { return entry.Run.ID },
			choose:      jump,
		},
		hints: func() []keyHint {
			if _, ok := t.picker.visibleChoice(); !ok || t.live {
				return nil
			}
			return []keyHint{{key: firstKey(&t.keys, forkRun), label: "fork", action: forkRun}}
		},
		keys: &t.keys,
		do: func(keymap.Action) bool {
			if entry, visible := t.picker.List().PresentedCurrent(); visible && !t.live {
				fork(entry)
			}
			return true
		},
		dismissed: func() {
			t.runs, t.prompts = nil, nil
			t.picker.Reset()
			t.present()
		},
	})
	return t
}

func (t *timelineDialog) present() {
	t.picker.List().SetItems(buildTimelineEntries(t.runs, t.prompts))
}

func (t *timelineDialog) show(history timelineHistory, live bool) {
	t.runs, t.prompts, t.live = history.runs, history.prompts, live
	t.pickerDialog.show(buildTimelineEntries(t.runs, t.prompts))
}

func (t *timelineDialog) refresh(runs []protocol.Run, turns []turnChoice, live bool) {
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
			t.prompts[turn.origin.run] = turn.prompt
		}
	}
	t.live = live
	t.present()
}

func (a *app) buildTimeline() {
	a.timeline = newTimelineDialog(a.stack,
		func(entry timelineEntry) {
			if entry.Run.Status != protocol.RunStatusFinished && a.transcript.JumpToRun(entry.Run.ID) {
				if err := a.shell.FocusTranscript(); err != nil {
					warnFailed(a.status, "focus the conversation", err)
				}
				return
			}
			a.showSavedRunTranscript(entry.Run)
		},
		func(entry timelineEntry) {
			if a.runs.blocksAdmission() {
				a.timeline.dialog.warn(errRunFirst.Error())
				return
			}
			if entry.Run.Key() != a.lifecycle.state.Info.Key() {
				a.timeline.dialog.warn(repeatInSession)
				return
			}
			a.timeline.dialog.Dismiss()
			label := text.Of(entry.label(a.prompt.theme.Glyphs), grid.Style{}).Truncate(forkTitleColumns, a.prompt.theme.Glyphs.Ellipsis)
			a.lifecycle.forkSession(entry.Run.ID, "Fork from "+label.String())
		},
	)
}

type timelineHistory struct {
	runs    []protocol.Run
	prompts map[string]string
}

func (a *app) ShowTimeline() {
	a.readTimeline(func(history timelineHistory) { a.timeline.show(history, a.runs.blocksAdmission()) })
}

func (a *app) readTimeline(show func(timelineHistory)) {
	key := a.lifecycle.state.Info.Key()
	if !a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (timelineHistory, error) {
			runs, err := a.runtime.ReadSessionRuns(ctx, key)
			if err != nil || len(runs) == 0 {
				return timelineHistory{}, err
			}
			prompts, err := a.runtime.ReadOpeningPrompts(ctx, key)
			return timelineHistory{runs: runs, prompts: prompts}, err
		},
		func(history timelineHistory, err error) {
			if err != nil {
				warnFailed(a.status, "read the timeline", err)
				return
			}
			if len(history.runs) == 0 {
				a.status.tell("this session has no runs yet")
				return
			}
			show(history)
		},
	) {
		a.status.warn(sessionOutputOperation.busy().Error())
	}
}

func (a *app) refreshOpenTimeline() {
	if !a.timeline.dialog.Open() {
		return
	}
	a.timeline.refresh(a.runs.session.Items.Runs, a.transcript.turns(), a.runs.blocksAdmission())
}

const shortIdentityLength = 12

func shortIdentity(identity string) string {
	identity = strings.TrimSpace(identity)
	if len(identity) <= shortIdentityLength {
		return identity
	}
	return identity[:shortIdentityLength]
}
