package terminal

import (
	"cmp"
	"context"
	"iter"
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

const (
	goalRoundLabel  = "Goal round"
	compactionLabel = "Context compaction"
)

// forkTitleColumns leaves the title of a fork as much of its prompt as a list
// of sessions shows.
const forkTitleColumns = 60

type timelineEntry struct {
	Run    *protocol.Run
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
	if request := e.Run.Compaction; request != nil {
		return strings.Join(nonEmptyStrings([]string{compactionLabel, statusLineText(request.Direction)}), format.Separator)
	}
	return "Run " + shortIdentity(e.Run.ID)
}

func (e timelineEntry) detail() string {
	age := compactRelativeAge(e.Run.CreatedAt)
	outcome := conversation.OutcomeOf(*e.Run)
	if outcome.Kind == runoutcome.Completed {
		return age
	}
	return cmp.Or(conversation.Ending(outcome.Kind), string(e.Run.Status)) + format.Separator + age
}

// A history grows until Runtime replaces it. A watch can revise the Runs
// on the current page without changing where they belong in the full tree.
type timelineHistory struct {
	runs     map[string]*protocol.Run
	children map[string][]string
	prompts  conversation.OpeningPrompts
}

func newTimelineHistory(runs []protocol.Run, prompts conversation.OpeningPrompts) timelineHistory {
	h := timelineHistory{
		runs:     make(map[string]*protocol.Run, len(runs)),
		children: make(map[string][]string),
		prompts:  prompts,
	}
	h.include(runs)
	return h
}

func (h timelineHistory) include(runs []protocol.Run) {
	for i := range runs {
		run := &runs[i]
		if h.runs[run.ID] == nil {
			h.children[run.ParentRunID] = append(h.children[run.ParentRunID], run.ID)
		}
		h.runs[run.ID] = run
	}
}

func (h timelineHistory) observe(page protocol.ItemPage) {
	h.include(page.Runs)
	h.prompts.Include(page.Data)
}

func (h timelineHistory) roots() iter.Seq[timelineEntry] {
	return func(yield func(timelineEntry) bool) {
		roots := h.children[""]
		for i, id := range slices.Backward(roots) {
			entry := timelineEntry{Run: h.runs[id], Prompt: h.prompts[id]}
			if i > 0 {
				entry.Previous = roots[i-1]
			}
			if !yield(entry) {
				return
			}
		}
	}
}

func (h timelineHistory) entries() []timelineEntry {
	entries := make([]timelineEntry, 0, len(h.runs))
	for root := range h.roots() {
		entries = append(entries, root)
		entries = h.appendChildren(entries, root.Run.ID, 1)
	}
	return entries
}

func (h timelineHistory) appendChildren(entries []timelineEntry, parent string, depth int) []timelineEntry {
	for _, id := range h.children[parent] {
		entries = append(entries, timelineEntry{Run: h.runs[id], Depth: depth})
		entries = h.appendChildren(entries, id, depth+1)
	}
	return entries
}

type timelineDialog struct {
	*pickerDialog[timelineEntry]
	history timelineHistory
}

func (a *app) newTimelineDialog() *timelineDialog {
	t := &timelineDialog{}
	var keys keymap.Map
	keys.Bind(forkRun, input.Alt.Rune('f'))
	keys.SetPressOnly(forkRun, true)
	t.pickerDialog = newPickerDialog(pickerDialogConfig[timelineEntry]{
		stack: a.stack, title: "Timeline", verb: always[timelineEntry]("open"),
		pickerConfig: pickerConfig[timelineEntry]{
			placeholder: "search prompts",
			label:       func(entry timelineEntry) string { return entry.label(a.stack.theme.Glyphs) },
			detail:      timelineEntry.detail,
			key:         func(entry timelineEntry) string { return entry.Run.ID },
			choose:      a.openTimelineEntry,
		},
		hints: func() []keyHint {
			if _, ok := t.picker.visibleChoice(); !ok || a.runs.blocksAdmission() {
				return nil
			}
			return []keyHint{{key: firstKey(&keys, forkRun), label: "fork", action: forkRun}}
		},
		keys: &keys,
		do: func(keymap.Action) bool {
			if entry, visible := t.picker.List().PresentedCurrent(); visible && !a.runs.blocksAdmission() {
				a.forkFromTimeline(entry)
			}
			return true
		},
		dismissed: func() {
			t.history = timelineHistory{}
			t.picker.Reset()
			t.picker.List().SetItems(nil)
		},
	})
	return t
}

func (a *app) openTimelineEntry(entry timelineEntry) {
	if entry.Run.Status != protocol.RunStatusFinished && a.transcript.JumpToRun(entry.Run.ID) {
		if err := a.shell.FocusTranscript(); err != nil {
			warnFailed(a.status, "focus the conversation", err)
		}
		return
	}
	a.showSavedRunTranscript(*entry.Run)
}

func (a *app) forkFromTimeline(entry timelineEntry) {
	if entry.Run.Key() != a.session.Info.Key() {
		a.timeline.dialog.warn(repeatInSession)
		return
	}
	a.timeline.dialog.Dismiss()
	label := text.Of(entry.label(a.prompt.theme.Glyphs), grid.Style{}).Truncate(forkTitleColumns, a.prompt.theme.Glyphs.Ellipsis)
	a.lifecycle.forkSession(entry.Run.ID, "Fork from "+label.String())
}

func (t *timelineDialog) observe(page protocol.ItemPage) {
	if !t.dialog.Open() {
		return
	}
	t.history.observe(page)
	t.picker.List().SetItems(t.history.entries())
}

func (a *app) ShowTimeline() {
	a.readTimeline(func(history timelineHistory) {
		a.timeline.history = history
		a.timeline.show(history.entries())
	})
}

func (a *app) readTimeline(show func(timelineHistory)) {
	key := a.session.Info.Key()
	if !a.tasks.session(sessionOutputOperation,
		func(ctx context.Context) (timelineHistory, error) {
			runs, err := a.runtime.ReadSessionRuns(ctx, key)
			if err != nil || len(runs) == 0 {
				return timelineHistory{}, err
			}
			prompts, err := a.runtime.ReadOpeningPrompts(ctx, key)
			if err != nil {
				return timelineHistory{}, err
			}
			return newTimelineHistory(runs, prompts), nil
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
			history.observe(a.session.Items)
			show(history)
		},
	) {
		a.status.warn(sessionOutputOperation.busy().Error())
	}
}

const shortIdentityLength = 12

func shortIdentity(identity string) string {
	identity = strings.TrimSpace(identity)
	if len(identity) <= shortIdentityLength {
		return identity
	}
	return identity[:shortIdentityLength]
}
