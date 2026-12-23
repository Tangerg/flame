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
	lead     entryLead
}

// subagent describes the child Run that produced an entry. Its depth is zero
// for the conversation's own entries.
type subagent struct {
	depth   int
	task    string
	heading grid.Drawable
	// caller is the block of the tool call that started it.
	caller string
}

// entryLead is what an entry shows above its content because of the one before
// it. Space below would make every arrival replace the entry before it, and
// with that drop a selection in progress there.
type entryLead struct {
	gap int
	// headed names the subagent once for its consecutive entries.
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
		return entryLead{headed: nested}
	}
	// The call that started a subagent already names it.
	called := next.subagent.caller != "" && previous.origin.block == next.subagent.caller
	if !called && previous.origin.run != next.origin.run && (nested || previous.subagent.depth > 0) {
		return entryLead{gap: 1, headed: nested}
	}
	// One-line rows read as a list, so only longer entries stand apart.
	if previous.compact() && next.compact() {
		return entryLead{}
	}
	return entryLead{gap: 1}
}

// hidden reports a question that the decision sheet shows instead.
func (e *transcriptEntry) hidden() bool {
	question, ok := e.content.(*questionBlock)
	return ok && !question.answered()
}

// showing is the entry as published: the same place with frozen content.
func (e *transcriptEntry) showing(content grid.Drawable) *transcriptEntry {
	return &transcriptEntry{content: content, subagent: e.subagent, lead: e.lead}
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
	state := e.foldState()
	if block, ok := e.content.(*markdownBlock); ok && block.previewRows(max(1, width-e.body(width).Left)) > 0 {
		return disclosureCollapsed
	}
	if state.automatic() || state == disclosureSearching {
		return disclosureExpanded
	}
	return state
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
	if t.hidden() {
		return nil
	}
	body := t.body(width)
	if !t.lead.headed {
		return kit.Stack{kit.Gap(t.lead.gap), body}
	}
	heading := kit.Indent{Body: t.subagent.heading, Left: max(body.Left-subagentInset, 0)}
	return kit.Stack{kit.Gap(t.lead.gap), heading, body}
}

func (t *transcriptEntry) HeightForWidth(width int) int { return t.view(width).HeightForWidth(width) }
func (t *transcriptEntry) Draw(view grid.View) {
	width, _ := view.Size()
	t.view(width).Draw(view)
}
func (t *transcriptEntry) Rows(width int) []text.Row { return t.view(width).Rows(width) }
