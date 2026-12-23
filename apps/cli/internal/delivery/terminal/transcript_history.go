package terminal

import (
	"cmp"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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

func (h *transcriptHistory) Speaker(block conversation.Block) string {
	if h.root(block.RunID) {
		switch block.Kind {
		case conversation.BlockUser:
			return selfSpeaker
		case conversation.BlockReasoning:
			return reasoningSpeaker
		default:
			return assistantSpeaker
		}
	}
	task := cmp.Or(h.tasks[block.RunID], shortIdentity(block.RunID))
	switch block.Kind {
	case conversation.BlockUser:
		return "subagent input · " + task
	case conversation.BlockReasoning:
		return "Subagent thinking · " + task
	default:
		return "subagent · " + task
	}
}
