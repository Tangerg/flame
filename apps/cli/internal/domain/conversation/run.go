package conversation

import (
	"reflect"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Run struct {
	ID              string
	SessionID       string
	HistoryID       string
	Lineage         RunLineage
	OpeningItemID   string
	TaskLabel       string
	GoalID          string
	Provider        string
	Model           string
	ReasoningEffort string
	Status          protocol.RunStatus
	Stopping        bool
	Recovering      bool
	Actions         protocol.RunActions
	CreatedAt       time.Time
	FinishedAt      time.Time
	Outcome         Outcome
	Work            Work
}

// Copies of a Run share its Usage. Nothing changes it after it was read.
type Work struct {
	ActiveDuration time.Duration
	ContextTokens  string
	Usage          protocol.UsageSummary
}

type runLineageKind uint8

const (
	rootRunLineage runLineageKind = iota + 1
	childRunLineage
)

type RunLineage struct {
	kind             runLineageKind
	spawnedByBlockID string
	parentRunID      string
	rootRunID        string
}

func RootRunLineage() RunLineage { return RunLineage{kind: rootRunLineage} }

func NewChildRunLineage(runID, spawnedByBlockID, parentRunID, rootRunID string) (RunLineage, error) {
	lineage := RunLineage{
		kind: childRunLineage, spawnedByBlockID: spawnedByBlockID,
		parentRunID: parentRunID, rootRunID: rootRunID,
	}
	if err := lineage.validate(runID); err != nil {
		return RunLineage{}, err
	}
	return lineage, nil
}

func (r RunLineage) IsRoot() bool {
	return r.kind == rootRunLineage
}

func (r RunLineage) SpawnedByBlockID() string { return r.spawnedByBlockID }

func (r RunLineage) ParentRunID() string { return r.parentRunID }

func (r RunLineage) RootRunID() string { return r.rootRunID }

func (r Run) Clone() Run {
	r.Outcome = r.Outcome.Clone()
	return r
}

func (r Run) Equal(other Run) bool {
	return r.ID == other.ID && r.SessionID == other.SessionID && r.HistoryID == other.HistoryID && r.Lineage == other.Lineage &&
		r.OpeningItemID == other.OpeningItemID && r.TaskLabel == other.TaskLabel && r.GoalID == other.GoalID && r.Provider == other.Provider &&
		r.Model == other.Model && r.ReasoningEffort == other.ReasoningEffort &&
		r.Status == other.Status && r.Stopping == other.Stopping && r.Recovering == other.Recovering && r.Actions == other.Actions &&
		r.CreatedAt.Equal(other.CreatedAt) && r.FinishedAt.Equal(other.FinishedAt) &&
		r.Outcome.Equal(other.Outcome) && reflect.DeepEqual(r.Work, other.Work)
}

type ReviewTarget struct {
	protocol.SessionKey
	RequestID string
	RootRunID string
	Condition string
	RunID     string
	ItemID    string
}

func (t ReviewTarget) Target() ReviewTarget { return t }
