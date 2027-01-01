package persistence

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var (
	runCapabilities = sqljson.New[run.Capabilities]("capabilities")
	runGeneration   = sqljson.New[run.Generation]("generation")
	runCompaction   = sqljson.New[run.CompactionRequest]("compaction").OrNull()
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
	Kind              run.FailureKind `json:"kind"`
	Detail            string          `json:"detail,omitempty"`
	RetryAfterSeconds int             `json:"retryAfterSeconds,omitzero"`
}

type runLossEvidenceRow struct {
	Reason run.LossReason `json:"reason"`
	Detail string         `json:"detail,omitempty"`
}

func newRunEndingRow(ending run.Ending) runEndingRow {
	row := runEndingRow{Outcome: ending.Outcome()}
	switch ending := ending.(type) {
	case run.Canceled:
		row.Detail = ending.Detail
	case run.Failed:
		row.Failure = &runProblemRow{
			Kind: ending.Failure.Kind, Detail: ending.Failure.Detail,
			RetryAfterSeconds: ending.Failure.RetryAfterSeconds(),
		}
	case run.Lost:
		row.Loss = &runLossEvidenceRow{Reason: ending.Loss.Reason, Detail: ending.Loss.Detail}
	}
	return row
}

func (r runEndingRow) ending() (run.Ending, error) {
	evidence := runEndingRow{Outcome: r.Outcome}
	var ending run.Ending
	switch r.Outcome {
	case runoutcome.Completed:
		ending = run.Completed{}
	case runoutcome.TimedOut:
		ending = run.TimedOut{}
	case runoutcome.Canceled:
		evidence.Detail, ending = r.Detail, run.Canceled{Detail: r.Detail}
	case runoutcome.Failed:
		if r.Failure == nil {
			return nil, errors.New("a failed run stores no failure")
		}
		failure, err := r.Failure.failure()
		if err != nil {
			return nil, err
		}
		evidence.Failure, ending = r.Failure, run.Failed{Failure: failure}
	case runoutcome.Lost:
		if r.Loss == nil {
			return nil, errors.New("a lost run stores no loss")
		}
		evidence.Loss, ending = r.Loss, run.Lost{Loss: run.Loss{Reason: r.Loss.Reason, Detail: r.Loss.Detail}}
	default:
		return nil, fmt.Errorf("unknown outcome %q", r.Outcome)
	}
	if r != evidence {
		return nil, fmt.Errorf("a %s run stores the evidence of another outcome", r.Outcome)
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

func (p pendingReadPolicy) check(id identity.RunID, state run.State, hasPending bool) error {
	if p == requirePendingSet && state == run.Waiting && !hasPending {
		return fmt.Errorf("run %q is waiting with no root-owned pending set", id)
	}
	return nil
}

func scanRun(row scanRow) (run.Run, error) {
	return scanRunRow(row, requirePendingSet)
}

func scanRunForRecovery(row scanRow) (run.Run, error) {
	return scanRunRow(row, allowMissingPendingSet)
}

func scanRunRow(row scanRow, pendingPolicy pendingReadPolicy, extra ...any) (run.Run, error) {
	var r runRow
	columns := []any{
		&r.ID, &r.SessionID,
		&r.SpawnedByItemID, &r.ParentRunID, &r.RootRunID,
		&r.ActiveSegmentID,
		&r.Provider, &r.Model, &r.ReasoningEffort, &r.GoalIncarnationID, runEnding.Into(&r.Ending),
		&r.ActiveDurationNS,
		runCapabilities.Into(&r.Capabilities), &r.MaxModelCalls, runGeneration.Into(&r.Generation), runCompaction.Into(&r.Compaction),
		&r.MessageMark, &r.CreatedAt, &r.UpdatedAt, &r.HasPending,
	}
	if err := row.Scan(append(columns, extra...)...); err != nil {
		return run.Run{}, fmt.Errorf("read run %q: %w", r.ID, err)
	}
	snapshot, err := r.snapshot()
	if err != nil {
		return run.Run{}, err
	}
	value, err := run.Restore(snapshot)
	if err != nil {
		return run.Run{}, fmt.Errorf("run %q: %w", r.ID, err)
	}
	if err := pendingPolicy.check(value.ID(), value.State(), r.HasPending); err != nil {
		return run.Run{}, err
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
	Capabilities      run.Capabilities
	MaxModelCalls     int64
	Generation        run.Generation
	Compaction        *run.CompactionRequest `json:",omitzero"`
	MessageMark       sql.NullInt64
	CreatedAt         int64
	UpdatedAt         int64
	HasPending        bool
}

func newTerminalRunRow(value run.Run) (runRow, error) {
	ending, finished := value.Ending()
	if !finished {
		return runRow{}, fmt.Errorf("run %q: state is %s, want terminal", value.ID(), value.State())
	}
	lineage, selection := value.Lineage(), value.ModelSelection()
	return runRow{
		ID: value.ID(), SessionID: value.SessionID(), SpawnedByItemID: lineage.SpawnedByItemID(),
		ParentRunID: lineage.ParentRunID(), RootRunID: value.RootID(),
		Provider: selection.Provider(), Model: selection.Model(), ReasoningEffort: selection.ReasoningEffort(),
		GoalIncarnationID: value.GoalIncarnationID().String(), Ending: new(newRunEndingRow(ending)),
		ActiveDurationNS: int64(value.ActiveDuration()), Capabilities: value.Capabilities(),
		MaxModelCalls: value.MaxModelCalls(), Generation: value.Generation(), Compaction: value.Compaction(),
		MessageMark: messageMarkValue(value.MessageMark()),
		CreatedAt:   value.CreatedAt().UnixNano(), UpdatedAt: value.UpdatedAt().UnixNano(),
	}, nil
}

func (r runRow) snapshot() (run.Snapshot, error) {
	lineage, err := run.NewLineage(r.ID, r.RootRunID, r.ParentRunID, r.SpawnedByItemID)
	if err != nil {
		return run.Snapshot{}, fmt.Errorf("run %q: %w", r.ID, err)
	}
	selection, err := flamemodel.NewWithReasoningEffort(r.Provider, r.Model, r.ReasoningEffort)
	if err != nil {
		return run.Snapshot{}, fmt.Errorf("decode run %q model selection: %w", r.ID, err)
	}
	goalIncarnationID, _, err := goalref.ParseOptionalIncarnation(r.GoalIncarnationID)
	if err != nil {
		return run.Snapshot{}, fmt.Errorf("decode run %q goal incarnation: %w", r.ID, err)
	}
	lifecycle, err := r.lifecycle()
	if err != nil {
		return run.Snapshot{}, fmt.Errorf("decode run %q lifecycle: %w", r.ID, err)
	}
	return run.Snapshot{
		SessionID: r.SessionID, ID: r.ID, Lineage: lineage, ModelSelection: selection,
		GoalIncarnationID: goalIncarnationID, Lifecycle: lifecycle,
		ActiveDuration: time.Duration(r.ActiveDurationNS), Capabilities: r.Capabilities,
		MaxModelCalls: r.MaxModelCalls, Generation: r.Generation, Compaction: r.Compaction,
		CreatedAt: time.Unix(0, r.CreatedAt).UTC(), UpdatedAt: time.Unix(0, r.UpdatedAt).UTC(),
	}, nil
}

func (r runRow) lifecycle() (run.Lifecycle, error) {
	if r.Ending != nil {
		if !r.ActiveSegmentID.IsZero() {
			return nil, errors.New("a terminal run stores an active segment")
		}
		ending, err := r.Ending.ending()
		if err != nil {
			return nil, fmt.Errorf("decode ending: %w", err)
		}
		return run.Termination{Ending: ending, MessageMark: decodeMessageMark(r.MessageMark)}, nil
	}
	if r.MessageMark.Valid {
		return nil, errors.New("an open run stores a message watermark")
	}
	if !r.ActiveSegmentID.IsZero() {
		return run.ActiveSegment{ID: r.ActiveSegmentID}, nil
	}
	return run.Parked{}, nil
}

func (r runProblemRow) failure() (run.Failure, error) {
	if !r.Kind.Valid() {
		return run.Failure{}, fmt.Errorf("unknown run failure kind %q", r.Kind)
	}
	retryAfter, err := run.RetryAfterFromSeconds(r.RetryAfterSeconds)
	if err != nil {
		return run.Failure{}, fmt.Errorf("decode run failure: %w", err)
	}
	return run.Failure{Kind: r.Kind, Detail: r.Detail, RetryAfter: retryAfter}, nil
}

func messageMarkValue(mark run.MessageMark) sql.NullInt64 {
	count, known := mark.Count()
	return sql.NullInt64{Int64: int64(count), Valid: known}
}

func decodeMessageMark(value sql.NullInt64) run.MessageMark {
	if !value.Valid {
		return run.UnknownMessageMark()
	}
	return run.MessageMarkAt(int(value.Int64))
}
