package protocol

import (
	"encoding/json/jsontext"
	"time"

	"github.com/Tangerg/flame/sdk/go/question"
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
	Kind          RequestKind    `json:"kind"`
	Options       RequestOptions `json:"options,omitzero"`
	Answer        Action         `json:"answer"`
	RequiredCount int            `json:"requiredCount"`
}

type RequestOptions struct {
	Proposal      *Proposal        `json:"proposal,omitzero"`
	EditablePaths []string         `json:"editablePaths,omitzero"`
	Remember      []RememberChoice `json:"remember,omitzero"`
	Fields        []question.Field `json:"fields,omitzero"`
	Plan          *Plan            `json:"plan,omitzero"`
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
)

// Proposal is one exact Tool call. Title is the display name that the Tool
// declares, if it declares one.
type Proposal struct {
	Tool        ToolID         `json:"tool"`
	Title       string         `json:"title,omitempty"`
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

//flame:enum
type AnswerDecision string

const (
	DecisionAllow          AnswerDecision = "allow"
	DecisionDeny           AnswerDecision = "deny"
	DecisionAnswer         AnswerDecision = "answer"
	DecisionApprovePlan    AnswerDecision = "approvePlan"
	DecisionRequestChanges AnswerDecision = "requestChanges"
	DecisionRejectPlan     AnswerDecision = "rejectPlan"
)

// Answer closes one Request. Its Values answer the Fields of a question, one
// for each in the same order. A person who declines to answer leaves them all
// empty.
type Answer struct {
	RequestID string           `json:"requestId"`
	Decision  AnswerDecision   `json:"decision"`
	Values    []question.Value `json:"values,omitzero"`
	Preview   *Preview         `json:"preview,omitzero"`
	Reason    string           `json:"reason,omitempty"`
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
	ResolvedByTimeout    ResolvedBy = "timeout"
	ResolvedByCancel     ResolvedBy = "cancel"
	ResolvedBySuperseded ResolvedBy = "superseded"
)

// Resolution says how a request ended. It has a decision when the owner made
// one.
type Resolution struct {
	Decision       AnswerDecision   `json:"decision,omitzero"`
	ResolvedBy     ResolvedBy       `json:"resolvedBy"`
	At             time.Time        `json:"at"`
	Values         []question.Value `json:"values,omitzero"`
	Reason         string           `json:"reason,omitempty"`
	RuleID         string           `json:"ruleId,omitempty"`
	ProposalDigest string           `json:"proposalDigest,omitempty"`
}

type ResolvedRequest struct {
	RequestID string `json:"requestId"`
	ItemID    string `json:"itemId"`
	Resolution
}

type RespondRunRequest struct {
	SessionKey
	RootRunID string       `json:"rootRunId"`
	Condition string       `json:"condition"`
	Answers   []Answer     `json:"answers"`
	Input     []InputBlock `json:"input,omitempty"`
}

type Responded struct {
	RootRunID   string            `json:"rootRunId"`
	Resolutions []ResolvedRequest `json:"resolutions"`
	Delivery    *Delivery         `json:"delivery,omitzero"`
}

const MaxAnswerBatch = 64
