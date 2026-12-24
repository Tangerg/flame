package runs

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"slices"
	"strconv"

	scoperun "github.com/Tangerg/scope/agent/run"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var (
	ErrExecutionTreeCommitConflict = errors.New("runs: execution tree commit conflict")
	ErrExecutionTreeWriterConflict = errors.New("runs: execution tree writer conflict")
)

type ExecutionTreeHead struct {
	SessionID identity.SessionID
	RootID    string
	Writer    string
	Sequence  uint64
	CommitID  string
}

// ExecutionTreeUpdate owns the exact bytes the writer will publish. Keeping
// the encoded batch immutable lets the receipt and the store share its digest.
type ExecutionTreeUpdate struct {
	previous ExecutionTreeHead
	head     ExecutionTreeHead
	batch    string
}

func NewExecutionTreeUpdate(sessionID identity.SessionID, previous ExecutionTreeHead, batch scoperun.Batch) (ExecutionTreeUpdate, error) {
	if err := sessionID.Validate(); err != nil {
		return ExecutionTreeUpdate{}, err
	}
	if !batch.Valid() {
		return ExecutionTreeUpdate{}, scoperun.ErrInvalidLog
	}
	if previous.Sequence != 0 && (previous.SessionID != sessionID || previous.RootID != batch.Root().String()) {
		return ExecutionTreeUpdate{}, errors.New("runs: execution batch belongs to a different tree")
	}
	if uint64(batch.After()) != previous.Sequence {
		return ExecutionTreeUpdate{}, ErrExecutionTreeCommitConflict
	}
	entries := batch.EncodedEntries()
	data, err := json.Marshal(StoredExecutionBatch{Root: batch.Root(), Entries: entries})
	if err != nil {
		return ExecutionTreeUpdate{}, err
	}
	last := entries[len(entries)-1]
	return ExecutionTreeUpdate{
		previous: previous,
		head: ExecutionTreeHead{
			SessionID: sessionID, RootID: batch.Root().String(),
			Writer: strconv.FormatUint(uint64(last.Epoch), 10), Sequence: uint64(last.LSN),
			CommitID: scoperun.ComputeDigest(data).String(),
		},
		batch: string(data),
	}, nil
}

func (u ExecutionTreeUpdate) Head() ExecutionTreeHead { return u.head }

func (u ExecutionTreeUpdate) EncodedBatch() string { return u.batch }

// The store admits the batch and its product facts in one transaction.
// Only the same current commit can acknowledge a retried publication.
func (u ExecutionTreeUpdate) Admit(current ExecutionTreeHead, recorded bool) (replayed bool, err error) {
	if u.head.CommitID == "" {
		return false, errors.New("runs: empty execution tree update")
	}
	if recorded && current == u.head {
		return true, nil
	}
	if current.Writer != u.previous.Writer {
		return false, ErrExecutionTreeWriterConflict
	}
	if recorded || current != u.previous {
		return false, ErrExecutionTreeCommitConflict
	}
	return false, nil
}

// Persist the bytes admitted by Scope. Append retries compare against the
// stored record bodies, even if an encoder would now format them differently.
type StoredExecutionBatch struct {
	Root    scoperun.ProcessID `json:"root"`
	Entries ExecutionEntries   `json:"entries"`
}

type ExecutionEntries []scoperun.EncodedEntry

func (entries ExecutionEntries) Decode() ([]scoperun.Entry, error) {
	result := make([]scoperun.Entry, len(entries))
	for index, encoded := range entries {
		entry, err := encoded.Decode()
		if err != nil {
			return nil, err
		}
		result[index] = entry
	}
	return result, nil
}

type ExecutionTreeStore interface {
	// PublishedResult reports the digest of the result a call has published.
	PublishedResult(ctx context.Context, sessionID identity.SessionID, callID string) (scoperun.Digest, bool, error)
	LoadExecutionTree(context.Context, identity.SessionID, string) (ExecutionTreeHead, bool, error)
	ReadExecutionEntries(context.Context, ExecutionTreeHead, scoperun.LSN) (ExecutionEntries, error)
	SaveExecutionTree(context.Context, ExecutionTreeUpdate) error
}

type ExecutionTreeSettled struct {
	Context          *ExecutorCheckpoint
	InputAcceptances []CommandAcceptance
	executionFactBase
	Update   ExecutionTreeUpdate
	Children []ChildRunPublication
	Facts    []ExecutorEvent
}

func (e ExecutionTreeSettled) AdvancesHeadOnly() bool {
	return len(e.Facts) == 0 && len(e.Children) == 0 && e.Context == nil && len(e.InputAcceptances) == 0
}

type ChildRunPublication struct {
	Binding ChildRunBinding
	Outcome ChildRunStartOutcome
}

type ExecutionTreeCommit struct {
	Context          *ExecutorCheckpoint
	InputAcceptances []CommandAcceptance
	Update           ExecutionTreeUpdate
	StartedChildren  []StartedChildRun
	AbortedChildren  []ChildRunStartReservation
	Events           []EventCommit
}

func (t ExecutionTreeSettled) validateFor(rootID identity.RunID) error {
	if t.Context != nil {
		if err := t.Context.ValidateOwnership(t.Update.head.RootID, t.Update.head.SessionID); err != nil {
			return err
		}
	}
	for _, acceptance := range t.InputAcceptances {
		if acceptance.Operation != CommandSteerInput || acceptance.SessionID != t.Update.head.SessionID || acceptance.RunID != rootID {
			return errors.New("runs: foreign steer acceptance")
		}
		if err := acceptance.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (t ExecutionTreeCommit) validatePublications() error {
	for _, started := range t.StartedChildren {
		if started.Reservation().SessionID != t.Update.head.SessionID {
			return errors.New("runs: foreign child Run publication")
		}
	}
	for _, aborted := range t.AbortedChildren {
		if aborted.SessionID != t.Update.head.SessionID {
			return errors.New("runs: foreign child Run withdrawal")
		}
	}
	for index, commit := range t.Events {
		if commit.endsRoot() &&
			(commit.ObsoleteCheckpointRootID != t.Update.head.RootID || index != len(t.Events)-1) {
			return errors.New("runs: execution tree requires its root terminal after child facts")
		}
	}
	return nil
}

func (e ExecutionTreeSettled) clone() (ExecutionTreeSettled, bool) {
	e.InputAcceptances = slices.Clone(e.InputAcceptances)
	for index := range e.InputAcceptances {
		e.InputAcceptances[index] = e.InputAcceptances[index].Clone()
	}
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
