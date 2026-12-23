package terminal

import (
	"cmp"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type transcriptHistory struct {
	lineages map[string]conversation.RunLineage
	tasks    map[string]string
}

func newTranscriptHistory() transcriptHistory {
	return transcriptHistory{
		lineages: make(map[string]conversation.RunLineage),
		tasks:    make(map[string]string),
	}
}

func (h *transcriptHistory) Reset() {
	clear(h.lineages)
	clear(h.tasks)
}

func (h *transcriptHistory) ReplaceRuns(runs []conversation.Run) {
	h.Reset()
	for _, run := range runs {
		h.Observe(run)
	}
}

func (h *transcriptHistory) Observe(run conversation.Run) {
	h.lineages[run.ID] = run.Lineage
	h.tasks[run.ID] = statusLineText(run.TaskLabel)
}

func (h *transcriptHistory) root(runID string) bool {
	lineage, known := h.lineages[runID]
	return !known || lineage.IsRoot()
}

// depth counts the delegations between a Run and the conversation.
func (h *transcriptHistory) depth(runID string) int {
	depth := 0
	for !h.root(runID) {
		runID = h.lineages[runID].ParentRunID()
		depth++
	}
	return depth
}

// task names the subagent a Run belongs to. A root Run has none.
func (h *transcriptHistory) task(runID string) string {
	if h.root(runID) {
		return ""
	}
	return cmp.Or(h.tasks[runID], "Subagent "+shortIdentity(runID))
}

const requesterColumns = 40

// requestTitle also says which subagent needs the decision.
func (h *transcriptHistory) requestTitle(interrupt conversation.Interrupt, glyphs kit.Glyphs) string {
	var title, relation string
	switch request := interrupt.(type) {
	case conversation.Approval:
		title, relation = request.Title, " for "
	case conversation.Question:
		title, relation = request.Title, " from "
	}
	task := h.task(interrupt.Target().RunID)
	if task == "" {
		return title
	}
	return title + relation + text.Of(task, grid.Style{}).Truncate(requesterColumns, glyphs.Ellipsis).String()
}

func (h *transcriptHistory) Speaker(block conversation.Block) string {
	switch {
	case block.Kind == conversation.BlockReasoning:
		return reasoningSpeaker
	case block.Kind != conversation.BlockUser:
		return assistantSpeaker
	case h.root(block.RunID):
		return selfSpeaker
	default:
		return instructionSpeaker
	}
}
