package protocol

import (
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

//flame:enum
type RunStatus string

const (
	RunStatusRunning  RunStatus = "running"
	RunStatusWaiting  RunStatus = "waiting"
	RunStatusFinished RunStatus = "finished"
)

type Outcome struct {
	Kind       runoutcome.Kind `json:"kind"`
	LossReason LossReason      `json:"lossReason,omitzero"`
	Problem    *FailureData    `json:"problem,omitzero"`
	Detail     string          `json:"detail,omitempty"`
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

// CompactSessionRequest repeats the condition of the Session's current start.
type CompactSessionRequest struct {
	SessionKey
	Condition string `json:"condition"`
	// Direction says what the summary should keep, shorten or leave out.
	Direction string `json:"direction,omitempty"`
}

type CompactionStarted struct {
	SessionKey
	RunID string `json:"runId"`
}

// RunCompaction marks a Run whose only work is to summarize the conversation.
type RunCompaction struct {
	Direction string `json:"direction,omitempty"`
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
	CancellationRequested    CancellationState = "requested"
	CancellationAlreadyEnded CancellationState = "alreadyEnded"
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
	RunSettings
	Model *SessionModel `json:"model,omitzero"`
}

// Admitted runs and archives carry the selected model on the Run itself.
type RunSettings struct {
	GenerationParams
	MaxModelCalls *int64 `json:"maxModelCalls,omitzero"`
}

type RunDetail struct {
	Run     Run         `json:"run"`
	Options RunSettings `json:"options"`
	// LocalCallsUsed counts the model calls made from this store, including
	// descendants for a root. History import never creates billing evidence.
	LocalCallsUsed   int64    `json:"localCallsUsed"`
	Effects          []Effect `json:"effects"`
	RequiredFeatures []string `json:"requiredFeatures"`
	RequiredCount    int      `json:"requiredCount"`
}

type GetRunRequest struct {
	SessionKey
	RunID string `json:"runId"`
}
