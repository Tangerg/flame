package main

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func constraintCheck(shape reflect.Type, constraint dispatch.FieldConstraint, patterns map[string]string) validatorCheck {
	selector, leaf, found := protocol.WireGoPath(shape, constraint.Field)
	if !found {
		panic(fmt.Sprintf("contractgen: %s has no field %q", shape.Name(), constraint.Field))
	}

	member := receiverName(shape) + "." + selector
	value := member
	valueType := leaf.Type
	for valueType.Kind() == reflect.Pointer {
		value = "*" + value
		valueType = valueType.Elem()
	}
	if valueType.Kind() == reflect.String && valueType != reflect.TypeFor[string]() {
		value = fmt.Sprintf("string(%s)", value)
	}

	arguments := []string{strconv.Quote(constraint.Field), value}
	if constraint.Value != "" {
		arguments = append(arguments, patterns[constraint.Value])
	}
	if constraint.Limit != 0 {
		arguments = append(arguments, fmt.Sprint(constraint.Limit))
	}
	helper := constraintHelper(constraint.Kind)
	check := validatorCheck{expression: fmt.Sprintf("%s(%s)", helper, strings.Join(arguments, ", "))}
	switch {
	case leaf.Nullable:
		check.guard = member + " != nil"
	case leaf.Optional || strings.Contains(constraint.Field, "."):
		check.guard = fmt.Sprintf("%s.present(%q)", wireObjectParameter, constraint.Field)
	}
	return check
}

func constraintHelper(kind dispatch.ConstraintKind) string {
	switch kind {
	case dispatch.ConstraintNonEmpty:
		return "nonEmptyText"
	case dispatch.ConstraintMaxLength:
		return "maxLength"
	case dispatch.ConstraintIdentity:
		return "identifier"
	case dispatch.ConstraintPattern:
		return "textPattern"
	case dispatch.ConstraintPositive:
		return "positiveNumber"
	case dispatch.ConstraintNonNegative:
		return "nonNegativeNumber"
	case dispatch.ConstraintMaximum:
		return "maximumNumber"
	case dispatch.ConstraintNonEmptyItems:
		return "nonEmptyItems"
	case dispatch.ConstraintUniqueItems:
		return "uniqueItems"
	case dispatch.ConstraintMaxItems:
		return "maxItems"
	case dispatch.ConstraintMaxItemLength:
		return "maxItemLength"
	case dispatch.ConstraintIdentityItems:
		return "identifierItems"
	case dispatch.ConstraintPatternItems:
		return "textPatternItems"
	default:
		panic(fmt.Sprintf("contractgen: unsupported Go validator for %s", kind))
	}
}
