package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type transcriptHistory struct {
	lineages map[string]conversation.RunLineage
}

func newTranscriptHistory() transcriptHistory {
	return transcriptHistory{
		lineages: make(map[string]conversation.RunLineage),
	}
}

func (h *transcriptHistory) Reset() {
	clear(h.lineages)
}

func (h *transcriptHistory) ReplaceRuns(runs []conversation.Run) {
	clear(h.lineages)
	for _, run := range runs {
		h.Observe(run)
	}
}

func (h *transcriptHistory) Observe(run conversation.Run) {
	h.lineages[run.ID] = run.Lineage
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
	identity := shortIdentity(block.RunID)
	switch block.Kind {
	case conversation.BlockUser:
		return "subagent input · " + identity
	case conversation.BlockReasoning:
		return "subagent thinking · " + identity
	default:
		return "subagent · " + identity
	}
}
