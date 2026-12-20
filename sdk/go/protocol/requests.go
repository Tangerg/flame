package protocol

import (
	"encoding/json/jsontext"
	"time"
)

type ListRequestsRequest struct {
	PageQuery
	SessionID string      `json:"sessionId,omitempty"`
	HistoryID string      `json:"historyId,omitempty"`
	RootRunID string      `json:"rootRunId,omitempty"`
	Kind      RequestKind `json:"kind,omitempty"`
}

type GetRequestRequest struct {
	SessionKey
	RequestID string `json:"requestId"`
}

type OpenSetRequest struct {
	SessionKey
	RootRunID string `json:"rootRunId"`
}

type PreviewRequest struct {
	SessionKey
	RequestID  string               `json:"requestId"`
	Condition  string               `json:"condition"`
	Decision   ApprovalRuleDecision `json:"decision"`
	Arguments  jsontext.Value       `json:"arguments,omitzero"`
	RememberID string               `json:"rememberId,omitempty"`
}

//flame:enum
type RequestKind string

const (
	RequestApproval    RequestKind = "approval"
	RequestQuestion    RequestKind = "question"
	RequestPlanReview  RequestKind = "planReview"
	RequestUnavailable RequestKind = "unavailable"
)

type Request struct {
	SessionKey
	ID            string         `json:"id"`
	RootRunID     string         `json:"rootRunId"`
	RunID         string         `json:"runId"`
	ItemID        string         `json:"itemId"`
	CreatedAt     time.Time      `json:"createdAt"`
	ExpiresAt     time.Time      `json:"expiresAt,omitzero"`
	Kind          RequestKind    `json:"kind"`
	Prompt        string         `json:"prompt"`
	Options       RequestOptions `json:"options"`
	Answer        Action         `json:"answer"`
	RequiredCount int            `json:"requiredCount"`
}

type RequestOptions struct {
	Proposal      *Proposal        `json:"proposal,omitzero"`
	EditablePaths []string         `json:"editablePaths,omitzero"`
	Allowed       []AnswerDecision `json:"allowed,omitzero"`
	Remember      []RememberChoice `json:"remember,omitzero"`
	Fields        []Field          `json:"fields,omitzero"`
	CanDecline    *bool            `json:"canDecline,omitzero"`
	Plan          *Plan            `json:"plan,omitzero"`
	Digest        string           `json:"digest,omitempty"`
	Reason        string           `json:"reason,omitempty"`
	CanReadDetail *bool            `json:"canReadDetail,omitzero"`
}

type RememberChoice struct {
	ID string `json:"id"`
	RuleScope
	Subject                 MatchSubject `json:"subject"`
	Label                   string       `json:"label"`
	RequiresExplicitConsent bool         `json:"requiresExplicitConsent"`
}

type Preview struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expiresAt"`
	Condition string    `json:"condition"`
}

type Risk struct {
	Level      RiskLevel `json:"level"`
	Reasons    []string  `json:"reasons"`
	Reversible bool      `json:"reversible"`
}

//flame:enum
type RiskLevel string

const (
	RiskLow      RiskLevel = "low"
	RiskMedium   RiskLevel = "medium"
	RiskHigh     RiskLevel = "high"
	RiskCritical RiskLevel = "critical"
	RiskUnknown  RiskLevel = "unknown"
)

type Proposal struct {
	Tool        ToolID         `json:"tool"`
	Target      Ref            `json:"target"`
	TargetLabel string         `json:"targetLabel"`
	Arguments   jsontext.Value `json:"arguments"`
	Schema      jsontext.Value `json:"schema"`
	Digest      string         `json:"digest"`
	Risk        Risk           `json:"risk"`
	Effects     []string       `json:"effects"`
}

type ApprovalPreview struct {
	Preview   Preview              `json:"preview"`
	Proposal  Proposal             `json:"proposal"`
	Decision  ApprovalRuleDecision `json:"decision"`
	Rule      *RuleSpec            `json:"rule,omitzero"`
	Conflicts []string             `json:"conflicts"`
}

type Choice struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

//flame:enum
type FieldKind string

const (
	FieldText    FieldKind = "text"
	FieldInteger FieldKind = "integer"
	FieldBoolean FieldKind = "boolean"
	FieldSingle  FieldKind = "single"
	FieldMulti   FieldKind = "multi"
)

type Field struct {
	ID          string    `json:"id"`
	Label       string    `json:"label"`
	Description string    `json:"description,omitempty"`
	Kind        FieldKind `json:"kind"`
	Required    bool      `json:"required"`
	Sensitive   bool      `json:"sensitive"`
	Choices     []Choice  `json:"choices,omitempty"`
	AllowCustom bool      `json:"allowCustom,omitzero"`
	Min         *int      `json:"min,omitzero"`
	Max         *int      `json:"max,omitzero"`
	MaxBytes    *int      `json:"maxBytes,omitzero"`
}

type Value struct {
	FieldID    string   `json:"fieldId"`
	Text       *string  `json:"text,omitzero"`
	Integer    *int     `json:"integer,omitzero"`
	Boolean    *bool    `json:"boolean,omitzero"`
	ChoiceID   string   `json:"choiceId,omitempty"`
	ChoiceIDs  []string `json:"choiceIds,omitzero"`
	CustomText *string  `json:"customText,omitzero"`
}

//flame:enum
type AnswerDecision string

const (
	DecisionAllow          AnswerDecision = "allow"
	DecisionDeny           AnswerDecision = "deny"
	DecisionAnswer         AnswerDecision = "answer"
	DecisionDecline        AnswerDecision = "decline"
	DecisionApprovePlan    AnswerDecision = "approvePlan"
	DecisionRequestChanges AnswerDecision = "requestChanges"
	DecisionRejectPlan     AnswerDecision = "rejectPlan"
)

type Answer struct {
	RequestID string         `json:"requestId"`
	Decision  AnswerDecision `json:"decision"`
	Values    []Value        `json:"values,omitzero"`
	Preview   *Preview       `json:"preview,omitzero"`
	Reason    string         `json:"reason,omitempty"`
}

type AnswerSet struct {
	SessionKey
	RootRunID     string    `json:"rootRunId"`
	Requests      []Request `json:"requests"`
	Condition     string    `json:"condition,omitempty"`
	RequiredCount int       `json:"requiredCount"`
}

//flame:enum
type ResolvedBy string

const (
	ResolvedByOwner      ResolvedBy = "owner"
	ResolvedByPolicy     ResolvedBy = "policy"
	ResolvedByTimeout    ResolvedBy = "timeout"
	ResolvedByCancel     ResolvedBy = "cancel"
	ResolvedBySuperseded ResolvedBy = "superseded"
)

type Resolution struct {
	RequestID      string     `json:"requestId"`
	ItemID         string     `json:"itemId"`
	Decision       string     `json:"decision"`
	ResolvedBy     ResolvedBy `json:"resolvedBy"`
	At             time.Time  `json:"at"`
	Values         []Value    `json:"values,omitzero"`
	Reason         string     `json:"reason,omitempty"`
	RuleID         string     `json:"ruleId,omitempty"`
	ProposalDigest string     `json:"proposalDigest,omitempty"`
}

type RespondRunRequest struct {
	SessionKey
	RootRunID string       `json:"rootRunId"`
	Condition string       `json:"condition"`
	Answers   []Answer     `json:"answers"`
	Input     []InputBlock `json:"input,omitempty"`
}

//flame:enum
type ResponseNext string

const (
	ResponseResuming ResponseNext = "resuming"
	ResponseStopping ResponseNext = "stopping"
	ResponseFinished ResponseNext = "finished"
)

type Responded struct {
	RootRunID   string       `json:"rootRunId"`
	Resolutions []Resolution `json:"resolutions"`
	Delivery    *Delivery    `json:"delivery,omitzero"`
	Next        ResponseNext `json:"next"`
}

const MaxAnswerBatch = 64
