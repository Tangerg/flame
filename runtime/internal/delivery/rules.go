package delivery

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListRules(ctx context.Context, in protocol.ListRulesRequest) (*protocol.RuleSet, error) {
	sessionID, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	set, err := s.approvals.ListRules(ctx, sessionID, in.WorkspaceID)
	if err != nil {
		return nil, wireRuleError(err)
	}
	rows := make([]protocol.Rule, 0, len(set.Rules))
	for _, r := range set.Rules {
		if in.Scope != "" && in.Scope != approvalScopes.mustWire(r.Scope().Kind()) || in.Stale != nil && *in.Stale != r.Stale {
			continue
		}
		rows = append(rows, presentRule(r))
	}
	stale := ""
	if in.Stale != nil {
		stale = strconv.FormatBool(*in.Stale)
	}
	page, err := catalogPage(rows, ApprovalListRules, in.PageQuery, []string{in.SessionID, in.WorkspaceID, string(in.Scope), stale, set.Version}, func(entry protocol.Rule) string { return entry.ID })
	if err != nil {
		return nil, err
	}
	return &protocol.RuleSet{Page: *page, Version: set.Version}, nil
}

func presentRule(view approvals.RuleView) protocol.Rule {
	stamp := view.Stamp()
	return protocol.Rule{ID: view.ID(), CreatedAt: stamp.CreatedAt, Version: stamp.Version, Stale: view.Stale, RuleSpec: presentRuleSpec(view.Rule)}
}

func presentRuleSpec(value approval.Rule) protocol.RuleSpec {
	return protocol.RuleSpec{
		RuleScope: protocol.RuleScope{Scope: approvalScopes.mustWire(value.Scope().Kind()), ScopeID: value.Scope().Key()},
		Tool:      presentToolID(value.Tool(), value.SourceFingerprint()), Subject: presentMatchSubject(value.Tool(), value.Subject()),
		Decision: approvalDecisions.mustWire(value.Decision()), ExpiresAt: value.Stamp().ExpiresAt,
	}
}

func presentMatchSubject(ref tool.Ref, subject approval.Subject) protocol.MatchSubject {
	result := protocol.MatchSubject{Kind: approvalSubjects.mustWire(subject.Type)}
	if subject.Type == approval.SubjectAll {
		return result
	}
	result.Field = protocol.MatchField(ref.MatchField())
	switch result.Field {
	case protocol.MatchTools:
		result.Names = strings.Split(subject.Value, ", ")
	case protocol.MatchArguments:
		result.Digest = subject.Value
	default:
		result.WorkspaceID, result.Value = subject.WorkspaceID, subject.Value
	}
	return result
}

func parseMatchSubject(ref tool.Ref, wire protocol.MatchSubject) (approval.Subject, error) {
	kind, ok := approvalSubjects.domain(wire.Kind)
	if !ok {
		return approval.Subject{}, protocol.ErrRuleInvalid
	}
	value := approval.Subject{Type: kind, WorkspaceID: wire.WorkspaceID, Value: wire.Value}
	if kind != approval.SubjectAll && wire.Field != protocol.MatchField(ref.MatchField()) {
		return approval.Subject{}, protocol.ErrRuleInvalid
	}
	switch wire.Field {
	case protocol.MatchTools:
		for _, name := range wire.Names {
			if !tool.ValidModelName(name) {
				return approval.Subject{}, protocol.ErrRuleInvalid
			}
		}
		value.Value = strings.Join(wire.Names, ", ")
	case protocol.MatchArguments:
		value.Value = wire.Digest
	}
	if err := value.Validate(ref.MatchField()); err != nil {
		return approval.Subject{}, wireRuleError(err)
	}
	return value, nil
}

func (s *Handler) PutRule(ctx context.Context, in protocol.PutRuleRequest) (*protocol.Rule, error) {
	var saved approvals.RuleView
	if err := s.putRule(ctx, in, operation.DirectReply(&saved)); err != nil {
		return nil, err
	}
	return new(presentRule(saved)), nil
}

func (s *Handler) commitRule(ctx context.Context, in protocol.PutRuleRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved approvals.RuleView) ([]byte, error) {
		return encodeAtomicResult(outcome.method, new(presentRule(saved)))
	})
	return outcome.settleRefusal(ctx, s.putRule(ctx, in, reply))
}

func (s *Handler) putRule(ctx context.Context, in protocol.PutRuleRequest, complete operation.Reply[approvals.RuleView]) error {
	ref, authority, err := identifyTool(in.Spec.Tool)
	if err != nil {
		return err
	}
	subject, err := parseMatchSubject(ref, in.Spec.Subject)
	if err != nil {
		return err
	}
	scope, ok := approvalScopes.domain(in.Spec.Scope)
	if !ok {
		return protocol.ErrRuleInvalid
	}
	binding, err := approval.RestoreRuleScope(scope, in.Spec.ScopeID)
	if err != nil {
		return wireRuleError(err)
	}
	decision, ok := approvalDecisions.domain(in.Spec.Decision)
	if !ok {
		return protocol.ErrRuleInvalid
	}
	if scope == approval.ScopeWorkspace {
		if _, err = s.sessionWorkspace(ctx, binding.Key(), false); err != nil {
			return err
		}
	}
	if subject.WorkspaceID != "" && scope != approval.ScopeWorkspace {
		if _, err = s.sessionWorkspace(ctx, subject.WorkspaceID, false); err != nil {
			return err
		}
	}
	return wireRuleError(s.approvals.SetRule(ctx, approvals.RuleChange{ID: in.RuleID, RulesVersion: in.RulesVersion,
		Tool: ref, Authority: authority, Subject: subject, Scope: binding, Decision: decision, ExpiresAt: in.Spec.ExpiresAt}, complete))
}

func (s *Handler) RemoveRule(ctx context.Context, in protocol.RemoveRuleRequest) (*protocol.Removed, error) {
	var removed time.Time
	if err := s.approvals.ForgetRule(ctx, in.RuleID, in.Version, operation.DirectReply(&removed)); err != nil {
		return nil, wireRuleError(err)
	}
	return &protocol.Removed{ID: in.RuleID, RemovedAt: removed}, nil
}

func (s *Handler) commitRemoveRule(ctx context.Context, in protocol.RemoveRuleRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(at time.Time) ([]byte, error) {
		return encodeAtomicResult(outcome.method, &protocol.Removed{ID: in.RuleID, RemovedAt: at})
	})
	return outcome.settleRefusal(ctx, wireRuleError(s.approvals.ForgetRule(ctx, in.RuleID, in.Version, reply)))
}

func wireRuleError(err error) error {
	switch {
	case errors.Is(err, approval.ErrRuleConflict):
		return protocol.ErrRuleConflict
	case errors.Is(err, approval.ErrInvalidRule):
		return protocol.NewFailure(protocol.ErrRuleInvalid, err.Error(), err)
	case errors.Is(err, approval.ErrSourceAuthorityChanged):
		return protocol.ErrSourceChanged
	default:
		return wireSessionErr(wirePolicyErr(err))
	}
}
