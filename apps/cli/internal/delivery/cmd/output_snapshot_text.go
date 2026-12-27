package cmd

import (
	"io"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

func writeSessionTranscript(w io.Writer, snapshot conversation.View) error {
	renderer := newTextRenderer(w)
	roots := snapshot.Roots()
	transcript := conversation.Readable(snapshot.Transcript())
	for i, block := range transcript {
		turn := roots[block.RunID]
		renderer.finish(block, turn != block.RunID)
		if i+1 < len(transcript) && roots[transcript[i+1].RunID] == turn {
			continue
		}
		if run, known := snapshot.RunByID(turn); known && conversation.OutcomeOf(run).Unanswered() {
			renderer.blank()
			renderer.block("! ", "run "+conversation.OutcomeOf(run).String())
		}
	}
	for _, interrupt := range snapshot.Interrupts {
		renderer.showInterrupt(interrupt)
	}
	return renderer.Close()
}
