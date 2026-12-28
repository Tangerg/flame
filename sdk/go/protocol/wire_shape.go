package protocol

import (
	"encoding"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"
)

type WireField struct {
	Name     string
	Type     reflect.Type
	GoName   string
	Optional bool
	Nullable bool
	patch    bool
}

func WireBaseType(t reflect.Type) reflect.Type {
	seen := make(map[reflect.Type]bool)
	for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice) && !seen[t] {
		seen[t] = true
		t = t.Elem()
	}
	return t
}

func WireFields(owner reflect.Type) []WireField {
	fields, _, err := wireDeclaration(WireBaseType(owner), make(map[reflect.Type]bool))
	if err != nil {
		panic(err)
	}
	return fields
}

func WireEmbeds(owner reflect.Type) []reflect.Type {
	_, embedded, err := wireDeclaration(WireBaseType(owner), make(map[reflect.Type]bool))
	if err != nil {
		panic(err)
	}
	return embedded
}

func WireFieldNames(owner reflect.Type) []string {
	fields := WireFields(owner)
	names := make([]string, len(fields))
	for index, field := range fields {
		names[index] = field.Name
	}
	return names
}

func WireFieldNamed(owner reflect.Type, name string) (WireField, bool) {
	for _, field := range WireFields(owner) {
		if field.Name == name {
			return field, true
		}
	}
	return WireField{}, false
}

func WirePathFields(owner reflect.Type, path string) ([]WireField, bool) {
	var fields []WireField
	for segment := range strings.SplitSeq(path, ".") {
		field, found := WireFieldNamed(owner, segment)
		if !found {
			return nil, false
		}
		fields = append(fields, field)
		owner = WireBaseType(field.Type)
	}
	return fields, len(fields) != 0
}

func WireGoPath(owner reflect.Type, path string) (string, WireField, bool) {
	fields, found := WirePathFields(owner, path)
	if !found {
		return "", WireField{}, false
	}
	selectors := make([]string, len(fields))
	for index, field := range fields {
		selectors[index] = field.GoName
		if field.patch {
			selectors[index] += ".value"
		}
	}
	return strings.Join(selectors, "."), fields[len(fields)-1], true
}

func ValidateWirePath(owner reflect.Type, path string) error {
	if _, found := WirePathFields(owner, path); !found {
		return fmt.Errorf("protocol: no JSON field %q on %s", path, owner)
	}
	return nil
}

func ValidateWireType(owner reflect.Type) error {
	return validateWireType(owner, make(map[reflect.Type]bool))
}

func wireReferent(owner reflect.Type) (reflect.Type, error) {
	pointers := make(map[reflect.Type]bool)
	for owner.Kind() == reflect.Pointer {
		if pointers[owner] {
			return nil, fmt.Errorf("protocol: pointer cycle %s has no wire shape", owner)
		}
		pointers[owner] = true
		owner = owner.Elem()
	}
	return owner, nil
}

func validateWireType(owner reflect.Type, visited map[reflect.Type]bool) error {
	if owner == nil {
		return errors.New("protocol: wire type is required")
	}
	owner, err := wireReferent(owner)
	if err != nil {
		return err
	}
	if visited[owner] || wireScalar(owner) || owner.Kind() == reflect.Interface {
		return nil
	}
	visited[owner] = true
	if wireCustomCodec(owner) {
		return fmt.Errorf("protocol: %s requires an explicit wire projection", owner)
	}
	switch owner.Kind() {
	case reflect.Slice, reflect.Array:
		return validateWireType(owner.Elem(), visited)
	case reflect.Map:
		if owner.Key().Kind() != reflect.String {
			return fmt.Errorf("protocol: %s requires string object keys", owner)
		}
		return validateWireType(owner.Elem(), visited)
	case reflect.Struct:
		return validateWireFields(owner, visited)
	case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16,
		reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16,
		reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return nil
	default:
		return fmt.Errorf("protocol: unsupported wire type %s", owner)
	}
}

func validateWireFields(owner reflect.Type, visited map[reflect.Type]bool) error {
	fields, _, err := wireDeclaration(owner, make(map[reflect.Type]bool))
	if err != nil {
		return err
	}
	for _, field := range fields {
		if err := validateWireType(field.Type, visited); err != nil {
			return fmt.Errorf("protocol field %s.%s: %w", owner, field.Name, err)
		}
	}
	return nil
}

func wireScalar(owner reflect.Type) bool {
	return owner == reflect.TypeFor[time.Time]() || owner == reflect.TypeFor[jsontext.Value]()
}

func wireCustomCodec(owner reflect.Type) bool {
	for _, candidate := range []reflect.Type{owner, reflect.PointerTo(owner)} {
		if candidate.Implements(reflect.TypeFor[json.Marshaler]()) ||
			candidate.Implements(reflect.TypeFor[json.MarshalerTo]()) ||
			candidate.Implements(reflect.TypeFor[json.Unmarshaler]()) ||
			candidate.Implements(reflect.TypeFor[json.UnmarshalerFrom]()) ||
			candidate.Implements(reflect.TypeFor[encoding.TextMarshaler]()) ||
			candidate.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
			return true
		}
	}
	return false
}

func wireDeclaration(owner reflect.Type, visiting map[reflect.Type]bool) ([]WireField, []reflect.Type, error) {
	if owner == nil || owner.Kind() != reflect.Struct || wireScalar(owner) {
		return nil, nil, nil
	}
	if visiting[owner] {
		return nil, nil, fmt.Errorf("protocol: recursive embedding of %s", owner)
	}
	visiting[owner] = true
	defer delete(visiting, owner)
	var fields []WireField
	var embedded []reflect.Type
	for field := range owner.Fields() {
		declared, nested, err := wireMember(owner, field, visiting)
		if err != nil {
			return nil, nil, err
		}
		fields = append(fields, declared...)
		embedded = append(embedded, nested...)
	}
	names, selectors := make(map[string]bool), make(map[string]bool)
	for _, field := range fields {
		if names[field.Name] || selectors[field.GoName] {
			return nil, nil, fmt.Errorf("protocol: ambiguous JSON field %s.%s", owner, field.Name)
		}
		names[field.Name], selectors[field.GoName] = true, true
	}
	return fields, embedded, nil
}

func wireMember(owner reflect.Type, field reflect.StructField, visiting map[reflect.Type]bool) ([]WireField, []reflect.Type, error) {
	tag, tagged := field.Tag.Lookup("json")
	if tag == "-" {
		return nil, nil, nil
	}
	name, options, hasOptions := strings.Cut(tag, ",")
	inline := field.Anonymous && name == ""
	if !field.IsExported() && !inline {
		if tagged {
			return nil, nil, fmt.Errorf("protocol: unexported field %s.%s has a JSON tag", owner, field.Name)
		}
		return nil, nil, nil
	}
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\'\"`") {
		return nil, nil, fmt.Errorf("protocol: invalid JSON field %s.%s", owner, field.Name)
	}
	if err := validateWireOptions(owner, field.Name, options, hasOptions, inline); err != nil {
		return nil, nil, err
	}
	if !inline {
		if name == "" {
			name = field.Name
		}
		if field.Type.Implements(reflect.TypeFor[wirePatch]()) {
			if options != "omitzero" {
				return nil, nil, fmt.Errorf("protocol: patch field %s must omit absent values", field.Name)
			}
			patch := reflect.Zero(field.Type).Interface().(wirePatch)
			return []WireField{{Name: name, Type: reflect.TypeOf(patch.patchValue()), GoName: field.Name, Optional: true, Nullable: true, patch: true}}, nil, nil
		}
		nullable := field.Tag.Get("wire") == "nullable"
		if nullable && field.Type.Kind() != reflect.Pointer {
			return nil, nil, fmt.Errorf("protocol: nullable field %s must be a pointer", field.Name)
		}
		return []WireField{{Name: name, Type: field.Type, GoName: field.Name, Optional: options != "", Nullable: nullable}}, nil, nil
	}
	base := field.Type
	if base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	if base.Kind() != reflect.Struct || wireCustomCodec(base) {
		return nil, nil, fmt.Errorf("protocol: embedded %s.%s must be a plain struct", owner, field.Name)
	}
	children, nested, err := wireDeclaration(base, visiting)
	if err != nil {
		return nil, nil, err
	}
	return children, append([]reflect.Type{base}, nested...), nil
}

func validateWireOptions(owner reflect.Type, field, options string, present, inline bool) error {
	if !present {
		return nil
	}
	if options == "" {
		return fmt.Errorf("protocol: empty JSON option on %s.%s", owner, field)
	}
	seen := make(map[string]bool)
	for option := range strings.SplitSeq(options, ",") {
		if (option != "omitempty" && option != "omitzero") || seen[option] || inline {
			return fmt.Errorf("protocol: unsupported JSON option %q on %s.%s", option, owner, field)
		}
		seen[option] = true
	}
	return nil
}
