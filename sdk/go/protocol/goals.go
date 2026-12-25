package protocol

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type Goal struct {
	GoalTarget
	Actions       GoalActions   `json:"actions"`
	Author        BindingChoice `json:"author"`
	Objective     string        `json:"objective"`
	Status        GoalStatus    `json:"status"`
	Reason        *GoalReason   `json:"reason,omitzero"`
	Used          GoalUsage     `json:"used"`
	Model         *SessionModel `json:"model,omitzero"`
	MaxModelCalls int64         `json:"maxModelCalls,omitzero"`
	CurrentRunID  string        `json:"currentRunId,omitempty"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

// GoalActions describes transitions from this version. Each command still
// checks caller access and resolves any required workflow at execution.
type GoalActions struct {
	Stop    bool `json:"stop"`
	Resume  bool `json:"resume"`
	Clear   bool `json:"clear"`
	Revise  bool `json:"revise"`
	Replace bool `json:"replace"`
}

//flame:enum
type GoalStatus string

const (
	GoalActive     GoalStatus = GoalStatus(goalworkflow.GoalActive)
	GoalPaused     GoalStatus = GoalStatus(goalworkflow.GoalPaused)
	GoalBlocked    GoalStatus = GoalStatus(goalworkflow.GoalBlocked)
	GoalCompleting GoalStatus = GoalStatus(goalworkflow.GoalCompleting)
)

type GoalReason struct {
	Code        goalworkflow.GoalReasonCode `json:"code"`
	RunOutcome  runoutcome.Kind             `json:"runOutcome,omitempty"`
	Explanation string                      `json:"explanation,omitempty"`
}

// GoalUsage counts the finished Runs of a Goal and adds up their model calls.
type GoalUsage struct {
	Runs int `json:"runs"`
	UsageSummary
}
type StartGoalRequest struct {
	SessionKey
	SlotVersion   string        `json:"slotVersion"`
	Replace       *GoalTarget   `json:"replace,omitzero"`
	Objective     string        `json:"objective"`
	Model         *SessionModel `json:"model,omitzero"`
	MaxModelCalls *int64        `json:"maxModelCalls,omitzero"`
}
type ReviseGoalRequest struct {
	GoalTarget
	Objective string `json:"objective"`
}
type GoalTarget struct {
	SessionKey
	GoalID  string `json:"goalId"`
	Version string `json:"version"`
}
type GoalSlot struct {
	Current *Goal    `json:"current" wire:"nullable"`
	Version string   `json:"version"`
	Last    *GoalEnd `json:"last,omitzero"`
}
type GoalEnd struct {
	GoalID  string        `json:"goalId"`
	Author  BindingChoice `json:"author"`
	EndedAt time.Time     `json:"endedAt"`
	Cause   GoalEndCause  `json:"cause"`
	Used    GoalUsage     `json:"used"`
}

//flame:enum
type GoalEndCause string

const (
	GoalEndFulfilled GoalEndCause = "fulfilled"
	GoalEndRevised   GoalEndCause = "revised"
	GoalEndCleared   GoalEndCause = "cleared"
)
