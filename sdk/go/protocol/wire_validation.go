package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"reflect"
	"slices"
	"strconv"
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

func validateWireTree(root reflect.Value, members WireMembers) error {
	fields := validateWireValue(root, "", members)
	if len(fields) == 0 {
		return nil
	}
	return &ConstraintError{Shape: wireShapeName(root.Type()), Fields: uniqueFieldErrors(fields)}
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

func validateWireValue(value reflect.Value, path jsontext.Pointer, members WireMembers) []FieldError {
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if !value.IsValid() || value.Kind() == reflect.Interface || wireScalar(value.Type()) {
		return nil
	}

	object := wireObject{value: value, path: path, members: members}
	var fields []FieldError
	if value.CanInterface() {
		if validator, ok := value.Interface().(wireValidator); ok {
			for _, violation := range validator.validateWire(object) {
				violation.Field = path + violation.Field
				fields = append(fields, violation)
			}
		}
	}

	switch value.Kind() {
	case reflect.Struct:
		for _, field := range WireFields(value.Type()) {
			if object.present(field.Name) {
				child := wireMemberValue(value, field.GoName)
				name := path.AppendToken(field.Name)
				fields = append(fields, validateWireValue(child, name, members)...)
			}
		}
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.Type().Elem().Kind() == reflect.Uint8 {
			return fields
		}
		for index := range value.Len() {
			name := path.AppendToken(strconv.Itoa(index))
			fields = append(fields, validateWireValue(value.Index(index), name, members)...)
		}
	case reflect.Map:
		keys := value.MapKeys()
		slices.SortFunc(keys, func(left, right reflect.Value) int { return strings.Compare(left.String(), right.String()) })
		for _, key := range keys {
			name := path.AppendToken(key.String())
			fields = append(fields, validateWireValue(value.MapIndex(key), name, members)...)
		}
	case reflect.String:
		if field := enumViolation(value, path); field.Detail != "" {
			fields = append(fields, field)
		}
	}
	return fields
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

func (o wireObject) present(field string) bool {
	return o.members.Has(o.path + WirePointer(field))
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
		field, found := WireFieldNamed(current.Type(), segment)
		if !found {
			return reflect.Value{}
		}
		current = wireMemberValue(current, field.GoName)
	}
	return current
}

func wireMemberValue(object reflect.Value, name string) reflect.Value {
	v := object.FieldByName(name)
	if v.CanInterface() {
		if patch, ok := v.Interface().(wirePatch); ok {
			return reflect.ValueOf(patch.patchValue())
		}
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
