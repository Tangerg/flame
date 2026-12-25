package terminal

import (
	"github.com/Tangerg/oolong/ui/core/grid"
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

// entryLead is what an entry shows above its content because of the one before
// it. Space below would make every arrival replace the entry before it, and
// with that drop a selection in progress there.
type entryLead struct {
	gap int
	// headed shows the heading once for consecutive entries.
	headed bool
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
	// One-line rows read as a list, so only longer entries stand apart.
	if previous.compact() && next.compact() {
		return entryLead{}
	}
	return entryLead{gap: 1}
}

// showing is the entry as published: the same place with frozen content.
func (e *transcriptEntry) showing(content grid.Drawable) *transcriptEntry {
	return &transcriptEntry{content: content, subagent: e.subagent, heading: e.heading, lead: e.lead}
}

func (e *transcriptEntry) compact() bool {
	switch block := e.content.(type) {
	case *toolBlock:
		return block.compact()
	case *markdownBlock:
		return block.details == disclosureCollapsed
	}
	return false
}

func (e *transcriptEntry) disclosure(width int) entryDisclosure {
	state, room := e.foldState(), max(1, width-e.body(width).Left)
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
	room := max(1, width-e.body(width).Left)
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

func (t *transcriptEntry) body(width int) kit.Indent {
	inset := transcriptEntryInset + subagentInset*t.subagent.depth
	if width <= inset {
		inset = 0
	}
	return kit.Indent{Body: t.content, Left: inset}
}

func (t *transcriptEntry) view(width int) kit.Stack {
	body := t.body(width)
	if !t.lead.headed {
		return kit.Stack{kit.Gap(t.lead.gap), body}
	}
	left := body.Left
	if t.subagent.depth > 0 {
		left = max(left-subagentInset, 0)
	}
	heading := kit.Indent{Body: t.heading, Left: left}
	return kit.Stack{kit.Gap(t.lead.gap), heading, body}
}

func (t *transcriptEntry) HeightForWidth(width int) int { return t.view(width).HeightForWidth(width) }
func (t *transcriptEntry) Draw(view grid.View) {
	width, _ := view.Size()
	t.view(width).Draw(view)
}
func (t *transcriptEntry) Rows(width int) []text.Row { return t.view(width).Rows(width) }
