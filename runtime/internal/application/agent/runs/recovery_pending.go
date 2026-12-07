package runs

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

func indexRecoveryPending(values []Pending, activeRootSessions map[identity.RunID]identity.SessionID) (map[identity.RunID]Pending, error) {
	byRoot := make(map[identity.RunID]Pending, len(values))
	checkpointOwners := make(map[string]identity.RunID, len(values))
	for index, pending := range values {
		if err := pending.Validate(); err != nil {
			return nil, fmt.Errorf("runs: recovery Pending[%d]: %w", index, err)
		}
		if _, active := activeRootSessions[pending.Root().RunID]; !active {
			return nil, fmt.Errorf("runs: recovery Pending %q has no claimed active root", pending.Root().RunID)
		}
		if _, duplicate := byRoot[pending.Root().RunID]; duplicate {
			return nil, fmt.Errorf("runs: recovery has duplicate Pending for root Run %q", pending.Root().RunID)
		}
		root := pending.Root()
		if owner, duplicate := checkpointOwners[root.MemberID]; duplicate {
			return nil, fmt.Errorf(
				"runs: recovery checkpoint %q is owned by interrupts %q and %q",
				root.MemberID,
				owner,
				pending.Root().RunID,
			)
		}
		checkpointOwners[root.MemberID] = pending.Root().RunID
		byRoot[pending.Root().RunID] = pending
	}
	return byRoot, nil
}
