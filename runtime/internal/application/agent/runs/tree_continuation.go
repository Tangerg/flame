package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type treeContinuation struct {
	recoveredTools []RecoveredTool
	rootRunID      identity.RunID
	answered       []OpenInterrupt
	continuations  []Continuation
	runs           map[identity.RunID]run.Run
	items          map[identity.ItemID]transcript.Item
}

func (t *treeContinuation) sessionID() identity.SessionID {
	return t.runs[t.rootRunID].SessionID()
}

func parkedRunsByID(parked []run.Run) map[identity.RunID]run.Run {
	byID := make(map[identity.RunID]run.Run, len(parked))
	for _, value := range parked {
		byID[value.ID()] = value
	}
	return byID
}

func runByID(values []run.Run, id identity.RunID) (run.Run, bool) {
	for _, value := range values {
		if value.ID() == id {
			return value, true
		}
	}
	return run.Run{}, false
}

func (t *treeContinuation) run(runID identity.RunID) (run.Run, bool) {
	value, found := t.runs[runID]
	return value, found
}

func treeContinuationForAnswers(
	pending Pending,
	parked []run.Run,
	itemsByID map[identity.ItemID]transcript.Item,
) (*treeContinuation, error) {
	continuation := &treeContinuation{
		rootRunID:     pending.Root().RunID,
		answered:      slices.Clone(pending.Interrupts),
		continuations: slices.Clone(pending.Continuations),
		runs:          parkedRunsByID(parked),
		items:         itemsByID,
	}
	if err := continuation.validate(); err != nil {
		return nil, err
	}
	return continuation, nil
}

func (t *treeContinuation) continuationMembers() (map[scoperun.ProcessID]identity.RunID, []run.TreeMember, error) {
	runIDs := make(map[identity.RunID]struct{}, len(t.continuations))
	memberOwners := make(map[scoperun.ProcessID]identity.RunID, len(t.continuations))
	members := make([]run.TreeMember, 0, len(t.continuations))
	for index, member := range t.continuations {
		if err := member.Validate(); err != nil {
			return nil, nil, fmt.Errorf("tree continuation run[%d]: %w", index, err)
		}
		if _, duplicate := runIDs[member.RunID]; duplicate {
			return nil, nil, fmt.Errorf("tree continuation repeats run %q", member.RunID)
		}
		if owner, duplicate := memberOwners[member.MemberID]; duplicate {
			return nil, nil, fmt.Errorf("tree continuation member %q belongs to runs %q and %q", member.MemberID, owner, member.RunID)
		}
		parked, found := t.runs[member.RunID]
		if !found {
			return nil, nil, fmt.Errorf("tree continuation run %q is not a parked run", member.RunID)
		}
		runIDs[member.RunID] = struct{}{}
		memberOwners[member.MemberID] = member.RunID
		members = append(members, parked.TreeMember())
	}
	return memberOwners, members, nil
}

func (t *treeContinuation) validate() error {
	if err := t.rootRunID.Validate(); err != nil {
		return fmt.Errorf("tree continuation root: %w", err)
	}
	root, found := t.runs[t.rootRunID]
	if !found {
		return errors.New("tree continuation root run is not parked")
	}
	if len(t.continuations) == 0 {
		return errors.New("tree continuation has no runs")
	}

	memberOwners, members, err := t.continuationMembers()
	if err != nil {
		return err
	}
	tree, err := run.NewTree(t.rootRunID, members)
	if err != nil {
		return fmt.Errorf("tree continuation topology: %w", err)
	}
	owner := ExecutionRoot{SessionID: root.SessionID(), RunID: root.ID()}
	if memberOwners[owner.MemberID()] != root.ID() {
		return errors.New("tree continuation root member differs from its run")
	}
	canonical := tree.Postorder()
	for index, member := range t.continuations {
		if member.RunID != canonical[index] {
			return fmt.Errorf("tree continuation run[%d] is %q, canonical postorder requires %q", index, member.RunID, canonical[index])
		}
	}
	for _, open := range t.answered {
		runID, member := memberOwners[open.MemberID]
		item, found := t.items[open.ItemID]
		if !member || !found || item.ID() != open.ItemID || item.RunID() != runID || item.SessionID() != root.SessionID() {
			return fmt.Errorf("continuation answer %q does not belong to member %q", open.ItemID, open.MemberID)
		}
	}
	return nil
}
