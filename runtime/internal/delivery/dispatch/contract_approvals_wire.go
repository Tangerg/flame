package dispatch

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func registerApprovalConditions(s *Shapes) {
	for _, typ := range []reflect.Type{typeOf[protocol.RuleScope](), typeOf[protocol.RuleSpec](), typeOf[protocol.Rule]()} {
		s.constraint(ObjectConstraintSpec{GoType: typ, Rules: []ConditionalRule{
			{When: whenEquals("scope", "workspace"), Required: []string{"scopeId"}},
			{When: whenEquals("scope", "session"), Required: []string{"scopeId"}},
			{When: whenEquals("scope", "global"), Forbidden: []string{"scopeId"}},
		}})
	}
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.MatchSubject](), Rules: []ConditionalRule{
		{When: whenEquals("field", "path"), Required: []string{"workspaceId", "value"}, Forbidden: []string{"digest", "names"}},
		{When: whenEquals("field", "command"), Required: []string{"workspaceId", "value"}, Forbidden: []string{"digest", "names"}},
		{When: whenEquals("field", "tools"), Required: []string{"names"}, Forbidden: []string{"workspaceId", "digest", "value"}},
		{When: whenEquals("field", "arguments"), Required: []string{"digest"}, Forbidden: []string{"workspaceId", "names", "value"}},
	}})
}
func registerApprovalSubjectUnion(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.MatchSubject](), Variants: []VariantSpec{
		{Tag: string(protocol.ApprovalSubjectAll)},
		{Tag: string(protocol.ApprovalSubjectExact), Required: []string{"field"}, Optional: []string{"workspaceId", "value", "names", "digest"}},
		{Tag: string(protocol.ApprovalSubjectGlob), Required: []string{"field", "workspaceId", "value"}, AllowedValues: []AllowedValueSet{{Field: "field", Values: []string{"path"}}}},
	}})
}
func registerApprovalValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ToolRef](), Constraints: mcpRemoteToolIdentity()})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListRulesRequest](), Constraints: resourceIdentity("sessionId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.MatchSubject](), Constraints: []FieldConstraint{{Field: "digest", Kind: ConstraintPattern, Value: framevalue.DigestPattern()}, {Field: "value", Kind: ConstraintNonEmpty}, {Field: "workspaceId", Kind: ConstraintNonEmpty}}})
	nonEmpty[protocol.RemoveRuleRequest](s, "ruleId", "version")
	nonEmpty[protocol.PutRuleRequest](s, "rulesVersion", "ruleId")
	nonEmpty[protocol.Rule](s, "id", "version")
	nonEmpty[protocol.RuleSet](s, "version")
}
