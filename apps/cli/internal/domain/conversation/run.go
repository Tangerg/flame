package conversation

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Run struct {
	ID              string
	SessionID       string
	HistoryID       string
	Lineage         RunLineage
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
	ContextTokens   string
	Outcome         Outcome
	Usage           Usage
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
	r.Usage = r.Usage.Clone()
	return r
}

func (r Run) Equal(other Run) bool {
	return r.ID == other.ID && r.SessionID == other.SessionID && r.HistoryID == other.HistoryID && r.Lineage == other.Lineage &&
		r.TaskLabel == other.TaskLabel && r.GoalID == other.GoalID && r.Provider == other.Provider &&
		r.Model == other.Model && r.ReasoningEffort == other.ReasoningEffort &&
		r.Status == other.Status && r.Stopping == other.Stopping && r.Recovering == other.Recovering && r.Actions == other.Actions &&
		r.CreatedAt.Equal(other.CreatedAt) && r.FinishedAt.Equal(other.FinishedAt) &&
		r.ContextTokens == other.ContextTokens &&
		r.Outcome.Equal(other.Outcome) && r.Usage.Equal(other.Usage)
}

var ErrSteerReceiptUnavailable = errors.New("steer acceptance receipt is unavailable")

type ReviewTarget struct {
	protocol.SessionKey
	RequestID string `json:"requestId"`
	RootRunID string `json:"rootRunId"`
	Condition string `json:"condition"`
	RunID     string `json:"runId"`
	ItemID    string `json:"itemId"`
}

func (t ReviewTarget) Target() ReviewTarget { return t }

// A summary has no metering projection. A detail with unknown counts still
// carries the Runtime's explicit completeness and active duration.
type Usage struct {
	Tokens   protocol.TokenUsage
	Steps    int
	Duration time.Duration
}

func (u Usage) Clone() Usage {
	if u.Tokens.Cost != nil {
		u.Tokens.Cost = new(*u.Tokens.Cost)
	}
	return u
}

func (u Usage) Equal(other Usage) bool {
	if !equalOptional(u.Tokens.Cost, other.Tokens.Cost) {
		return false
	}
	u.Tokens.Cost, other.Tokens.Cost = nil, nil
	return u == other
}

func (u Usage) Empty() bool { return u.Tokens.Completeness == "" }
