package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) GetApprovalMode(ctx context.Context, _ struct{}) (*protocol.Policy, error) {
	policy, err := s.approvals.Policy(ctx, identity.SessionID{})
	if err != nil {
		return nil, err
	}
	return presentPolicy(policy), nil
}

func (s *Handler) GetSessionApprovalMode(ctx context.Context, in protocol.GetSessionRequest) (*protocol.EffectiveMode, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	policy, err := s.approvals.Policy(ctx, id)
	if err != nil {
		return nil, wireSessionErr(err)
	}
	return presentEffectiveMode(policy, in.SessionID), nil
}

func (s *Handler) commitPlanMode(ctx context.Context, in protocol.SetPlanModeRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(next approvals.Policy) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentEffectiveMode(next, in.SessionID))
	})
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	if in.Version == "" {
		return protocol.NewFailure(protocol.ErrInvalidParams, "version is required")
	}
	err = s.approvals.SetPlanMode(ctx, id, in.Version, in.Enabled, s.sessions.ClaimIdleSession, reply)
	return wireSessionMutationErr(wirePolicyErr(err), id)
}

func (s *Handler) commitApprovalMode(ctx context.Context, in protocol.SetApprovalModeRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(next approvals.Policy) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentPolicy(next))
	})
	mode, ok := approvalModes.domain(in.Mode)
	if !ok || in.Version == "" {
		return protocol.NewFailure(protocol.ErrInvalidParams, "mode and version are required")
	}
	return wirePolicyErr(s.approvals.SetDefaultMode(ctx, in.Version, mode, reply))
}

func wirePolicyErr(err error) error {
	if errors.Is(err, approvals.ErrVersionConflict) {
		return protocol.NewFailure(protocol.ErrVersionConflict, "approval policy changed after review", err)
	}
	return err
}

func presentPolicy(policy approvals.Policy) *protocol.Policy {
	out := &protocol.Policy{Version: policy.Version, RulesVersion: policy.RulesVersion, Mode: approvalModes.mustWire(policy.Mode), Gates: presentGates(policy, "")}
	for _, mode := range approval.DefaultModes() {
		out.Allowed = append(out.Allowed, approvalModes.mustWire(mode))
	}
	return out
}

func presentEffectiveMode(policy approvals.Policy, sessionID string) *protocol.EffectiveMode {
	out := &protocol.EffectiveMode{Version: policy.PlanVersion, Base: approvalModes.mustWire(policy.Mode), PlanOnly: policy.PlanOnly, Gates: presentGates(policy, sessionID), RulesVersion: policy.RulesVersion, Restrictions: []string{}}
	if policy.PlanOnly {
		out.Restrictions = []string{"planOnly"}
	}
	return out
}

var approvalScopes = wireVocabulary[approval.Scope, protocol.ApprovalRuleScope]{
	{approval.ScopeSession, protocol.ApprovalRuleScopeSession},
	{approval.ScopeWorkspace, protocol.ApprovalRuleScopeWorkspace},
	{approval.ScopeGlobal, protocol.ApprovalRuleScopeGlobal},
}

var approvalDecisions = wireVocabulary[approval.Decision, protocol.ApprovalRuleDecision]{
	{approval.Allow, protocol.ApprovalRuleDecisionAllow},
	{approval.Deny, protocol.ApprovalRuleDecisionDeny},
}

var approvalSubjects = wireVocabulary[approval.SubjectType, protocol.ApprovalSubjectType]{
	{approval.SubjectAll, protocol.ApprovalSubjectAll},
	{approval.SubjectExact, protocol.ApprovalSubjectExact},
	{approval.SubjectGlob, protocol.ApprovalSubjectGlob},
}

func presentGates(policy approvals.Policy, sessionID string) []protocol.Gate {
	source := protocol.Ref{Type: "Policy", ID: "default"}
	cause := "defaultMode"
	if policy.PlanOnly {
		source = protocol.Ref{Type: "EffectiveMode", ID: sessionID}
		cause = "planOnly"
	}
	mode := policy.EffectiveMode()
	gate := func(op protocol.GateOperation, class tool.SafetyClass, reviewable bool) protocol.Gate {
		return protocol.Gate{Operation: op, Cause: cause, Source: source, Verdict: approvalGates.mustWire(approval.GateFor(class, mode, reviewable))}
	}
	return []protocol.Gate{
		gate(protocol.GateRead, tool.SafetyClassSafe, false),
		gate(protocol.GateEdit, tool.SafetyClassWrite, true),
		gate(protocol.GateShell, tool.SafetyClassExec, true),
		gate(protocol.GateNetwork, tool.SafetyClassNetwork, false),
		gate(protocol.GateExternal, tool.SafetyClassExec, false),
	}
}

var approvalGates = wireVocabulary[approval.GateAction, protocol.GateVerdict]{
	{approval.GatePass, protocol.GateAllow},
	{approval.GatePrompt, protocol.GateAsk},
	{approval.GateReview, protocol.GateReview},
	{approval.GateDeny, protocol.GateDeny},
}

var approvalModes = wireVocabulary[approval.Mode, protocol.ApprovalMode]{
	{approval.ModeSafe, protocol.ApprovalModeSafe},
	{approval.ModeBalanced, protocol.ApprovalModeBalanced},
	{approval.ModeAuto, protocol.ApprovalModeAuto},
	{approval.ModeYolo, protocol.ApprovalModeYolo},
}
