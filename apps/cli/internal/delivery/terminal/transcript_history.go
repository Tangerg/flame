package terminal

import (
	"cmp"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// A rendering index points into the Runs of the displayed view.
type transcriptHistory map[string]*protocol.Run

func indexRuns(runs []protocol.Run) transcriptHistory {
	h := make(transcriptHistory, len(runs))
	for i := range runs {
		h[runs[i].ID] = &runs[i]
	}
	return h
}

func (h transcriptHistory) rootOf(runID string) string {
	if run := h[runID]; run != nil {
		return run.RootRunID
	}
	return runID
}

func (h transcriptHistory) root(runID string) bool {
	return h[runID] == nil || h[runID].ParentRunID == ""
}

func (h transcriptHistory) depth(runID string) int {
	depth := 0
	for !h.root(runID) && depth < len(h) {
		runID = h[runID].ParentRunID
		depth++
	}
	return depth
}

func (h transcriptHistory) task(runID string) string {
	if h.root(runID) {
		return ""
	}
	return cmp.Or(reading.OneLine(h[runID].TaskLabel), "Subagent "+shortIdentity(runID))
}

const requesterColumns = 40

// requestTitle also says which subagent needs the decision.
func (h transcriptHistory) requestTitle(interrupt conversation.Interrupt, glyphs kit.Glyphs) string {
	title, relation := interrupt.Heading(), " from "
	switch request := interrupt.(type) {
	case conversation.Approval:
		relation = " for "
	case conversation.Question:
		if request.Asker != nil {
			relation = " for "
		}
	}
	task := h.task(interrupt.Target().RunID)
	if task == "" {
		return title
	}
	return title + relation + text.Of(task, grid.Style{}).Truncate(requesterColumns, glyphs.Ellipsis).String()
}

// prompter names who wrote the prompts of a Run.
func (h transcriptHistory) prompter(runID string) string {
	if h.root(runID) {
		return selfSpeaker
	}
	return instructionSpeaker
}
