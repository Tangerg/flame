package delivery

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Name string

func (n Name) Valid() bool {
	segments := strings.Split(string(n), ".")
	return len(segments) >= 2 && !slices.Contains(segments, "")
}

func (n Name) String() string { return string(n) }

type MethodKind string

const (
	kindUnary  MethodKind = "unary"
	KindStream MethodKind = "stream"
)

func (m MethodKind) String() string { return string(m) }

type OperationKind string

const (
	OperationQuery        OperationKind = "query"
	OperationCommand      OperationKind = "command"
	OperationSubscription OperationKind = "subscription"
	OperationExtension    OperationKind = "extension"
)

func (o OperationKind) String() string { return string(o) }

type IdempotencyPolicy string

const (
	idempotencyNone         IdempotencyPolicy = "none"
	idempotencyOwnerRuntime IdempotencyPolicy = "ownerRuntime"
	idempotencyOwnerPlugin  IdempotencyPolicy = "ownerPlugin"
	IdempotencyOwnerRun     IdempotencyPolicy = "ownerRun"
)

func (i IdempotencyPolicy) String() string { return string(i) }

func (i IdempotencyPolicy) Replays() bool {
	return i != idempotencyNone
}

func (i IdempotencyPolicy) ReplaysResponse() bool {
	return i == idempotencyOwnerRuntime
}

type PaginationKind string

const (
	paginationNone         PaginationKind = "none"
	paginationCursor       PaginationKind = "cursor"
	paginationNestedCursor PaginationKind = "nestedCursor"
)

func (p PaginationKind) String() string { return string(p) }

// An extension gets its operation and receipt owner from the selected
// plugin method. All other methods know both at registration.
type handling uint8

const (
	queryMethod handling = iota
	subscriptionMethod
	runtimeCommand
	externalCommand
	runCommand
	pluginExtension
	pluginCommand
)

func (h handling) Operation() OperationKind {
	switch h {
	case queryMethod:
		return OperationQuery
	case subscriptionMethod:
		return OperationSubscription
	case pluginExtension:
		return OperationExtension
	case runtimeCommand, externalCommand, runCommand, pluginCommand:
		return OperationCommand
	}
	panic("delivery: unknown method handling")
}

func (h handling) Idempotency() IdempotencyPolicy {
	switch h {
	case queryMethod, subscriptionMethod:
		return idempotencyNone
	case runtimeCommand, externalCommand:
		return idempotencyOwnerRuntime
	case runCommand:
		return IdempotencyOwnerRun
	case pluginExtension, pluginCommand:
		return idempotencyOwnerPlugin
	}
	panic("delivery: unknown method handling")
}

type ConditionOperator string

const (
	OperatorPresent ConditionOperator = "present"
	OperatorEquals  ConditionOperator = "equals"
	OperatorTrue    ConditionOperator = "true"
)

func ConditionOperators() []ConditionOperator {
	return []ConditionOperator{OperatorPresent, OperatorEquals, OperatorTrue}
}

func (c ConditionOperator) Valid() bool { return slices.Contains(ConditionOperators(), c) }

type FieldCondition struct {
	Field    string
	Operator ConditionOperator
	Value    string
}

type CapabilityRule struct {
	When     []FieldCondition
	Requires []string
}

// Descendant Runs are child Runs, so every request field that reaches them is
// gated on the child-runs feature.
func descendantsRequireChildRuns(field string) []CapabilityRule {
	return []CapabilityRule{{
		When:     []FieldCondition{{Field: field, Operator: OperatorTrue}},
		Requires: []string{protocol.FeatureChildRuns},
	}}
}

type MethodMeta struct {
	Name   Name
	GoName string

	handling
	signature
	Pagination PaginationKind

	Errors []protocol.ProblemKind

	CapabilityRules []CapabilityRule
	Acknowledgement []AcknowledgementMatch

	Materializes []Name
}

func (m MethodMeta) Features() []string {
	var out []string
	for _, rule := range m.CapabilityRules {
		for _, feature := range rule.Requires {
			if !slices.Contains(out, feature) {
				out = append(out, feature)
			}
		}
	}
	return out
}

func (m MethodMeta) ProblemTypes() []string {
	problems := make([]string, 0, len(m.Errors))
	for _, kind := range m.Errors {
		problems = append(problems, kind.Code())
	}
	if len(m.CapabilityRules) > 0 {
		problems = append(problems, protocol.ErrCapabilityUnavailable.Code())
	}
	if m.Pagination != paginationNone {
		problems = append(problems, protocol.ErrCursorInvalid.Code(), protocol.ErrCursorExpired.Code(), protocol.ErrAccessChanged.Code())
	}
	for field := range protocol.WireFields(m.Params) {
		switch field.Name {
		case "version":
			// A query may select a historical version. Commands compare it.
			if m.RequiresCommand() {
				problems = append(problems, protocol.ErrVersionConflict.Code())
			}
		case "condition":
			problems = append(problems, protocol.ErrConditionStale.Code())
		case "preview":
			problems = append(problems, protocol.ErrPreviewExpired.Code(), protocol.ErrPreviewChanged.Code())
		}
	}
	return problems
}

func (m MethodMeta) validate() error {
	if err := m.validateIdentity(); err != nil {
		return err
	}
	if err := m.validateProblems(); err != nil {
		return err
	}
	if m.Event != nil {
		if err := protocol.ValidateWireType(m.Event); err != nil {
			return fmt.Errorf("%s: invalid event declaration: %w", m.Name, err)
		}
	}
	if m.Pagination != paginationNone && m.Operation() != OperationQuery {
		return fmt.Errorf("%s: only a query may return a cursor page", m.Name)
	}
	if err := m.validateMaterializes(); err != nil {
		return err
	}
	if err := m.validateAcknowledgement(); err != nil {
		return err
	}
	return m.validateCapabilityRules()
}

func (m MethodMeta) validateIdentity() error {
	if m.Name == "" {
		return errors.New("method name is required")
	}
	if !m.Name.Valid() {
		return fmt.Errorf(
			"method name %q is invalid; expected dot-separated non-empty segments",
			m.Name,
		)
	}
	return nil
}

func (m MethodMeta) validateProblems() error {
	for index, problem := range m.Errors {
		if protocol.ProblemScope(problem.Code()) != protocol.ProblemMethod {
			return fmt.Errorf("%s: %q is not a declarable problem type", m.Name, problem)
		}
		if slices.Contains(m.Errors[:index], problem) {
			return fmt.Errorf("%s: problem type %q is declared twice", m.Name, problem)
		}
	}
	return nil
}

// A run command acknowledges durable admission before delivering observations.
// A streaming plugin can only provide its outcome in the terminal frame.
func (m MethodMeta) ReturnsDecision() bool {
	return m.Idempotency().Replays() && m.Kind() == kindUnary
}

func (m MethodMeta) RequiresCommand() bool {
	return m.Operation() == OperationCommand
}

func (m MethodMeta) validateMaterializes() error {
	if len(m.Materializes) > 0 && m.Operation() != OperationQuery {
		return fmt.Errorf("%s: only a query may materialize other query facts", m.Name)
	}
	for index, name := range m.Materializes {
		if name == m.Name {
			return fmt.Errorf("%s: a query cannot materialize itself", m.Name)
		}
		if slices.Contains(m.Materializes[:index], name) {
			return fmt.Errorf("%s: materialized query %q is declared twice", m.Name, name)
		}
	}
	return nil
}

func (m MethodMeta) validateCapabilityRules() error {
	for ruleIndex, rule := range m.CapabilityRules {
		if len(rule.Requires) == 0 {
			return fmt.Errorf(
				"%s: capability rule %d must require at least one feature",
				m.Name, ruleIndex,
			)
		}
		for conditionIndex, condition := range rule.When {
			if slices.Contains(rule.When[:conditionIndex], condition) {
				return fmt.Errorf(
					"%s: capability rule %d repeats condition for field %q with operator %s",
					m.Name, ruleIndex, condition.Field, condition.Operator,
				)
			}
			if err := ValidateFieldCondition(m.Name.String(), m.Params, condition); err != nil {
				return err
			}
		}
		for featureIndex, feature := range rule.Requires {
			if !slices.Contains(protocol.FeatureKeys(), feature) {
				return fmt.Errorf(
					"%s: capability rule %d requires unknown feature %q",
					m.Name, ruleIndex, feature,
				)
			}
			if slices.Contains(rule.Requires[:featureIndex], feature) {
				return fmt.Errorf(
					"%s: capability rule %d requires feature %q twice",
					m.Name, ruleIndex, feature,
				)
			}
		}
	}
	if len(m.CapabilityRules) > 0 &&
		slices.Contains(m.Errors, protocol.ErrCapabilityUnavailable) {
		return fmt.Errorf(
			"%s: capability_unavailable is derived from capability rules and must not be declared twice",
			m.Name,
		)
	}
	return nil
}

func (c ConditionOperator) String() string {
	if !c.Valid() {
		return fmt.Sprintf("ConditionOperator(%q)", string(c))
	}
	return string(c)
}

func ValidateFieldCondition(owner string, shape reflect.Type, condition FieldCondition) error {
	if condition.Field == "" {
		return fmt.Errorf("%s: condition must name a field", owner)
	}
	if err := protocol.ValidateWirePath(shape, condition.Field); err != nil {
		return fmt.Errorf("%s condition field %q: %w", owner, condition.Field, err)
	}
	_, leaf, _ := protocol.WireGoPath(shape, condition.Field)
	switch condition.Operator {
	case OperatorPresent, OperatorTrue:
		if condition.Value != "" {
			return fmt.Errorf(
				"%s condition field %q: operator %s does not accept value %q",
				owner, condition.Field, condition.Operator, condition.Value,
			)
		}
		if condition.Operator == OperatorTrue && leaf.Type.Kind() != reflect.Bool && leaf.Type != reflect.TypeFor[*bool]() {
			return fmt.Errorf(
				"%s condition field %q: operator %s requires a boolean field, got %s",
				owner, condition.Field, condition.Operator, leaf.Type,
			)
		}
	case OperatorEquals:
		if condition.Value == "" {
			return fmt.Errorf(
				"%s condition field %q: operator %s requires a non-empty value",
				owner, condition.Field, condition.Operator,
			)
		}
		if leaf.Type.Kind() != reflect.String {
			return fmt.Errorf(
				"%s condition field %q: operator %s requires a string field, got %s",
				owner, condition.Field, condition.Operator, leaf.Type,
			)
		}
	default:
		return fmt.Errorf(
			"%s condition field %q: invalid operator %s; expected one of %v",
			owner,
			condition.Field,
			condition.Operator,
			ConditionOperators(),
		)
	}
	return nil
}
