package cmd

import (
	"fmt"
	"io"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

func writeSessionTranscript(w io.Writer, snapshot conversation.SessionSnapshot) error {
	if err := snapshot.Validate(); err != nil {
		return fmt.Errorf("render session transcript: %w", err)
	}
	renderer := newTextRenderer(w)
	renderer.scope.ensureMembers()
	for _, run := range snapshot.Runs {
		renderer.scope.members[run.ID] = run.Lineage
	}
	transcript := conversation.Readable(snapshot.Transcript)
	for i, block := range transcript {
		renderer.finish(block)
		turn := renderer.scope.rootOf(block)
		if i+1 < len(transcript) && renderer.scope.rootOf(transcript[i+1]) == turn {
			continue
		}
		if run, known := snapshot.RunByID(turn); known && run.Outcome.Unanswered() {
			renderer.blank()
			renderer.block("! ", "run "+run.Outcome.String())
		}
	}
	for _, interrupt := range snapshot.Interrupts {
		renderer.showInterrupt(interrupt)
	}
	return renderer.Close()
}
