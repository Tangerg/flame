package protocol

import (
	"bytes"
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
	members := WireMembers{document: encoded, values: make(map[jsontext.Pointer]jsontext.Value)}
	if err := members.inspect(encoded, value.Type(), ""); err != nil {
		if violation, ok := errors.AsType[*ConstraintError](err); ok {
			violation.Shape = wireShapeName(value.Type())
		}
		return WireMembers{}, err
	}
	if err := validateWireTree(value, members); err != nil {
		return WireMembers{}, err
	}
	return members, nil
}

type WireMembers struct {
	document jsontext.Value
	values   map[jsontext.Pointer]jsontext.Value
}

// CanonicalDocument preserves field presence, array order and exact JSON
// numbers, including documents whose professional schema is opaque to Go.
func (members WireMembers) CanonicalDocument() (framevalue.JSON, error) {
	return framevalue.ParseJSON(members.document)
}

func (members WireMembers) Has(path jsontext.Pointer) bool {
	_, present := members.values[path]
	return present
}

func (members WireMembers) StringEquals(path jsontext.Pointer, expected string) bool {
	encoded := members.values[path]
	if encoded.Kind() != jsontext.KindString {
		return false
	}
	var actual string
	return json.Unmarshal(encoded, &actual) == nil && actual == expected
}

func (members WireMembers) IsTrue(path jsontext.Pointer) bool {
	return members.values[path].Kind() == jsontext.KindTrue
}

func (members WireMembers) inspect(encoded jsontext.Value, owner reflect.Type, path jsontext.Pointer) error {
	for owner.Kind() == reflect.Pointer {
		owner = owner.Elem()
	}
	if owner.Kind() == reflect.Interface || owner == reflect.TypeFor[jsontext.Value]() {
		return nil
	}
	violation := func(field jsontext.Pointer, detail string) error {
		return &ConstraintError{Fields: []FieldError{{Field: field, Detail: detail}}}
	}
	if bytes.Equal(bytes.TrimSpace(encoded), []byte("null")) {
		return violation(path, "must not be null")
	}
	if wireScalar(owner) {
		return nil
	}
	switch owner.Kind() {
	case reflect.Struct:
		return members.inspectObject(encoded, owner, path)
	case reflect.Slice, reflect.Array:
		if owner.Elem().Kind() == reflect.Uint8 {
			return nil
		}
		return members.inspectArray(encoded, owner.Elem(), path)
	case reflect.Map:
		return members.inspectMap(encoded, owner.Elem(), path)
	}
	return nil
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

func (members WireMembers) inspectArray(encoded jsontext.Value, element reflect.Type, path jsontext.Pointer) error {
	var values []wireSpan
	if err := json.Unmarshal(encoded, &values); err != nil {
		return err
	}
	for index, child := range values {
		if err := members.inspect(child.value(encoded), element, path.AppendToken(strconv.Itoa(index))); err != nil {
			return err
		}
	}
	return nil
}

func (members WireMembers) inspectMap(encoded jsontext.Value, element reflect.Type, path jsontext.Pointer) error {
	var object map[string]wireSpan
	if err := json.Unmarshal(encoded, &object); err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if err := members.inspect(object[key].value(encoded), element, path.AppendToken(key)); err != nil {
			return err
		}
	}
	return nil
}

func (members WireMembers) inspectObject(encoded jsontext.Value, owner reflect.Type, path jsontext.Pointer) error {
	var object map[string]wireSpan
	if err := json.Unmarshal(encoded, &object); err != nil {
		return err
	}
	for _, field := range mustWireLayout(owner).fields {
		member := path.AppendToken(field.Name)
		span, found := object[field.Name]
		if !found {
			if !field.Optional {
				return &ConstraintError{Fields: []FieldError{{Field: member, Detail: "is required"}}}
			}
			continue
		}
		child := span.value(encoded)
		members.values[member] = child
		if field.Nullable && child.Kind() == 'n' {
			continue
		}
		if err := members.inspect(child, field.Type, member); err != nil {
			return err
		}
	}
	return nil
}
