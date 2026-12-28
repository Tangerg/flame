package terminal

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	transcriptEntryInset = 2
	subagentInset        = 2
)

// One Runtime block may also emit separate image entries. Positions in a
// particular transcript window are not stable across a Session refresh.
type entryOrigin struct {
	run, block string
	part       int
}

// outcomeOrigin stands for the entry that a Run's outcome adds without a block.
const outcomeOrigin = "outcome"

type transcriptEntry struct {
	content  grid.Drawable
	stream   *liveText
	images   *program.ImageSet
	origin   entryOrigin
	subagent subagent
	// heading names work that no prompt above it introduces: a subagent's, or a
	// round that a Goal started itself.
	heading grid.Drawable
	root    string
	lead    entryLead
}

// subagent describes the child Run that produced an entry. Its depth is zero
// for the conversation's own entries.
type subagent struct {
	depth int
	task  string
	// caller is the block of the tool call that started it.
	caller string
}

// entryLead describes how an entry follows its predecessor. Space below
// would make every arrival replace the entry before it, and
// with that drop a selection in progress there.
type entryLead struct {
	gap int
	// headed shows the heading once for consecutive entries.
	headed bool
	// replayed counts output rows already covered by the preceding shell page.
	replayed int
}

func (l entryLead) rows() int {
	if l.headed {
		return l.gap + 1
	}
	return l.gap
}

func leadAfter(previous, next *transcriptEntry) entryLead {
	nested := next.subagent.depth > 0
	if previous == nil {
		return entryLead{headed: next.heading != nil}
	}
	// The call that started a subagent already names it.
	called := next.subagent.caller != "" && previous.origin.block == next.subagent.caller
	if !called && previous.origin.run != next.origin.run {
		if previous.root != next.root {
			return entryLead{gap: 1, headed: next.heading != nil}
		}
		if nested || previous.subagent.depth > 0 {
			return entryLead{gap: 1, headed: nested}
		}
	}
	var lead entryLead
	before, _ := previous.content.(*toolBlock)
	after, _ := next.content.(*toolBlock)
	if before != nil && after != nil && previous.origin.run == next.origin.run {
		lead.replayed = after.replayedRows(before)
	}
	// One-line rows read as a list, so only longer entries stand apart.
	if !previous.compact(previous.lead) || !next.compact(lead) {
		lead.gap = 1
	}
	return lead
}

// showing is the entry as published: the same place with frozen content.
func (e *transcriptEntry) showing(content grid.Drawable) *transcriptEntry {
	return &transcriptEntry{content: content, subagent: e.subagent, heading: e.heading, lead: e.lead}
}

func (e *transcriptEntry) compact(lead entryLead) bool {
	switch block := e.content.(type) {
	case *toolBlock:
		return !block.showingDetails() && len(block.preview(lead.replayed)) == 0
	case *markdownBlock:
		return block.details == disclosureCollapsed
	}
	return false
}

func (e *transcriptEntry) disclosure(width int) entryDisclosure {
	state, room := e.foldState(), entryWidth(width, e.subagent.depth)
	switch block := e.content.(type) {
	case *userMessageBlock:
		if !block.folds(room) {
			return disclosureFixed
		}
	case *markdownBlock:
		if block.previewRows(room) > 0 {
			return disclosureCollapsed
		}
	}
	if state.automatic() || state == disclosureSearching {
		return disclosureExpanded
	}
	return state
}

// foldRow is the row that a click opens or closes, or -1.
func (e *transcriptEntry) foldRow(width int) int {
	room := entryWidth(width, e.subagent.depth)
	switch block := e.content.(type) {
	case *userMessageBlock:
		return block.foldRow(room)
	case *markdownBlock:
		if !block.headed(room) {
			return -1
		}
	}
	if e.disclosure(width) == disclosureFixed {
		return -1
	}
	return 0
}

func (e *transcriptEntry) foldState() entryDisclosure {
	switch block := e.content.(type) {
	case *userMessageBlock:
		return block.details
	case *markdownBlock:
		return block.details
	case *toolBlock:
		if block.expandable() {
			if block.expanded {
				return disclosureExpanded
			}
			return disclosureCollapsed
		}
	}
	return disclosureFixed
}

func (e *transcriptEntry) setDisclosure(next entryDisclosure) bool {
	if before := e.foldState(); next == disclosureFixed || before == disclosureFixed || next == before {
		return false
	}
	switch block := e.content.(type) {
	case *userMessageBlock:
		block.details = next
	case *markdownBlock:
		block.details = next
	case *toolBlock:
		block.expanded = next == disclosureExpanded
	}
	return true
}

var (
	_ grid.Drawable  = (*transcriptEntry)(nil)
	_ text.Projector = (*transcriptEntry)(nil)
)

// The scroll thumb and selection rail occupy the outer columns. They never
// change the wrap width, and a prompt can tint the space on both sides.
func entryPadding(width, depth int) layout.Inset {
	if width <= 2 {
		return layout.Inset{}
	}
	// Leave a column each for the selection and scroll marks. Spend
	// at most a sixth of wider windows on margins and nesting.
	room := max(2, width/6)
	right := min(transcriptEntryInset, room/2)
	left := min(transcriptEntryInset+subagentInset*depth, room-right)
	return layout.Inset{Left: left, Right: right}
}

func entryWidth(width, depth int) int {
	return max(1, width-entryPadding(width, depth).Size().X)
}

func (t *transcriptEntry) view(width int) kit.Stack {
	box := kit.Box{Frame: kit.Frame{Border: kit.NoBorder, Padding: entryPadding(width, t.subagent.depth)}}
	body := kit.Framed{Box: box, Body: t.content}
	if prompt, ok := t.content.(*userMessageBlock); ok && prompt.speaker == selfSpeaker {
		body.Box.Theme.Surface = prompt.theme.Sunken
	}
	if !t.lead.headed {
		return kit.Stack{kit.Gap(t.lead.gap), body}
	}
	if t.subagent.depth > 0 {
		box.Padding.Left = max(box.Padding.Left-subagentInset, 0)
	}
	heading := kit.Framed{Box: box, Body: t.heading}
	return kit.Stack{kit.Gap(t.lead.gap), heading, body}
}

func (t *transcriptEntry) HeightForWidth(width int) int { return t.view(width).HeightForWidth(width) }
func (t *transcriptEntry) Draw(view grid.View) {
	width, _ := view.Size()
	t.view(width).Draw(view)
}
func (t *transcriptEntry) Rows(width int) []text.Row { return t.view(width).Rows(width) }
