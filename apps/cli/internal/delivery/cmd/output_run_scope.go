package cmd

import (
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type outputRunScope struct {
	rootID  string
	members map[string]conversation.RunLineage
}

func (r *outputRunScope) bind(run conversation.Run) error {
	if err := run.Validate(); err != nil {
		return err
	}
	if !run.Lineage.IsRoot() {
		return fmt.Errorf("run %s is not a root", run.ID)
	}
	if r.rootID != "" && r.rootID != run.ID {
		return fmt.Errorf("run %s does not match %s", run.ID, r.rootID)
	}
	r.ensureMembers()
	r.rootID = run.ID
	r.members[run.ID] = run.Lineage
	return nil
}

func (r *outputRunScope) restore(snapshot conversation.SessionSnapshot, rootID string) error {
	run, exists := snapshot.RunByID(rootID)
	if !exists {
		return fmt.Errorf("run %s is absent from the snapshot", rootID)
	}
	if err := r.bind(run); err != nil {
		return err
	}
	for _, member := range snapshot.Runs {
		if member.Lineage.RootRunID() == rootID {
			r.members[member.ID] = member.Lineage
		}
	}
	return nil
}

func (r *outputRunScope) contains(runID string) bool {
	_, exists := r.members[runID]
	return exists
}

func (r *outputRunScope) rootOf(block conversation.Block) string {
	if r.isChild(block.RunID) {
		return r.members[block.RunID].RootRunID()
	}
	return block.RunID
}

func (r *outputRunScope) isChild(runID string) bool {
	lineage, exists := r.members[runID]
	return exists && !lineage.IsRoot()
}

func (r *outputRunScope) ensureMembers() {
	if r.members == nil {
		r.members = make(map[string]conversation.RunLineage)
	}
}
