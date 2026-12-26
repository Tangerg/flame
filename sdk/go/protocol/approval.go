package protocol

import "time"

type RuleScope struct {
	Scope   ApprovalRuleScope `json:"scope"`
	ScopeID string            `json:"scopeId,omitempty"`
}

type RuleSpec struct {
	RuleScope
	Tool      ToolID               `json:"tool"`
	Subject   MatchSubject         `json:"subject"`
	Decision  ApprovalRuleDecision `json:"decision"`
	ExpiresAt time.Time            `json:"expiresAt,omitzero"`
}

type Rule struct {
	RuleSpec
	ID        string    `json:"id"`
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	Stale     bool      `json:"stale"`
}

//flame:enum
type ApprovalRuleScope string

const (
	ApprovalRuleScopeSession   ApprovalRuleScope = "session"
	ApprovalRuleScopeWorkspace ApprovalRuleScope = "workspace"
	ApprovalRuleScopeGlobal    ApprovalRuleScope = "global"
)

//flame:enum
type ApprovalRuleDecision string

const (
	ApprovalRuleDecisionAllow ApprovalRuleDecision = "allow"
	ApprovalRuleDecisionDeny  ApprovalRuleDecision = "deny"
)

type ListRulesRequest struct {
	PageQuery
	SessionID   string            `json:"sessionId,omitempty"`
	WorkspaceID string            `json:"workspaceId,omitempty"`
	Scope       ApprovalRuleScope `json:"scope,omitempty"`
	Stale       *bool             `json:"stale,omitzero"`
}

// RuleTarget is a rule as the caller read it.
type RuleTarget struct {
	RuleID  string `json:"ruleId"`
	Version string `json:"version"`
}

// PutRuleRequest decides about the calls that Spec covers. A rule that already
// covers them has to be named in Replaces.
type PutRuleRequest struct {
	Spec     RuleSpec    `json:"spec"`
	Replaces *RuleTarget `json:"replaces,omitzero"`
}

//flame:enum
type ApprovalMode string

const (
	ApprovalModeSafe     ApprovalMode = "safe"
	ApprovalModeBalanced ApprovalMode = "balanced"
	ApprovalModeAuto     ApprovalMode = "auto"
	ApprovalModeYolo     ApprovalMode = "yolo"
)

type SetApprovalModeRequest struct {
	Version string       `json:"version"`
	Mode    ApprovalMode `json:"mode"`
}

type SetPlanModeRequest struct {
	SessionID string `json:"sessionId"`
	Version   string `json:"version"`
	Enabled   bool   `json:"enabled"`
}

//flame:enum
type GateVerdict string

const (
	GateAllow  GateVerdict = "allow"
	GateAsk    GateVerdict = "ask"
	GateDeny   GateVerdict = "deny"
	GateReview GateVerdict = "review"
)

//flame:enum
type GateOperation string

const (
	GateRead     GateOperation = "read"
	GateEdit     GateOperation = "edit"
	GateShell    GateOperation = "shell"
	GateNetwork  GateOperation = "network"
	GateExternal GateOperation = "external"
)

type Gate struct {
	Operation GateOperation `json:"operation"`
	Verdict   GateVerdict   `json:"verdict"`
	Cause     string        `json:"cause"`
	Source    Ref           `json:"source"`
}

type Policy struct {
	Version string         `json:"version"`
	Mode    ApprovalMode   `json:"mode"`
	Allowed []ApprovalMode `json:"allowed"`
	Gates   []Gate         `json:"gates"`
}

type EffectiveMode struct {
	Version      string       `json:"version"`
	Base         ApprovalMode `json:"base"`
	PlanOnly     bool         `json:"planOnly"`
	Gates        []Gate       `json:"gates"`
	Restrictions []string     `json:"restrictions"`
}

type MatchSubject struct {
	Kind        ApprovalSubjectType `json:"kind"`
	Field       MatchField          `json:"field,omitempty"`
	WorkspaceID string              `json:"workspaceId,omitempty"`
	Value       string              `json:"value,omitempty"`
	Names       []string            `json:"names,omitempty"`
	Digest      string              `json:"digest,omitempty"`
}

//flame:enum
type ApprovalSubjectType string

const (
	ApprovalSubjectAll   ApprovalSubjectType = "all"
	ApprovalSubjectExact ApprovalSubjectType = "exact"
	ApprovalSubjectGlob  ApprovalSubjectType = "glob"
)
