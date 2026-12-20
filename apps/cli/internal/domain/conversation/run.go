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
	Provider        string
	Model           string
	ReasoningEffort string
	Status          protocol.RunStatus
	Actions         protocol.RunActions
	CreatedAt       time.Time
	FinishedAt      time.Time
	ContextTokens   int64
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
	return r.ID == other.ID && r.SessionID == other.SessionID && r.HistoryID == other.HistoryID && r.Lineage == other.Lineage && r.Provider == other.Provider &&
		r.Model == other.Model && r.ReasoningEffort == other.ReasoningEffort &&
		r.Status == other.Status && equalAction(r.Actions.Steer, other.Actions.Steer) && equalAction(r.Actions.Cancel, other.Actions.Cancel) && equalAction(r.Actions.Respond, other.Actions.Respond) &&
		r.CreatedAt.Equal(other.CreatedAt) && r.FinishedAt.Equal(other.FinishedAt) &&
		r.ContextTokens == other.ContextTokens &&
		r.Outcome.Equal(other.Outcome) && r.Usage.Equal(other.Usage)
}

var ErrSteerReceiptUnavailable = errors.New("steer acceptance receipt is unavailable")

func equalAction(a, b protocol.Action) bool {
	return a.Allowed == b.Allowed && a.Reason == b.Reason && equalOptional(a.Condition, b.Condition)
}

type ReviewTarget struct {
	protocol.SessionKey
	RequestID string `json:"requestId"`
	RootRunID string `json:"rootRunId"`
	Condition string `json:"condition"`
	RunID     string `json:"runId"`
	ItemID    string `json:"itemId"`
}

func (t ReviewTarget) Target() ReviewTarget { return t }

type Interrupt interface {
	isInterrupt()
	Target() ReviewTarget
}

type Approval struct {
	ReviewTarget
	Title         string                    `json:"title"`
	Reasons       []string                  `json:"reasons"`
	Tool          *ToolCall                 `json:"tool"`
	Risk          protocol.RiskLevel        `json:"risk"`
	EditablePaths []string                  `json:"editablePaths"`
	Remember      []protocol.RememberChoice `json:"remember"`
}

type Question struct {
	ReviewTarget
	Title   string          `json:"title"`
	Fields  []QuestionField `json:"fields"`
	Answers [][]string      `json:"answers"`
	Plan    *protocol.Plan  `json:"plan,omitzero"`
}

type QuestionKind string

const (
	QuestionText   QuestionKind = "text"
	QuestionSingle QuestionKind = "single"
	QuestionMulti  QuestionKind = "multi"
)

type QuestionField struct {
	ID          string            `json:"id"`
	Prompt      string            `json:"prompt"`
	Header      string            `json:"header"`
	Kind        QuestionKind      `json:"kind"`
	AllowCustom bool              `json:"allowCustom"`
	Options     []protocol.Choice `json:"options"`
}

func (Approval) isInterrupt() {}

func (Question) isInterrupt() {}

type Answer interface{ isAnswer() }

type ApprovalAnswer struct {
	Preview          *protocol.Preview          `json:"preview,omitzero"`
	Decision         protocol.AnswerDecision    `json:"decision"`
	Remember         protocol.ApprovalRuleScope `json:"remember"`
	Reason           string                     `json:"reason"`
	ArgumentOverride *ToolArgumentOverride      `json:"argumentOverride"`
}

type QuestionAnswer struct {
	Values [][]string `json:"values"`
}

func (ApprovalAnswer) isAnswer() {}

func (QuestionAnswer) isAnswer() {}

type Usage struct {
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	// Nil means the runtime cannot price the usage; a present zero is known, priced
	// usage.
	CostUSD  *float64
	Steps    int
	Duration time.Duration
}

func (u Usage) Clone() Usage {
	if u.CostUSD != nil {
		u.CostUSD = new(*u.CostUSD)
	}
	return u
}

func (u Usage) Equal(other Usage) bool {
	if u.InputTokens != other.InputTokens || u.OutputTokens != other.OutputTokens ||
		u.CacheReadTokens != other.CacheReadTokens || u.CacheWriteTokens != other.CacheWriteTokens ||
		u.ReasoningTokens != other.ReasoningTokens || u.Steps != other.Steps || u.Duration != other.Duration ||
		(u.CostUSD == nil) != (other.CostUSD == nil) {
		return false
	}
	if u.CostUSD != nil && *u.CostUSD != *other.CostUSD {
		return false
	}
	return true
}

func (u Usage) Empty() bool {
	return u.InputTokens == 0 && u.OutputTokens == 0 && u.CacheReadTokens == 0 &&
		u.CacheWriteTokens == 0 && u.ReasoningTokens == 0 && u.CostUSD == nil &&
		u.Steps == 0 && u.Duration == 0
}
