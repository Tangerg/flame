package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"reflect"
	"slices"
	"strings"
)

type wireValidator interface {
	validateWire(wireObject) []FieldError
}

func ValidateWireTree(value any) error {
	_, err := InspectWire(value)
	return err
}

// The JSON encoder determines member omission for in-process Go calls too.
// Interface-valued payloads are opaque because their schema has a separate owner.
func InspectWire(value any) (WireMembers, error) {
	root := reflect.ValueOf(value)
	if !root.IsValid() {
		return WireMembers{}, nil
	}
	if err := ValidateWireType(root.Type()); err != nil {
		return WireMembers{}, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return WireMembers{}, err
	}
	return validateWireDocument(root, encoded)
}

func wireShapeName(owner reflect.Type) string {
	for owner.Kind() == reflect.Pointer {
		owner = owner.Elem()
	}
	if name := owner.Name(); name != "" {
		return name
	}
	return "wire value"
}

func enumViolation(value reflect.Value, path jsontext.Pointer) FieldError {
	values, closed := WireEnumValues(value.Type())
	if !closed || slices.Contains(values, value.String()) {
		return FieldError{}
	}
	return FieldError{Field: path, Detail: "must be one of " + strings.Join(values, ", ")}
}

type wireObject struct {
	value   reflect.Value
	path    jsontext.Pointer
	members WireMembers
}

// A rule can reference a nested field. Evaluate it after indexing the
// children but report the object's own violations before theirs.
func (o wireObject) validate(nested []FieldError) []FieldError {
	validator, ok := reflect.TypeAssert[wireValidator](o.value)
	if !ok {
		return nested
	}
	own := validator.validateWire(o)
	for i := range own {
		own[i].Field = o.path + own[i].Field
	}
	return append(own, nested...)
}

func (o wireObject) eventVariant() FieldError {
	if len(o.members.objects[o.path].fields) != 1 {
		return FieldError{Detail: "must contain exactly one event variant"}
	}
	return FieldError{}
}

func (o wireObject) lookup(field string) jsontext.Value {
	if strings.Contains(field, ".") {
		return o.members.lookup(o.path + WirePointer(field))
	}
	return o.members.objects[o.path].lookup(field)
}

func (o wireObject) present(field string) bool {
	return o.lookup(field) != nil
}

func (o wireObject) equals(field, expected string) bool {
	return wireStringEquals(o.lookup(field), expected)
}

func (o wireObject) isTrue(field string) bool {
	return o.lookup(field).Kind() == jsontext.KindTrue
}

func (o wireObject) field(path string) reflect.Value {
	if !o.present(path) {
		return reflect.Value{}
	}
	current := o.value
	for segment := range strings.SplitSeq(path, ".") {
		for current.Kind() == reflect.Pointer {
			current = current.Elem()
		}
		if current.Kind() != reflect.Struct {
			return reflect.Value{}
		}
		field, found := mustWireLayout(current.Type()).named(segment)
		if !found {
			return reflect.Value{}
		}
		current = field.value(current)
	}
	return current
}

func (f boundField) value(object reflect.Value) reflect.Value {
	v := object.FieldByIndex(f.index)
	if f.patch {
		return reflect.ValueOf(v.Interface().(wirePatch).patchValue())
	}
	return v
}

// WirePointer resolves a declared field path. Runtime map keys are
// individual tokens even when they contain dots, slashes or brackets.
func WirePointer(field string) jsontext.Pointer {
	var p jsontext.Pointer
	for name := range strings.SplitSeq(field, ".") {
		p = p.AppendToken(name)
	}
	return p
}

func uniqueFieldErrors(fields []FieldError) []FieldError {
	seen := make(map[FieldError]bool, len(fields))
	out := make([]FieldError, 0, len(fields))
	for _, field := range fields {
		if seen[field] {
			continue
		}
		seen[field] = true
		out = append(out, field)
	}
	return out
}

type ConstraintError struct {
	Shape  string
	Fields []FieldError
}

func (c *ConstraintError) Error() string {
	parts := make([]string, 0, len(c.Fields))
	for _, f := range c.Fields {
		path := string(f.Field)
		if c.Shape != "" {
			path = c.Shape + path
		}
		parts = append(parts, path+": "+f.Detail)
	}
	return strings.Join(parts, "; ")
}

type wireViolations []FieldError

func (v *wireViolations) add(violations ...FieldError) {
	for _, violation := range violations {
		if violation.Detail != "" {
			*v = append(*v, violation)
		}
	}
}
