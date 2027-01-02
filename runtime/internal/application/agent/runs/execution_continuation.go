package runs

import (
	"errors"
	"fmt"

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
	for member, value := range c.Members() {
		if member.RunID != target {
			continue
		}
		if value.Lineage().IsRoot() {
			return WaitingSubtreeCancellationRequest{}, errors.New("waiting subtree target is the root member")
		}
		return WaitingSubtreeCancellationRequest{continuation: c, memberID: member.MemberID, reason: reason}, nil
	}
	return WaitingSubtreeCancellationRequest{}, fmt.Errorf("waiting subtree target %q is absent from the continuation", target)
}

func (r WaitingSubtreeCancellationRequest) Continuation() ExecutionContinuation {
	return r.continuation
}

func (r WaitingSubtreeCancellationRequest) MemberID() scoperun.ProcessID { return r.memberID }

func (r WaitingSubtreeCancellationRequest) Reason() string { return r.reason }

func (p Pending) execution(sess session.Session, checkpoint ExecutorCheckpoint, members map[identity.RunID]run.Run) (ExecutionContinuation, error) {
	root := p.Root()
	if err := checkpoint.ValidateOwnership(root.MemberID, sess.ID()); err != nil {
		return ExecutionContinuation{}, err
	}
	if checkpoint.RunID != root.RunID || members[root.RunID].SessionID() != sess.ID() {
		return ExecutionContinuation{}, fmt.Errorf("%w: pending root differs from the execution", ErrInvalidExecutorCheckpoint)
	}
	return ExecutionContinuation{
		Session: sess, ExecutorID: p.record.ExecutorID, Checkpoint: checkpoint,
		continuationMembers: continuationMembers{postorder: p.record.Continuations, runs: members},
	}, nil
}
