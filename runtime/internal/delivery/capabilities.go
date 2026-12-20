package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (e *Endpoint) enforceCapabilities(meta MethodMeta, members protocol.WireMembers) protocol.Failure {
	for _, rule := range meta.CapabilityRules {
		if !matchesAll(rule.When, members) {
			continue
		}
		missing := missingFeatures(e.target.features.keys(), rule.Requires)
		if len(missing) != 0 {
			return unavailableFeatures(missing)
		}
	}
	return nil
}

func matchesAll(conditions []FieldCondition, members protocol.WireMembers) bool {
	for _, condition := range conditions {
		if !condition.matches(members) {
			return false
		}
	}
	return true
}

func (f FieldCondition) matches(members protocol.WireMembers) bool {
	path := protocol.WirePointer(f.Field)
	switch f.Operator {
	case OperatorPresent:
		return members.Has(path)
	case OperatorEquals:
		return members.StringEquals(path, f.Value)
	case OperatorTrue:
		return members.IsTrue(path)
	default:
		return false
	}
}
