package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func resolveSnapshotRun(snapshot conversation.View, runID string) (protocol.Run, error) {
	run, ok := snapshot.RunByID(runID)
	if !ok {
		return protocol.Run{}, fmt.Errorf("snapshot does not contain run %s", runID)
	}
	return run, nil
}
