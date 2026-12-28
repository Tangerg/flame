package persistence

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/flame/sdk/go/sqljson"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

var (
	runCapabilities = sqljson.New[rundomain.Capabilities]("capabilities")
	runGeneration   = sqljson.New[rundomain.Generation]("generation")
	runEnding       = sqljson.New[runEndingRow]("ending").OrNull()
	retiredEnding   = sqljson.New[runEndingRow]("retired_ending").OrNull()
)

// runEndingRow is the only record of how a Run ended. The outcome says which
// evidence comes with it, and is a column only to be selected by.
type runEndingRow struct {
	Outcome runoutcome.Kind     `json:"outcome"`
	Detail  string              `json:"detail,omitempty"`
	Failure *runProblemRow      `json:"failure,omitzero"`
	Loss    *runLossEvidenceRow `json:"loss,omitzero"`
}

type runProblemRow struct {
	Kind              rundomain.FailureKind `json:"kind"`
	Detail            string                `json:"detail,omitempty"`
	RetryAfterSeconds int                   `json:"retryAfterSeconds,omitzero"`
}

type runLossEvidenceRow struct {
	Reason rundomain.LossReason `json:"reason"`
	Detail string               `json:"detail,omitempty"`
}

func newRunEndingRow(ending rundomain.Ending) runEndingRow {
	row := runEndingRow{Outcome: ending.Outcome()}
	switch ending := ending.(type) {
	case rundomain.Canceled:
		row.Detail = ending.Detail
	case rundomain.Failed:
		row.Failure = &runProblemRow{
			Kind: ending.Failure.Kind, Detail: ending.Failure.Detail,
			RetryAfterSeconds: ending.Failure.RetryAfterSeconds(),
		}
	case rundomain.Lost:
		row.Loss = &runLossEvidenceRow{Reason: ending.Loss.Reason, Detail: ending.Loss.Detail}
	}
	return row
}

func (row runEndingRow) ending() (rundomain.Ending, error) {
	evidence := runEndingRow{Outcome: row.Outcome}
	var ending rundomain.Ending
	switch row.Outcome {
	case runoutcome.Completed:
		ending = rundomain.Completed{}
	case runoutcome.TimedOut:
		ending = rundomain.TimedOut{}
	case runoutcome.Canceled:
		evidence.Detail, ending = row.Detail, rundomain.Canceled{Detail: row.Detail}
	case runoutcome.Failed:
		if row.Failure == nil {
			return nil, errors.New("a failed Run stores no failure")
		}
		failure, err := row.Failure.failure()
		if err != nil {
			return nil, err
		}
		evidence.Failure, ending = row.Failure, rundomain.Failed{Failure: failure}
	case runoutcome.Lost:
		if row.Loss == nil {
			return nil, errors.New("a lost Run stores no loss")
		}
		evidence.Loss, ending = row.Loss, rundomain.Lost{Loss: rundomain.Loss{Reason: row.Loss.Reason, Detail: row.Loss.Detail}}
	default:
		return nil, fmt.Errorf("unknown outcome %q", row.Outcome)
	}
	if row != evidence {
		return nil, fmt.Errorf("a %s Run stores the evidence of another outcome", row.Outcome)
	}
	return ending, nil
}

// Boot recovery is the one reader that may see a Waiting Run without its pending
// set: it must terminalize a row whose set was lost in the crash.
type pendingReadPolicy uint8

const (
	requirePendingSet pendingReadPolicy = iota
	allowMissingPendingSet
)

func (policy pendingReadPolicy) check(id identity.RunID, state rundomain.State, hasPending bool) error {
	if policy == requirePendingSet && state == rundomain.Waiting && !hasPending {
		return fmt.Errorf("run %q is waiting with no root-owned Pending set", id)
	}
	return nil
}

func scanRun(row scanRow) (rundomain.Run, error) {
	return scanRunRow(row, requirePendingSet)
}

func scanRunForRecovery(row scanRow) (rundomain.Run, error) {
	return scanRunRow(row, allowMissingPendingSet)
}

func scanRunRow(row scanRow, pendingPolicy pendingReadPolicy, extra ...any) (rundomain.Run, error) {
	var r runRow
	columns := []any{
		&r.ID, &r.SessionID,
		&r.SpawnedByItemID, &r.ParentRunID, &r.RootRunID,
		&r.ActiveSegmentID,
		&r.Provider, &r.Model, &r.ReasoningEffort, &r.GoalIncarnationID, runEnding.Into(&r.Ending),
		&r.ActiveDurationNS,
		runCapabilities.Into(&r.Capabilities), &r.MaxModelCalls, runGeneration.Into(&r.Generation),
		&r.MessageMark, &r.CreatedAt, &r.FinishedAt, &r.UpdatedAt, &r.HasPending,
	}
	if err := row.Scan(append(columns, extra...)...); err != nil {
		return rundomain.Run{}, fmt.Errorf("read run %q: %w", r.ID, err)
	}
	snapshot, err := r.snapshot()
	if err != nil {
		return rundomain.Run{}, err
	}
	value, err := rundomain.Restore(snapshot)
	if err != nil {
		return rundomain.Run{}, fmt.Errorf("run %q: %w", r.ID, err)
	}
	if err := pendingPolicy.check(value.ID(), value.State(), r.HasPending); err != nil {
		return rundomain.Run{}, err
	}
	return value, nil
}

// runRow is also the form in which a prepared fork keeps the Runs it copies.
type runRow struct {
	ID                identity.RunID
	SessionID         identity.SessionID
	SpawnedByItemID   identity.ItemID
	ParentRunID       identity.RunID
	RootRunID         identity.RunID
	ActiveSegmentID   identity.SegmentID
	Provider          string
	Model             string
	ReasoningEffort   string
	GoalIncarnationID string
	Ending            *runEndingRow `json:",omitzero"`
	ActiveDurationNS  int64
	Capabilities      rundomain.Capabilities
	MaxModelCalls     int64
	Generation        rundomain.Generation
	MessageMark       sql.NullInt64
	CreatedAt         int64
	FinishedAt        int64
	UpdatedAt         int64
	HasPending        bool
}

func newTerminalRunRow(value rundomain.Run) (runRow, error) {
	ending, finished := value.Ending()
	if !finished {
		return runRow{}, fmt.Errorf("sqlite: restore run %q: state is %s, want terminal", value.ID(), value.State())
	}
	lineage, selection := value.Lineage(), value.ModelSelection()
	return runRow{
		ID: value.ID(), SessionID: value.SessionID(), SpawnedByItemID: lineage.SpawnedByItemID(),
		ParentRunID: lineage.ParentRunID(), RootRunID: lineage.RootRunID(),
		Provider: selection.Provider(), Model: selection.Model(), ReasoningEffort: selection.ReasoningEffort(),
		GoalIncarnationID: value.GoalIncarnationID().String(), Ending: new(newRunEndingRow(ending)),
		ActiveDurationNS: int64(value.ActiveDuration()), Capabilities: value.Capabilities(),
		MaxModelCalls: value.MaxModelCalls(), Generation: value.Generation(),
		MessageMark: messageMarkValue(value.MessageMark()),
		CreatedAt:   value.CreatedAt().UnixNano(), FinishedAt: value.FinishedAt().UnixNano(), UpdatedAt: value.UpdatedAt().UnixNano(),
	}, nil
}

func (r runRow) snapshot() (rundomain.Snapshot, error) {
	lineage, err := rundomain.NewLineage(r.SpawnedByItemID, r.ParentRunID, r.RootRunID)
	if err != nil {
		return rundomain.Snapshot{}, fmt.Errorf("run %q: %w", r.ID, err)
	}
	selection, err := flamemodel.NewWithReasoningEffort(r.Provider, r.Model, r.ReasoningEffort)
	if err != nil {
		return rundomain.Snapshot{}, fmt.Errorf("decode run %q model selection: %w", r.ID, err)
	}
	goalIncarnationID, _, err := goalref.ParseOptionalIncarnation(r.GoalIncarnationID)
	if err != nil {
		return rundomain.Snapshot{}, fmt.Errorf("decode run %q goal incarnation: %w", r.ID, err)
	}
	lifecycle, err := r.lifecycle()
	if err != nil {
		return rundomain.Snapshot{}, fmt.Errorf("decode run %q lifecycle: %w", r.ID, err)
	}
	return rundomain.Snapshot{
		SessionID: r.SessionID, ID: r.ID, Lineage: lineage, ModelSelection: selection,
		GoalIncarnationID: goalIncarnationID, Lifecycle: lifecycle,
		ActiveDuration: time.Duration(r.ActiveDurationNS), Capabilities: r.Capabilities,
		MaxModelCalls: r.MaxModelCalls, Generation: r.Generation,
		CreatedAt: time.Unix(0, r.CreatedAt).UTC(), UpdatedAt: time.Unix(0, r.UpdatedAt).UTC(),
	}, nil
}

func (r runRow) lifecycle() (rundomain.Lifecycle, error) {
	if r.Ending != nil {
		if !r.ActiveSegmentID.IsZero() {
			return nil, errors.New("a terminal Run stores an active Segment")
		}
		ending, err := r.Ending.ending()
		if err != nil {
			return nil, fmt.Errorf("decode ending: %w", err)
		}
		return rundomain.Termination{
			Ending:     ending,
			FinishedAt: time.Unix(0, r.FinishedAt).UTC(), MessageMark: decodeMessageMark(r.MessageMark),
		}, nil
	}
	if r.FinishedAt != 0 || r.MessageMark.Valid {
		return nil, errors.New("an open Run stores terminal facts")
	}
	if !r.ActiveSegmentID.IsZero() {
		return rundomain.ActiveSegment{ID: r.ActiveSegmentID}, nil
	}
	return rundomain.Parked{}, nil
}

func (row runProblemRow) failure() (rundomain.Failure, error) {
	if !row.Kind.Valid() {
		return rundomain.Failure{}, fmt.Errorf("unknown run failure kind %q", row.Kind)
	}
	retryAfter, err := rundomain.RetryAfterFromSeconds(row.RetryAfterSeconds)
	if err != nil {
		return rundomain.Failure{}, fmt.Errorf("decode run failure: %w", err)
	}
	return rundomain.Failure{Kind: row.Kind, Detail: row.Detail, RetryAfter: retryAfter}, nil
}

func messageMarkValue(mark rundomain.MessageMark) sql.NullInt64 {
	count, known := mark.Count()
	return sql.NullInt64{Int64: int64(count), Valid: known}
}

func decodeMessageMark(value sql.NullInt64) rundomain.MessageMark {
	if !value.Valid {
		return rundomain.UnknownMessageMark()
	}
	return rundomain.MessageMarkAt(int(value.Int64))
}
