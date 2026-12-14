package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) GetApprovalMode(ctx context.Context) (*protocol.ApprovalModeResult, error) {
	m, err := s.approvals.DefaultMode(ctx)
	if err != nil {
		return nil, err
	}
	mode, ok := approvalModes.wire(m)
	if !ok {
		return nil, fmt.Errorf("delivery: %w: %q", approval.ErrInvalidMode, m)
	}
	return approvalModeResult(mode), nil
}

func (s *Handler) GetSessionApprovalMode(ctx context.Context, in protocol.GetSessionRequest) (*protocol.SessionApprovalModeResult, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	m, err := s.approvals.SessionMode(ctx, sessionID)
	if err != nil {
		return nil, wireSessionErr(err)
	}
	if m == approval.ModePlan {
		return &protocol.SessionApprovalModeResult{Mode: protocol.SessionApprovalModePlan}, nil
	}
	mode, ok := approvalModes.wire(m)
	if !ok {
		return nil, fmt.Errorf("delivery: %w: %q", approval.ErrInvalidMode, m)
	}
	return &protocol.SessionApprovalModeResult{Mode: protocol.SessionApprovalMode(mode)}, nil
}

func (s *Handler) SetPlanMode(ctx context.Context, in protocol.SetPlanModeRequest) error {
	return s.setPlanMode(ctx, in, operation.DirectReply(new(struct{})))
}

func (s *Handler) commitPlanMode(ctx context.Context, in protocol.SetPlanModeRequest, outcome atomicOutcome) error {
	return outcome.settleRefusal(ctx, s.setPlanMode(ctx, in, outcome.acknowledgement()))
}

func (s *Handler) setPlanMode(ctx context.Context, in protocol.SetPlanModeRequest, complete operation.Reply[struct{}]) error {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	return wireSessionMutationErr(s.approvals.SetPlanMode(ctx, sessionID, in.Enabled, s.sessions.ClaimIdleSession, complete), sessionID)
}

func (s *Handler) SetApprovalMode(ctx context.Context, in protocol.SetApprovalModeRequest) (*protocol.ApprovalModeResult, error) {
	if err := s.setApprovalMode(ctx, in, operation.DirectReply(new(struct{}))); err != nil {
		return nil, err
	}
	return approvalModeResult(in.Mode), nil
}

func (s *Handler) commitApprovalMode(ctx context.Context, in protocol.SetApprovalModeRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(struct{}) ([]byte, error) {
		return encodeAtomicResult(outcome.method, approvalModeResult(in.Mode))
	})
	return outcome.settleRefusal(ctx, s.setApprovalMode(ctx, in, reply))
}

func (s *Handler) setApprovalMode(ctx context.Context, in protocol.SetApprovalModeRequest, complete operation.Reply[struct{}]) error {
	mode, ok := approvalModes.domain(in.Mode)
	if !ok {
		return protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("unknown approval mode %q", in.Mode))
	}
	return s.approvals.SetDefaultMode(ctx, mode, complete)
}

func approvalModeResult(mode protocol.ApprovalMode) *protocol.ApprovalModeResult {
	return &protocol.ApprovalModeResult{Mode: mode, Modes: presentApprovalModePolicies()}
}

func (s *Handler) ListApprovalRules(ctx context.Context, in protocol.ListApprovalRulesRequest) (*protocol.ListApprovalRulesResult, error) {
	sessionID, parseErr := optionalSessionParameter(in.SessionID)
	if parseErr != nil {
		return nil, parseErr
	}
	rules, err := s.approvals.ListRules(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.ApprovalRule, 0, len(rules))
	for _, r := range rules {
		wire, err := presentApprovalRule(r)
		if err != nil {
			return nil, err
		}
		out = append(out, wire)
	}
	return &protocol.ListApprovalRulesResult{Rules: out}, nil
}

func (s *Handler) ForgetApprovalRule(ctx context.Context, in protocol.ForgetApprovalRuleRequest) error {
	return s.forgetApprovalRule(ctx, in, operation.DirectReply(new(struct{})))
}

func (s *Handler) commitForgetApprovalRule(ctx context.Context, in protocol.ForgetApprovalRuleRequest, outcome atomicOutcome) error {
	return outcome.settleRefusal(ctx, s.forgetApprovalRule(ctx, in, outcome.acknowledgement()))
}

func (s *Handler) forgetApprovalRule(ctx context.Context, in protocol.ForgetApprovalRuleRequest, complete operation.Reply[struct{}]) error {
	var expected *approval.Decision
	if in.ExpectedDecision != nil {
		decision, ok := approvalDecisions.domain(*in.ExpectedDecision)
		if !ok {
			return protocol.NewFailure(protocol.ErrInvalidParams, "invalid expected approval decision")
		}
		expected = &decision
	}
	return s.approvals.ForgetRule(ctx, in.ID, expected, complete)
}

func presentApprovalRule(r approvals.RuleView) (protocol.ApprovalRule, error) {
	scope, ok := approvalScopes.wire(r.Scope)
	if !ok {
		return protocol.ApprovalRule{}, fmt.Errorf("approval.listRules: unsupported scope %q", r.Scope)
	}
	decision, ok := approvalDecisions.wire(r.Decision)
	if !ok {
		return protocol.ApprovalRule{}, fmt.Errorf("approval.listRules: unsupported decision %q", r.Decision)
	}
	ref, err := presentToolRef(r.Tool)
	if err != nil {
		return protocol.ApprovalRule{}, err
	}
	wire := protocol.ApprovalRule{
		ID:    r.ID,
		Scope: scope,
		Tool:  ref, ModelName: r.Tool.ModelName(), Stale: r.Stale,
		Dir:      r.WorkspaceDir,
		Subject:  protocol.ApprovalSubject{Type: approvalSubjects.mustWire(r.Subject.Type), Value: r.Subject.Value},
		Decision: decision,
	}
	return wire, nil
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

var approvalVerdicts = wireVocabulary[approval.Decision, protocol.ApprovalDecision]{
	{approval.Allow, protocol.ApprovalApprove},
	{approval.Deny, protocol.ApprovalDeny},
}

var approvalSubjects = wireVocabulary[approval.SubjectType, protocol.ApprovalSubjectType]{
	{approval.SubjectAll, protocol.ApprovalSubjectAll},
	{approval.SubjectExact, protocol.ApprovalSubjectExact},
	{approval.SubjectGlob, protocol.ApprovalSubjectGlob},
}

func presentApprovalModePolicies() []protocol.ApprovalModePolicy {
	modes := approval.DefaultModes()
	out := make([]protocol.ApprovalModePolicy, 0, len(modes))
	for _, mode := range modes {
		out = append(out, protocol.ApprovalModePolicy{
			Mode:    approvalModes.mustWire(mode),
			Write:   presentApprovalGate(approval.GateFor(tool.SafetyClassWrite, mode)),
			Exec:    presentApprovalGate(approval.GateFor(tool.SafetyClassExec, mode)),
			Network: presentApprovalGate(approval.GateFor(tool.SafetyClassNetwork, mode)),
		})
	}
	return out
}

func presentApprovalGate(gate approval.GateAction) protocol.ApprovalGate {
	switch gate {
	case approval.GatePass:
		return protocol.ApprovalGatePass
	case approval.GatePrompt:
		return protocol.ApprovalGatePrompt
	case approval.GateReview:
		return protocol.ApprovalGateReview
	case approval.GateDeny:
		return protocol.ApprovalGateDeny
	default:
		panic(fmt.Sprintf("delivery: unknown approval gate %q", gate))
	}
}

var approvalModes = wireVocabulary[approval.Mode, protocol.ApprovalMode]{
	{approval.ModeSafe, protocol.ApprovalModeSafe},
	{approval.ModeBalanced, protocol.ApprovalModeBalanced},
	{approval.ModeAuto, protocol.ApprovalModeAuto},
	{approval.ModeYolo, protocol.ApprovalModeYolo},
}

func rememberScopeFromWire(s protocol.RememberScopeKind) (approval.Scope, bool) {
	switch s {
	case protocol.RememberSession:
		return approval.ScopeSession, true
	case protocol.RememberWorkspace:
		return approval.ScopeWorkspace, true
	case protocol.RememberGlobal:
		return approval.ScopeGlobal, true
	}
	return "", false
}

func (s *Handler) SetApprovalRule(ctx context.Context, in protocol.SetApprovalRuleRequest) error {
	return s.setApprovalRule(ctx, in, operation.DirectReply(new(struct{})))
}

func (s *Handler) commitApprovalRule(ctx context.Context, in protocol.SetApprovalRuleRequest, outcome atomicOutcome) error {
	return outcome.settleRefusal(ctx, s.setApprovalRule(ctx, in, outcome.acknowledgement()))
}

func (s *Handler) setApprovalRule(ctx context.Context, in protocol.SetApprovalRuleRequest, complete operation.Reply[struct{}]) error {
	sessionID, parseErr := optionalSessionParameter(in.SessionID)
	if parseErr != nil {
		return parseErr
	}
	ref, err := toolRefFromWire(in.Tool)
	if err != nil {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error())
	}
	scope, scopeKnown := approvalScopes.domain(in.Scope)
	decision, decisionKnown := approvalDecisions.domain(in.Decision)
	subject, subjectKnown := approvalSubjects.domain(in.Subject.Type)
	if !scopeKnown || !decisionKnown || !subjectKnown {
		return protocol.NewFailure(protocol.ErrInvalidParams, "invalid approval rule")
	}
	err = s.approvals.SetRule(ctx, approvals.RuleChange{
		Tool: ref, Scope: scope, SessionID: sessionID,
		Subject: approval.Subject{Type: subject, Value: in.Subject.Value}, Decision: decision,
	}, complete)
	if errors.Is(err, approval.ErrInvalidRule) {
		return protocol.InvalidParameters(err)
	}
	return wireSessionErr(err)
}
