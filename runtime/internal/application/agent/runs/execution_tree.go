package runs

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

var (
	ErrExecutionTreeCommitConflict = errors.New("runs: execution tree commit conflict")
	ErrExecutionTreeWriterConflict = errors.New("runs: execution tree writer conflict")
)

// ExecutionRoot is the Run that owns one Scope log. Scope's process ID is
// derived from this pair and never has an independent lifetime.
type ExecutionRoot struct {
	SessionID identity.SessionID
	RunID     identity.RunID
}

func (s RootExecutionStart) Root() ExecutionRoot {
	return ExecutionRoot{SessionID: s.SessionID, RunID: s.RunID}
}

func (r ExecutionRoot) StartID() scoperun.StartID {
	return scoperun.StartID{Scope: r.SessionID.String(), Key: r.RunID.String()}
}

func (r ExecutionRoot) MemberID() string { return r.StartID().Root().String() }

// ExecutionTreeHead is the last entry of a tree's log and the commit that
// wrote it.
type ExecutionTreeHead struct {
	ExecutionRoot
	Epoch    scoperun.Epoch
	Position scoperun.LSN
	CommitID string
}

// ExecutionTreeUpdate extends a log by what one commit writes.
type ExecutionTreeUpdate struct {
	previous ExecutionTreeHead
	head     ExecutionTreeHead
	entries  ExecutionEntries
}

func NewExecutionTreeUpdate(root ExecutionRoot, previous ExecutionTreeHead, batch scoperun.Batch) (ExecutionTreeUpdate, error) {
	start := root.StartID()
	if !start.Valid() {
		return ExecutionTreeUpdate{}, scoperun.ErrInvalidStartID
	}
	if !batch.Valid() {
		return ExecutionTreeUpdate{}, scoperun.ErrInvalidLog
	}
	if batch.Root() != start.Root() || (previous.Position != 0 && previous.ExecutionRoot != root) {
		return ExecutionTreeUpdate{}, errors.New("runs: execution batch belongs to a different tree")
	}
	if batch.After() != previous.Position {
		return ExecutionTreeUpdate{}, ErrExecutionTreeCommitConflict
	}
	entries := batch.EncodedEntries()
	return ExecutionTreeUpdate{
		previous: previous,
		head: ExecutionTreeHead{
			ExecutionRoot: root,
			Epoch:         entries[len(entries)-1].Epoch, Position: batch.Head(), CommitID: rand.Text(),
		},
		entries: entries,
	}, nil
}

func (u ExecutionTreeUpdate) Head() ExecutionTreeHead { return u.head }

func (u ExecutionTreeUpdate) Entries() ExecutionEntries { return u.entries }

// The store admits the entries and their product facts in one transaction.
// Only the same current commit can acknowledge a retried publication.
func (u ExecutionTreeUpdate) Admit(current ExecutionTreeHead) (replayed bool, err error) {
	switch {
	case u.head.CommitID == "":
		return false, errors.New("runs: empty execution tree update")
	case current == u.head:
		return true, nil
	case current.Epoch != u.previous.Epoch:
		return false, ErrExecutionTreeWriterConflict
	case current != u.previous:
		return false, ErrExecutionTreeCommitConflict
	}
	return false, nil
}

// ExecutionEntries keep the exact bytes that Scope admitted, because it
// compares them when it repeats an append.
type ExecutionEntries []scoperun.EncodedEntry

func (e ExecutionEntries) Decode() ([]scoperun.Entry, error) {
	result := make([]scoperun.Entry, len(e))
	for index, encoded := range e {
		entry, err := encoded.Decode()
		if err != nil {
			return nil, err
		}
		result[index] = entry
	}
	return result, nil
}

type ExecutionTreeStore interface {
	ResultPublished(ctx context.Context, sessionID identity.SessionID, callID string) (bool, error)
	LoadExecutionTree(context.Context, identity.RunID) (ExecutionTreeHead, bool, error)
	ReadExecutionEntries(context.Context, ExecutionTreeHead, scoperun.LSN) (ExecutionEntries, error)
	AppendExecutionTree(context.Context, ExecutionTreeUpdate) (appended bool, err error)
}

// The commit ID is fresh for each append. Its head and all product facts
// commit together, even when the acknowledgement is lost after COMMIT.
func (u ExecutionTreeUpdate) Reconcile(ctx context.Context, store ExecutionTreeStore, cause error) error {
	head, found, err := store.LoadExecutionTree(ctx, u.head.RunID)
	if err != nil || !found || head != u.head {
		return errors.Join(cause, err)
	}
	return nil
}

type ExecutionTreeSettled struct {
	Context *ExecutorCheckpoint
	Steers  []PreparedSteer
	executionFactBase
	Update   ExecutionTreeUpdate
	Children []ChildRunPublication
	Facts    []ExecutorEvent
}

func (e ExecutionTreeSettled) AdvancesHeadOnly() bool {
	return len(e.Facts) == 0 && len(e.Children) == 0 && e.Context == nil && len(e.Steers) == 0
}

type ChildRunPublication struct {
	Binding ChildRunBinding
	Outcome ChildRunStartOutcome
}

type ExecutionTreeCommit struct {
	Context         *ExecutorCheckpoint
	Steers          []PreparedSteer
	Update          ExecutionTreeUpdate
	StartedChildren []StartedChildRun
	AbortedChildren []ChildRunStartReservation
	Events          []EventCommit
}

func (e ExecutionTreeSettled) validateFor(root ExecutionRoot) error {
	if e.Update.head.ExecutionRoot != root {
		return errors.New("runs: foreign execution tree")
	}
	if e.Context != nil {
		if e.Context.ExecutionRoot != root {
			return errors.New("runs: foreign execution checkpoint")
		}
		if err := e.Context.Validate(); err != nil {
			return err
		}
	}
	for _, steer := range e.Steers {
		if steer.command.SessionID != root.SessionID || steer.command.RunID != root.RunID {
			return errors.New("runs: foreign steer acceptance")
		}
	}
	return nil
}

func (c ExecutionTreeCommit) validatePublications() error {
	for _, started := range c.StartedChildren {
		if reservation := started.Reservation(); reservation.SessionID != c.Update.head.SessionID || reservation.RootRunID != c.Update.head.RunID {
			return errors.New("runs: foreign child run publication")
		}
	}
	for _, aborted := range c.AbortedChildren {
		if aborted.SessionID != c.Update.head.SessionID || aborted.RootRunID != c.Update.head.RunID {
			return errors.New("runs: foreign child run withdrawal")
		}
	}
	for index, commit := range c.Events {
		if commit.endsRoot() &&
			(commit.RunID != c.Update.head.RunID || index != len(c.Events)-1) {
			return errors.New("runs: execution tree requires its root terminal after child facts")
		}
	}
	return nil
}

func (e ExecutionTreeSettled) clone() (ExecutionTreeSettled, bool) {
	e.Steers = slices.Clone(e.Steers)
	if e.Context != nil {
		e.Context = new(e.Context.Clone())
	}
	e.Children = slices.Clone(e.Children)
	e.Facts = slices.Clone(e.Facts)
	for index := range e.Facts {
		var fact ExecutionFact
		switch value := e.Facts[index].Payload.(type) {
		case ToolResultCommitted:
			fact = value
		case SegmentEnded:
			fact = value
		default:
			return ExecutionTreeSettled{}, false
		}
		owned, supported := cloneExecutionFact(fact)
		if !supported {
			return ExecutionTreeSettled{}, false
		}
		e.Facts[index].Payload = owned
	}
	return e, true
}
