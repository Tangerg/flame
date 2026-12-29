package runs

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

type recoveryRunTree struct {
	root      run.Run
	runsByID  map[identity.RunID]run.Run
	postorder []identity.RunID
}

func recoveryRunCatalogSessionIDs(values []run.Run) []identity.SessionID {
	sessions := make(map[identity.SessionID]struct{}, len(values))
	for _, value := range values {
		sessions[value.SessionID()] = struct{}{}
	}
	ids := make([]identity.SessionID, 0, len(sessions))
	for sessionID := range sessions {
		ids = append(ids, sessionID)
	}
	slices.SortFunc(ids, identity.SessionID.Compare)
	return ids
}

func groupRecoveryRunTrees(active []run.Run) (map[identity.RunID]recoveryRunTree, error) {
	grouped := make(map[identity.RunID][]run.Run)
	for _, r := range active {
		rootRunID := r.Lineage().TreeRootID(r.ID())
		grouped[rootRunID] = append(grouped[rootRunID], r)
	}

	trees := make(map[identity.RunID]recoveryRunTree, len(grouped))
	for rootRunID, runs := range grouped {
		members := make([]run.TreeMember, 0, len(runs))
		runsByID := make(map[identity.RunID]run.Run, len(runs))
		for _, r := range runs {
			members = append(members, run.TreeMember{RunID: r.ID(), Lineage: r.Lineage()})
			runsByID[r.ID()] = r
		}
		topology, err := run.NewTree(rootRunID, members)
		if err != nil {
			return nil, fmt.Errorf("runs: assemble recovery Run tree %q: %w", rootRunID, err)
		}
		root := runsByID[rootRunID]
		for _, r := range runs {
			if r.SessionID() != root.SessionID() {
				return nil, fmt.Errorf(
					"runs: recovery Run %q belongs to Session %q, want tree Session %q",
					r.ID(),
					r.SessionID(),
					root.SessionID(),
				)
			}
			if r.State() != root.State() {
				return nil, fmt.Errorf(
					"runs: recovery Run %q is %s while root Run %q is %s",
					r.ID(),
					r.State(),
					root.ID(),
					root.State(),
				)
			}
		}
		trees[rootRunID] = recoveryRunTree{root: root, runsByID: runsByID, postorder: topology.Postorder()}
	}
	return trees, nil
}
