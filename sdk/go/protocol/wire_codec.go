package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func DecodeWire(encoded []byte, target any) error {
	_, err := decodeWire(encoded, target)
	return err
}

func decodeWire(encoded []byte, target any) (WireMembers, error) {
	destination := reflect.ValueOf(target)
	if !destination.IsValid() || destination.Kind() != reflect.Pointer || destination.IsNil() {
		return WireMembers{}, errors.New("protocol: wire target must be a non-nil pointer")
	}
	owner := destination.Type().Elem()
	if err := ValidateWireType(owner); err != nil {
		return WireMembers{}, err
	}
	value := reflect.New(owner)
	if err := json.Unmarshal(encoded, value.Interface(), json.RejectUnknownMembers(true), framevalue.Numbers()); err != nil {
		return WireMembers{}, err
	}
	members, err := validateWireDocument(value.Elem(), encoded)
	if err != nil {
		return WireMembers{}, err
	}
	destination.Elem().Set(value.Elem())
	return members, nil
}

func validateWireDocument(value reflect.Value, encoded jsontext.Value) (WireMembers, error) {
	members := WireMembers{document: encoded, objects: make(map[jsontext.Pointer]wireFields)}
	fields, err := members.inspect(encoded, value, "")
	if err != nil {
		if violation, ok := errors.AsType[*ConstraintError](err); ok {
			violation.Shape = wireShapeName(value.Type())
		}
		return WireMembers{}, err
	}
	if len(fields) != 0 {
		return WireMembers{}, &ConstraintError{Shape: wireShapeName(value.Type()), Fields: uniqueFieldErrors(fields)}
	}
	return members, nil
}

type WireMembers struct {
	document jsontext.Value
	objects  map[jsontext.Pointer]wireFields
}

// Spans are relative to the containing object. Keep its field index so
// presence and constraints read the same bytes without indexing every leaf twice.
type wireFields struct {
	document jsontext.Value
	fields   map[string]wireSpan
}

func (o wireFields) lookup(name string) jsontext.Value {
	span, ok := o.fields[name]
	if !ok {
		return nil
	}
	return span.value(o.document)
}

func (members WireMembers) lookup(path jsontext.Pointer) jsontext.Value {
	if !path.IsValid() {
		return nil
	}
	return members.objects[path.Parent()].lookup(path.LastToken())
}

// CanonicalDocument preserves field presence, array order and exact JSON
// numbers, including documents whose professional schema is opaque to Go.
func (members WireMembers) CanonicalDocument() (framevalue.JSON, error) {
	return framevalue.ParseJSON(members.document)
}

func (members WireMembers) Has(path jsontext.Pointer) bool {
	return members.lookup(path) != nil
}

func (members WireMembers) StringEquals(path jsontext.Pointer, expected string) bool {
	return wireStringEquals(members.lookup(path), expected)
}

func wireStringEquals(encoded jsontext.Value, expected string) bool {
	if encoded.Kind() != jsontext.KindString {
		return false
	}
	var actual string
	return json.Unmarshal(encoded, &actual) == nil && actual == expected
}

func (members WireMembers) IsTrue(path jsontext.Pointer) bool {
	return members.lookup(path).Kind() == jsontext.KindTrue
}

func (members WireMembers) inspect(encoded jsontext.Value, value reflect.Value, path jsontext.Pointer) ([]FieldError, error) {
	owner := value.Type()
	for owner.Kind() == reflect.Pointer {
		owner = owner.Elem()
	}
	if owner.Kind() == reflect.Interface || owner == reflect.TypeFor[jsontext.Value]() {
		return nil, nil
	}
	if encoded.Kind() == jsontext.KindNull {
		return nil, &ConstraintError{Fields: []FieldError{{Field: path, Detail: "must not be null"}}}
	}
	if wireScalar(owner) {
		return nil, nil
	}
	for value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	switch owner.Kind() {
	case reflect.Struct:
		return members.inspectObject(encoded, value, path)
	case reflect.Slice, reflect.Array:
		if owner.Elem().Kind() != reflect.Uint8 {
			return members.inspectArray(encoded, value, path)
		}
	case reflect.Map:
		return members.inspectMap(encoded, value, path)
	case reflect.String:
		if field := enumViolation(value, path); field.Detail != "" {
			return []FieldError{field}, nil
		}
	}
	return nil, nil
}

// A decoder value expires at its next read. Keep offsets into the document instead.
type wireSpan struct{ start, end int64 }

func (s *wireSpan) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	raw, err := d.ReadValue()
	if err != nil {
		return err
	}
	s.end = d.InputOffset()
	s.start = s.end - int64(len(raw))
	return nil
}

func (s wireSpan) value(document jsontext.Value) jsontext.Value {
	return document[s.start:s.end]
}

func (members WireMembers) inspectArray(encoded jsontext.Value, value reflect.Value, path jsontext.Pointer) ([]FieldError, error) {
	var values []wireSpan
	if err := json.Unmarshal(encoded, &values); err != nil {
		return nil, err
	}
	var violations []FieldError
	for index, child := range values {
		fields, err := members.inspect(child.value(encoded), value.Index(index), path.AppendToken(strconv.Itoa(index)))
		if err != nil {
			return nil, err
		}
		violations = append(violations, fields...)
	}
	return violations, nil
}

func (members WireMembers) inspectMap(encoded jsontext.Value, value reflect.Value, path jsontext.Pointer) ([]FieldError, error) {
	var object map[string]wireSpan
	if err := json.Unmarshal(encoded, &object); err != nil {
		return nil, err
	}
	var violations []FieldError
	for _, key := range slices.Sorted(maps.Keys(object)) {
		item := value.MapIndex(reflect.ValueOf(key).Convert(value.Type().Key()))
		fields, err := members.inspect(object[key].value(encoded), item, path.AppendToken(key))
		if err != nil {
			return nil, err
		}
		violations = append(violations, fields...)
	}
	return violations, nil
}

func (members WireMembers) inspectObject(encoded jsontext.Value, value reflect.Value, path jsontext.Pointer) ([]FieldError, error) {
	object := wireFields{document: encoded}
	if err := json.Unmarshal(encoded, &object.fields); err != nil {
		return nil, err
	}
	members.objects[path] = object
	var nested []FieldError
	for _, field := range mustWireLayout(value.Type()).fields {
		child := object.lookup(field.Name)
		if child == nil {
			if field.Optional {
				continue
			}
			return nil, &ConstraintError{Fields: []FieldError{{Field: path.AppendToken(field.Name), Detail: "is required"}}}
		}
		if field.Nullable && child.Kind() == jsontext.KindNull {
			continue
		}
		fields, err := members.inspect(child, field.value(value), path.AppendToken(field.Name))
		if err != nil {
			return nil, err
		}
		nested = append(nested, fields...)
	}
	owner := wireObject{value: value, path: path, members: members}
	return owner.validate(nested), nil
}
