package protocol

import (
	"encoding/json/jsontext"
	"time"
)

type Ref struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type Source struct {
	InstallationID string `json:"installationId"`
	Release        string `json:"release"`
	ContributionID string `json:"contributionId"`
	Contract       string `json:"contract"`
	ContractDigest string `json:"contractDigest"`
}

type Receipt struct {
	Source      *Source   `json:"source,omitzero"`
	Operation   string    `json:"operation,omitempty"`
	Scope       string    `json:"scope"`
	Key         string    `json:"key"`
	Method      string    `json:"method"`
	RequestID   string    `json:"requestId"`
	DecidedAt   time.Time `json:"decidedAt"`
	LookupUntil time.Time `json:"lookupUntil,omitzero"`
	Refs        []Ref     `json:"refs"`
}

type GetCommandRequest struct {
	Key           string `json:"key"`
	WaitMs        int    `json:"waitMs,omitzero"`
	IncludeResult *bool  `json:"includeResult,omitzero"`
}

type RetireCommandRequest struct {
	Key string `json:"key"`
}

type Retirement struct {
	Key       string    `json:"key"`
	RetiredAt time.Time `json:"retiredAt"`
	Prior     string    `json:"prior"`
}

type CommandBody struct {
	State string `json:"state"`
	Refs  []Ref  `json:"refs"`
}

type PluginFailure struct {
	Source    Source `json:"source"`
	Operation string `json:"operation"`
	PluginCallFailure
}

//flame:enum
type Recovery string

const (
	RecoverFix         Recovery = "fix"
	RecoverRefresh     Recovery = "refresh"
	RecoverLookup      Recovery = "lookup"
	RecoverWait        Recovery = "wait"
	RecoverReauthorize Recovery = "reauthorize"
	RecoverUpgrade     Recovery = "upgrade"
	RecoverReview      Recovery = "review"
	RecoverNone        Recovery = "none"
)

type FailureData struct {
	Code         string         `json:"code"`
	Message      string         `json:"message"`
	Recovery     Recovery       `json:"recovery"`
	Recorded     *bool          `json:"recorded,omitzero"`
	RequestID    string         `json:"requestId,omitempty"`
	Field        string         `json:"field,omitempty"`
	Ref          *Ref           `json:"ref,omitzero"`
	Limit        string         `json:"limit,omitempty"`
	RetryAfterMS int64          `json:"retryAfterMs,omitzero"`
	Plugin       *PluginFailure `json:"plugin,omitzero"`
	Effects      []Effect       `json:"effects,omitempty"`
}

const PluginRefused = "plugin_refused"

type CommandDecision struct {
	Failure *FailureData   `json:"failure,omitzero"`
	State   string         `json:"state"`
	Receipt Receipt        `json:"receipt"`
	Value   jsontext.Value `json:"value,omitzero"`
}

type CommandLookup struct {
	Key        string           `json:"key"`
	State      string           `json:"state"`
	Receipt    *Receipt         `json:"receipt,omitzero"`
	Decision   *CommandDecision `json:"decision,omitzero"`
	Rejection  *ProblemData     `json:"rejection,omitzero"`
	Body       *CommandBody     `json:"body,omitzero"`
	Outcome    string           `json:"outcome,omitempty"`
	Retirement *Retirement      `json:"retirement,omitzero"`
}
