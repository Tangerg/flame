package protocol

import (
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

//flame:enum
type RunStatus string

const (
	RunStatusRunning  RunStatus = "running"
	RunStatusWaiting  RunStatus = "waiting"
	RunStatusFinished RunStatus = "finished"
)

type RunSummary struct {
	ID              string    `json:"id"`
	SessionID       string    `json:"sessionId"`
	SpawnedByItemID string    `json:"spawnedByItemId,omitempty"`
	ParentRunID     string    `json:"parentRunId,omitempty"`
	RootRunID       string    `json:"rootRunId,omitempty"`
	Model           string    `json:"model"`
	Provider        string    `json:"provider"`
	ReasoningEffort string    `json:"reasoningEffort,omitempty"`
	Status          RunStatus `json:"status"`
	Outcome         *Outcome  `json:"outcome,omitzero"`
	CreatedAt       time.Time `json:"createdAt,omitzero"`
	FinishedAt      time.Time `json:"finishedAt,omitzero"`
}

type RunRef struct {
	RunSummary
	HistoryID       string           `json:"historyId,omitempty"`
	OpeningItemID   string           `json:"openingItemId,omitempty"`
	TaskLabel       string           `json:"taskLabel,omitempty"`
	ActiveSegmentID string           `json:"activeSegmentId,omitempty"`
	Metrics         RunMetrics       `json:"metrics"`
	ContextTokens   int64            `json:"contextTokens,omitzero"`
	Capabilities    *RunCapabilities `json:"capabilities,omitzero"`
	MaxModelCalls   int64            `json:"maxModelCalls,omitzero"`
}

type RunCapabilityFeature string

const (
	RunCapabilityFeatureChildRuns = RunCapabilityFeature(FeatureChildRuns)
)

func (RunCapabilityFeature) wireEnumValues() []string {
	var values []string
	for _, feature := range features {
		if feature.RequiredByRun {
			values = append(values, feature.Key)
		}
	}
	return values
}

type RunCapabilities struct {
	RequiredFeatures []RunCapabilityFeature `json:"requiredFeatures"`
	InterruptTypes   []InterruptType        `json:"interruptTypes"`
}

func (c *RunCapabilities) Clone() *RunCapabilities {
	if c == nil {
		return nil
	}
	cloned := *c
	cloned.RequiredFeatures = slices.Clone(c.RequiredFeatures)
	cloned.InterruptTypes = slices.Clone(c.InterruptTypes)
	return &cloned
}

func (c *RunCapabilities) Equal(other *RunCapabilities) bool {
	if c == nil || other == nil {
		return c == other
	}
	return slices.Equal(c.RequiredFeatures, other.RequiredFeatures) && slices.Equal(c.InterruptTypes, other.InterruptTypes)
}

type RunMetrics struct {
	Partial              bool   `json:"partial,omitzero"`
	Usage                *Usage `json:"usage,omitzero"`
	Steps                int    `json:"steps"`
	ActiveDurationMillis int64  `json:"activeDurationMillis"`
}

//flame:enum
type UnresolvedEffectCause string

const (
	UnresolvedAtTermination    UnresolvedEffectCause = "termination"
	UnresolvedAtRuntimeFailure UnresolvedEffectCause = "runtimeFailure"
)

type UnresolvedEffect struct {
	ProcessID string                `json:"processId"`
	EffectID  string                `json:"effectId"`
	Cause     UnresolvedEffectCause `json:"cause"`
	Reason    string                `json:"reason,omitempty"`
	Detail    string                `json:"detail,omitempty"`
	Output    string                `json:"output,omitempty"`
}

type Outcome struct {
	Kind       runoutcome.Kind `json:"kind"`
	LossReason LossReason      `json:"lossReason,omitzero"`
	Problem    *FailureData    `json:"problem,omitzero"`
	Detail     string          `json:"detail,omitempty"`
	Unresolved []Effect        `json:"unresolved"`
}

//flame:enum
type LossReason string

const (
	LossRestart                 LossReason = "restart"
	LossIsolatedWorkspace       LossReason = "isolatedWorkspace"
	LossWorkspaceUnavailable    LossReason = "workspaceUnavailable"
	LossOtherBuild              LossReason = "otherBuild"
	LossWaitingStateUnavailable LossReason = "waitingStateUnavailable"
	LossConfigurationChanged    LossReason = "configurationChanged"
	LossUnresolvedEffects       LossReason = "unresolvedEffects"
	LossUnresolvedModelCall     LossReason = "unresolvedModelCall"
)

type RunLoss struct {
	Reason LossReason `json:"reason"`
	Detail string     `json:"detail,omitempty"`
}

//flame:enum
type StartTargetKind string

const (
	StartExisting StartTargetKind = "existing"
	StartNew      StartTargetKind = "new"
)

type StartTarget struct {
	Kind      StartTargetKind       `json:"kind"`
	SessionID string                `json:"sessionId,omitempty"`
	HistoryID string                `json:"historyId,omitempty"`
	Condition string                `json:"condition,omitempty"`
	Opening   *CreateSessionRequest `json:"opening,omitzero"`
}

type StartRunRequest struct {
	Target  StartTarget  `json:"target"`
	Input   []InputBlock `json:"input"`
	Options *RunOptions  `json:"options,omitzero"`
	Trigger *Trigger     `json:"trigger,omitzero"`
}

type Started struct {
	SessionKey
	RunID      string   `json:"runId"`
	UserItemID string   `json:"userItemId"`
	Delivery   Delivery `json:"delivery"`
}

type GenerationParams struct {
	Temperature     *float64 `json:"temperature,omitzero"`
	MaxOutputTokens *int64   `json:"maxOutputTokens,omitzero"`
	TopP            *float64 `json:"topP,omitzero"`
	Stop            []string `json:"stop,omitempty"`
}

type CancelRunRequest struct {
	SessionKey
	RunID     string `json:"runId"`
	Condition string `json:"condition"`
	Reason    string `json:"reason,omitempty"`
}

//flame:enum
type CancellationState string

const (
	CancellationRequested       CancellationState = "requested"
	CancellationAlreadyStopping CancellationState = "alreadyStopping"
	CancellationAlreadyEnded    CancellationState = "alreadyEnded"
)

type Cancellation struct {
	RunID   string            `json:"runId"`
	State   CancellationState `json:"state"`
	Outcome *Outcome          `json:"outcome,omitzero"`
}

type SteerRunRequest struct {
	SessionKey
	RootRunID string       `json:"rootRunId"`
	Condition string       `json:"condition"`
	Input     []InputBlock `json:"input"`
}

type ListRunsRequest struct {
	PageQuery
	SessionID       string      `json:"sessionId,omitempty"`
	HistoryID       string      `json:"historyId,omitempty"`
	RootRunID       string      `json:"rootRunId,omitempty"`
	ParentRunID     string      `json:"parentRunId,omitempty"`
	Status          []RunStatus `json:"status,omitempty"`
	IncludeChildren bool        `json:"includeChildren,omitzero"`
}

type RunOptions struct {
	GenerationParams
	Model         *SessionModel `json:"model,omitzero"`
	MaxModelCalls *int64        `json:"maxModelCalls,omitzero"`
}

type RunDetail struct {
	Run              Run        `json:"run"`
	Options          RunOptions `json:"options"`
	Usage            TokenUsage `json:"usage"`
	CallsUsed        int64      `json:"callsUsed"`
	Steps            int        `json:"steps"`
	ActiveMS         string     `json:"activeMs"`
	ContextTokens    string     `json:"contextTokens,omitempty"`
	Effects          []Effect   `json:"effects"`
	RequiredFeatures []string   `json:"requiredFeatures"`
	RequiredCount    int        `json:"requiredCount"`
}

type GetRunRequest struct {
	SessionKey
	RunID string `json:"runId"`
}

//flame:enum
type InterruptType string

const (
	InterruptApproval InterruptType = "approval"
	InterruptQuestion InterruptType = "question"
)
