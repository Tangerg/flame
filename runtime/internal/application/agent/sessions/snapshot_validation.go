package sessions

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

func (s HistorySnapshot) ValidateToolResults() error {
	owners := make(map[transcript.ToolResultID]identity.ItemID, len(s.ToolResults))
	for index, blob := range s.ToolResults {
		if err := blob.Validate(); err != nil {
			return fmt.Errorf("sessions: tool result %d: %w", index, err)
		}
		if blob.SessionID != s.Session.ID() {
			return fmt.Errorf("sessions: tool result %q belongs to session %q, want %q", blob.ID, blob.SessionID, s.Session.ID())
		}
		if _, duplicate := owners[blob.ID]; duplicate {
			return fmt.Errorf("sessions: tool result %q appears more than once", blob.ID)
		}
		owners[blob.ID] = identity.ItemID{}
	}
	for _, item := range s.Items {
		ref, present := item.ToolResultRef()
		if !present {
			continue
		}
		owner, exists := owners[ref.ID]
		if !exists {
			return fmt.Errorf("sessions: item %q references missing tool result %q", item.ID(), ref.ID)
		}
		if !owner.IsZero() {
			return fmt.Errorf("sessions: tool result %q is named by both items %q and %q", ref.ID, owner, item.ID())
		}
		owners[ref.ID] = item.ID()
	}
	for id, owner := range owners {
		if owner.IsZero() {
			return fmt.Errorf("sessions: tool result %q is named by no transcript item", id)
		}
	}
	return nil
}
