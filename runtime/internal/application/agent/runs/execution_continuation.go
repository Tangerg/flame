package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type WaitingSubtreeCancellationRequest struct {
	continuation ExecutionContinuation
	memberID     scoperun.ProcessID
	reason       string
}

func (r WaitingSubtreeCancellationRequest) ExecutorRef() ExecutorRef {
	return r.continuation.ExecutorRef()
}

func (c ExecutionContinuation) ExecutorRef() ExecutorRef {
	return ExecutorRef{SessionID: c.Session.ID(), ExecutorID: c.ExecutorID}
}

func (c ExecutionContinuation) cancelChild(target identity.RunID, reason string) (WaitingSubtreeCancellationRequest, error) {
	for _, member := range c.Members {
		if member.RunID != target {
			continue
		}
		if member.Lineage.IsRoot() {
			return WaitingSubtreeCancellationRequest{}, errors.New("waiting subtree target is the root member")
		}
		return WaitingSubtreeCancellationRequest{continuation: c, memberID: member.MemberID, reason: reason}, nil
	}
	return WaitingSubtreeCancellationRequest{}, fmt.Errorf("waiting subtree target %q is absent from the continuation", target)
}

func (r WaitingSubtreeCancellationRequest) Continuation() ExecutionContinuation {
	return r.continuation.Clone()
}

func (r WaitingSubtreeCancellationRequest) MemberID() scoperun.ProcessID { return r.memberID }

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
	root := byID[pending.Root().RunID]
	return NewExecutionContinuation(ExecutionContinuation{
		Session: sess, ExecutorID: pending.ExecutorID,
		Members: members, Checkpoint: checkpoint,
		Capabilities:      root.Capabilities(),
		GoalIncarnationID: root.GoalIncarnationID(),
	})
}

func executionMembersFromPending(pending Pending, runs map[identity.RunID]run.Run) ([]ExecutionMember, error) {
	members := make([]ExecutionMember, len(pending.Continuations))
	for index, continuation := range pending.Continuations {
		value, found := runs[continuation.RunID]
		if !found {
			return nil, fmt.Errorf("runs: execution member run %q is not parked", continuation.RunID)
		}
		members[index] = ExecutionMember{
			TreeMember: value.TreeMember(), MemberID: continuation.MemberID,
			ModelSelection: value.ModelSelection(),
			DrainedTools:   continuation.DrainedTools,
		}
	}
	return members, nil
}

// Members are the surviving Runs in tree postorder.
func (c ExecutionContinuation) Root() ExecutionMember {
	return c.Members[len(c.Members)-1]
}

func (c ExecutionContinuation) Validate() error {
	if err := c.Session.ID().Validate(); err != nil {
		return fmt.Errorf("runs: execution continuation: %w", err)
	}
	if err := validateExecutor(c.ExecutorID); err != nil {
		return fmt.Errorf("runs: execution continuation: %w", err)
	}
	if len(c.Members) == 0 {
		return errors.New("runs: execution continuation has no surviving members")
	}
	if err := c.Capabilities.Validate(); err != nil {
		return fmt.Errorf("runs: execution continuation capabilities: %w", err)
	}
	if len(c.Members) > 1 && !c.Capabilities.ChildRuns {
		return errors.New("runs: execution continuation has child members without child-run capability")
	}
	members := make([]run.TreeMember, len(c.Members))
	seen := make(map[scoperun.ProcessID]struct{}, len(c.Members))
	for i, member := range c.Members {
		if !member.MemberID.Valid() {
			return fmt.Errorf("runs: execution member[%d] has no process ID", i)
		}
		if _, duplicate := seen[member.MemberID]; duplicate {
			return fmt.Errorf("runs: execution continuation repeats member %q", member.MemberID)
		}
		seen[member.MemberID] = struct{}{}
		if err := member.ModelSelection.ValidateExact(); err != nil {
			return fmt.Errorf("runs: execution member[%d]: %w", i, err)
		}
		if err := validateDrainedTools(member.DrainedTools); err != nil {
			return fmt.Errorf("runs: execution member[%d] tools: %w", i, err)
		}
		members[i] = member.TreeMember
	}
	root := c.Root()
	tree, err := run.NewTree(root.RunID, members)
	if err != nil {
		return fmt.Errorf("runs: execution continuation tree: %w", err)
	}
	for i, id := range tree.Postorder() {
		if members[i].RunID != id {
			return fmt.Errorf("runs: execution continuation member[%d] is run %q, postorder requires %q", i, members[i].RunID, id)
		}
	}
	return c.Checkpoint.ValidateOwnership(root.MemberID, c.Session.ID())
}
