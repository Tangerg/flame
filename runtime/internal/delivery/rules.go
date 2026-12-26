package delivery

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListRules(ctx context.Context, in protocol.ListRulesRequest) (*protocol.Page[protocol.Rule], error) {
	sessionID, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	rules, err := s.approvals.ListRules(ctx, sessionID, in.WorkspaceID)
	if errors.Is(err, approval.ErrInvalidRule) {
		return nil, protocol.ErrInvalidParams
	}
	if err != nil {
		return nil, wireSessionErr(err)
	}
	rows := make([]protocol.Rule, 0, len(rules))
	for _, r := range rules {
		if in.Scope != "" && in.Scope != approvalScopes.mustWire(r.Scope().Kind()) || in.Stale != nil && *in.Stale != r.Stale {
			continue
		}
		rows = append(rows, presentRule(r))
	}
	stale := ""
	if in.Stale != nil {
		stale = strconv.FormatBool(*in.Stale)
	}
	return catalogPage(ctx, s, rows, ApprovalListRules, in.PageQuery, []string{in.SessionID, in.WorkspaceID, string(in.Scope), stale}, func(entry protocol.Rule) string { return entry.ID })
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

func (s *Handler) commitRule(ctx context.Context, in protocol.PutRuleRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(saved approvals.RuleView) ([]byte, error) {
		return encodeAtomicResult(outcome.method, new(presentRule(saved)))
	})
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
		if _, err = s.workspaceDiscovery.Require(ctx, binding.Key()); err != nil {
			return workspaceTargetError(err, protocol.ErrRuleInvalid)
		}
	}
	if subject.WorkspaceID != "" && scope != approval.ScopeWorkspace {
		if _, err = s.workspaceDiscovery.Require(ctx, subject.WorkspaceID); err != nil {
			return workspaceTargetError(err, protocol.ErrRuleInvalid)
		}
	}
	change := approvals.RuleChange{Tool: ref, Authority: authority, Subject: subject, Scope: binding, Decision: decision, ExpiresAt: in.Spec.ExpiresAt}
	if in.Replaces != nil {
		change.Replaces = ruleTarget(*in.Replaces)
	}
	return wireRuleError(s.approvals.PutRule(ctx, change, reply))
}

func ruleTarget(wire protocol.RuleTarget) approval.RuleTarget {
	return approval.RuleTarget{ID: wire.RuleID, Version: wire.Version}
}

func (s *Handler) commitRemoveRule(ctx context.Context, in protocol.RuleTarget, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(at time.Time) ([]byte, error) {
		return encodeAtomicResult(outcome.method, &protocol.Removed{ID: in.RuleID, RemovedAt: at})
	})
	return wireRuleError(s.approvals.RemoveRule(ctx, ruleTarget(in), reply))
}

func wireRuleError(err error) error {
	switch {
	case errors.Is(err, approval.ErrRuleConflict):
		return protocol.ErrRuleConflict
	case errors.Is(err, approval.ErrRuleChanged):
		return protocol.NewFailure(protocol.ErrVersionConflict, "the rule was changed or removed after it was read", err)
	case errors.Is(err, approval.ErrInvalidRule):
		return protocol.NewFailure(protocol.ErrRuleInvalid, err.Error(), err)
	case errors.Is(err, approval.ErrSourceAuthorityChanged):
		return protocol.ErrSourceChanged
	default:
		return wireSessionErr(err)
	}
}
