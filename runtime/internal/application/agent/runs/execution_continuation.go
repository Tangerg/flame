package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type WaitingSubtreeCancellationRequest struct {
	continuation ExecutionContinuation
	memberID     string
	reason       string
}

func (r WaitingSubtreeCancellationRequest) ExecutorRef() ExecutorRef {
	return ExecutorRef{SessionID: r.continuation.Session.ID(), ExecutorID: r.continuation.ExecutorID}
}

func (c ExecutionContinuation) cancelChild(target identity.RunID, reason string) (WaitingSubtreeCancellationRequest, error) {
	for _, member := range c.Members {
		if member.RunID != target {
			continue
		}
		if member.ParentRunID.IsZero() {
			return WaitingSubtreeCancellationRequest{}, errors.New("runs: waiting subtree target is the root member")
		}
		return WaitingSubtreeCancellationRequest{continuation: c, memberID: member.MemberID, reason: reason}, nil
	}
	return WaitingSubtreeCancellationRequest{}, fmt.Errorf("runs: waiting subtree target %q is absent from the continuation", target)
}

func (r WaitingSubtreeCancellationRequest) Continuation() ExecutionContinuation {
	return r.continuation.Clone()
}

func (r WaitingSubtreeCancellationRequest) MemberID() string { return r.memberID }

func (r WaitingSubtreeCancellationRequest) Reason() string { return r.reason }

func NewExecutionContinuation(draft ExecutionContinuation) (ExecutionContinuation, error) {
	continuation := draft.Clone()
	if err := continuation.Validate(); err != nil {
		return ExecutionContinuation{}, err
	}
	return continuation, nil
}

func (c ExecutionContinuation) Clone() ExecutionContinuation {
	c.Members = append([]ExecutionMember(nil), c.Members...)
	for index := range c.Members {
		c.Members[index].DrainedTools = slices.Clone(c.Members[index].DrainedTools)
	}
	c.Checkpoint = c.Checkpoint.Clone()
	c.Capabilities = c.Capabilities.Clone()
	return c
}

func executionContinuationFromPending(
	pending Pending,
	checkpoint ExecutorCheckpoint,
	parked []run.Run,
	sess session.Session,
) (ExecutionContinuation, error) {
	if err := pending.Validate(); err != nil {
		return ExecutionContinuation{}, err
	}
	byID := parkedRunsByID(parked)
	members, err := executionMembersFromPending(pending, byID)
	if err != nil {
		return ExecutionContinuation{}, err
	}
	root, found := byID[pending.Root().RunID]
	if !found {
		return ExecutionContinuation{}, fmt.Errorf("runs: waiting root Run %q is not parked", pending.Root().RunID)
	}
	return NewExecutionContinuation(ExecutionContinuation{
		Session: sess, ExecutorID: pending.ExecutorID,
		RootRunID: pending.Root().RunID, Members: members, Checkpoint: checkpoint,
		Capabilities:      root.Capabilities(),
		GoalIncarnationID: root.GoalIncarnationID(),
	})
}

func executionMembersFromPending(pending Pending, runs map[identity.RunID]run.Run) ([]ExecutionMember, error) {
	members := make([]ExecutionMember, len(pending.Continuations))
	for index, continuation := range pending.Continuations {
		value, found := runs[continuation.RunID]
		if !found {
			return nil, fmt.Errorf("runs: execution member Run %q is not parked", continuation.RunID)
		}
		members[index] = ExecutionMember{
			RunID: continuation.RunID, MemberID: continuation.MemberID,
			ParentRunID:     value.Lineage().ParentRunID(),
			SpawnedByItemID: value.Lineage().SpawnedByItemID(),
			ModelSelection:  value.ModelSelection(),
			DrainedTools:    continuation.DrainedTools,
		}
	}
	return members, nil
}

func (m ExecutionMember) Validate() error {
	if err := m.RunID.Validate(); err != nil {
		return fmt.Errorf("runs: execution member: %w", err)
	}
	if err := ValidateMember(m.MemberID); err != nil {
		return fmt.Errorf("runs: execution member: %w", err)
	}
	if (m.ParentRunID.IsZero()) != (m.SpawnedByItemID.IsZero()) {
		return errors.New("runs: execution member child lineage is incomplete")
	}
	if !m.ParentRunID.IsZero() {
		if err := m.ParentRunID.Validate(); err != nil {
			return fmt.Errorf("runs: execution member parent: %w", err)
		}
		if err := m.SpawnedByItemID.Validate(); err != nil {
			return fmt.Errorf("runs: execution member spawned-by: %w", err)
		}
	}
	if m.ParentRunID == m.RunID {
		return errors.New("runs: execution member refers to itself as parent")
	}
	if err := m.ModelSelection.ValidateExact(); err != nil {
		return fmt.Errorf("runs: execution member: %w", err)
	}
	if err := validateDrainedTools(m.DrainedTools); err != nil {
		return fmt.Errorf("runs: execution member tools: %w", err)
	}
	return nil
}

func (c ExecutionContinuation) Validate() error {
	if err := validateExecutionContinuationEnvelope(c); err != nil {
		return err
	}
	topology, err := buildExecutionContinuationTopology(c)
	if err != nil {
		return err
	}
	if err := validateExecutionContinuationOrder(c.Members, topology.tree.Postorder()); err != nil {
		return err
	}
	if len(c.Members) > 1 && !c.Capabilities.ChildRuns {
		return errors.New("runs: execution continuation has child members without child-Run capability")
	}
	return c.Checkpoint.ValidateOwnership(topology.rootMemberID, c.Session.ID())
}

func validateExecutionContinuationEnvelope(continuation ExecutionContinuation) error {
	if err := continuation.Session.ID().Validate(); err != nil {
		return fmt.Errorf("runs: execution continuation: %w", err)
	}
	if err := ValidateExecutor(continuation.ExecutorID); err != nil {
		return fmt.Errorf("runs: execution continuation: %w", err)
	}
	if err := continuation.RootRunID.Validate(); err != nil {
		return fmt.Errorf("runs: execution continuation: %w", err)
	}
	if len(continuation.Members) == 0 {
		return errors.New("runs: execution continuation has no surviving members")
	}
	if err := continuation.Capabilities.Validate(); err != nil {
		return fmt.Errorf("runs: execution continuation capabilities: %w", err)
	}
	return nil
}

type executionContinuationTopology struct {
	rootMemberID string
	tree         run.Tree
}

func buildExecutionContinuationTopology(
	continuation ExecutionContinuation,
) (executionContinuationTopology, error) {
	seenRunIDs := make(map[identity.RunID]struct{}, len(continuation.Members))
	seenMemberIDs := make(map[string]struct{}, len(continuation.Members))
	treeMembers := make([]run.TreeMember, 0, len(continuation.Members))
	rootMemberID := ""
	for index, member := range continuation.Members {
		if err := member.Validate(); err != nil {
			return executionContinuationTopology{}, fmt.Errorf("runs: execution continuation member[%d]: %w", index, err)
		}
		if _, duplicate := seenRunIDs[member.RunID]; duplicate {
			return executionContinuationTopology{}, fmt.Errorf("runs: execution continuation repeats Run %q", member.RunID)
		}
		if _, duplicate := seenMemberIDs[member.MemberID]; duplicate {
			return executionContinuationTopology{}, fmt.Errorf("runs: execution continuation repeats member %q", member.MemberID)
		}
		seenRunIDs[member.RunID] = struct{}{}
		seenMemberIDs[member.MemberID] = struct{}{}
		lineage := run.Lineage{}
		if member.RunID != continuation.RootRunID {
			if member.ParentRunID.IsZero() {
				return executionContinuationTopology{}, fmt.Errorf("runs: waiting child Run %q has no parent", member.RunID)
			}
			child, err := run.NewLineage(member.SpawnedByItemID, member.ParentRunID, continuation.RootRunID)
			if err != nil {
				return executionContinuationTopology{}, fmt.Errorf("runs: waiting child Run %q: %w", member.RunID, err)
			}
			lineage = child
		} else {
			if !member.ParentRunID.IsZero() || rootMemberID != "" {
				return executionContinuationTopology{}, errors.New("runs: execution continuation has an invalid root member")
			}
			rootMemberID = member.MemberID
		}
		treeMembers = append(treeMembers, run.TreeMember{RunID: member.RunID, Lineage: lineage})
	}
	if rootMemberID == "" {
		return executionContinuationTopology{}, errors.New("runs: execution continuation has no root member")
	}
	tree, err := run.NewTree(continuation.RootRunID, treeMembers)
	if err != nil {
		return executionContinuationTopology{}, fmt.Errorf("runs: execution continuation product tree: %w", err)
	}
	return executionContinuationTopology{rootMemberID: rootMemberID, tree: tree}, nil
}

func validateExecutionContinuationOrder(members []ExecutionMember, canonicalRunIDs []identity.RunID) error {
	for index, member := range members {
		if member.RunID != canonicalRunIDs[index] {
			return fmt.Errorf(
				"runs: execution continuation member[%d] is Run %q, canonical postorder requires %q",
				index, member.RunID, canonicalRunIDs[index],
			)
		}
	}
	return nil
}

func (c ExecutionContinuation) RootModelSelection() flamemodel.Selection {
	for _, member := range c.Members {
		if member.RunID == c.RootRunID {
			return member.ModelSelection
		}
	}
	return flamemodel.Selection{}
}
