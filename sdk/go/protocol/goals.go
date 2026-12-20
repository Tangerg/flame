package protocol

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type Goal struct {
	GoalTarget
	Author        Source        `json:"author"`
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

type GoalUsage struct {
	Runs  string     `json:"runs"`
	Calls string     `json:"calls"`
	Usage TokenUsage `json:"usage"`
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
	GoalID  string       `json:"goalId"`
	Author  Source       `json:"author"`
	EndedAt time.Time    `json:"endedAt"`
	Cause   GoalEndCause `json:"cause"`
	Used    GoalUsage    `json:"used"`
}

//flame:enum
type GoalEndCause string

const (
	GoalEndFulfilled GoalEndCause = "fulfilled"
	GoalEndRevised   GoalEndCause = "revised"
	GoalEndCleared   GoalEndCause = "cleared"
)
