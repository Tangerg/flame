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
	Proposal *Proposal `json:"proposal,omitzero"`
	// EditableFields lists top-level argument names. Under these fields only
	// existing scalar values may change. The replacement is the full object.
	EditableFields []string         `json:"editableFields,omitzero"`
	Remember       []RememberChoice `json:"remember,omitzero"`
	// Asker is set when an MCP server asks and not the model. Such a question can
	// have no Fields: it then only asks for consent.
	Asker  *question.Asker  `json:"asker,omitzero"`
	Fields []question.Field `json:"fields,omitzero"`
	Plan   *Plan            `json:"plan,omitzero"`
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
	Level   RiskLevel `json:"level"`
	Reasons []string  `json:"reasons"`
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
// declares, if it declares one. TargetLabel names what the call acts on, and is
// empty for a Tool that does not say.
type Proposal struct {
	Tool        ToolID         `json:"tool"`
	Title       string         `json:"title,omitempty"`
	TargetLabel string         `json:"targetLabel,omitempty"`
	Arguments   jsontext.Value `json:"arguments"`
	Digest      string         `json:"digest"`
	Risk        Risk           `json:"risk"`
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
	DecisionDecline        AnswerDecision = "decline"
	DecisionApprovePlan    AnswerDecision = "approvePlan"
	DecisionRequestChanges AnswerDecision = "requestChanges"
	DecisionRejectPlan     AnswerDecision = "rejectPlan"
)

// Answer closes one Request. Its Values answer the Fields of a question, one
// for each in the same order; an empty one leaves its Field unanswered. A
// person who wants to answer none of them declines the question.
type Answer struct {
	RequestID string           `json:"requestId"`
	Decision  AnswerDecision   `json:"decision"`
	Values    []question.Value `json:"values,omitzero"`
	Preview   *Preview         `json:"preview,omitzero"`
	Reason    string           `json:"reason,omitempty"`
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
