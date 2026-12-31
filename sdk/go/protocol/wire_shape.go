package protocol

import (
	"encoding"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"strings"
	"sync"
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

// Layouts are shared across calls. Values and field presence belong to a single document.
type wireLayout struct {
	fields []boundField
	byName map[string]int
	embeds []reflect.Type
}

type boundField struct {
	WireField
	index []int
}

var wireLayouts sync.Map // validated struct types (reflect.Type) -> *wireLayout

func mustWireLayout(owner reflect.Type) *wireLayout {
	owner = WireBaseType(owner)
	if cached, ok := wireLayouts.Load(owner); ok {
		return cached.(*wireLayout)
	}
	// Schema discovery can ask for a struct before its graph is validated.
	layout, err := describeWireStruct(owner)
	if err != nil {
		panic(err)
	}
	return layout
}

func WireFields(owner reflect.Type) iter.Seq[WireField] {
	fields := mustWireLayout(owner).fields
	return func(yield func(WireField) bool) {
		for _, field := range fields {
			if !yield(field.WireField) {
				return
			}
		}
	}
}

func WireEmbeds(owner reflect.Type) iter.Seq[reflect.Type] {
	return slices.Values(mustWireLayout(owner).embeds)
}

func WireFieldNames(owner reflect.Type) []string {
	fields := mustWireLayout(owner).fields
	names := make([]string, len(fields))
	for index, field := range fields {
		names[index] = field.Name
	}
	return names
}

func WireFieldNamed(owner reflect.Type, name string) (WireField, bool) {
	field, found := mustWireLayout(owner).named(name)
	return field.WireField, found
}

func (l *wireLayout) named(name string) (boundField, bool) {
	if i, ok := l.byName[name]; ok {
		return l.fields[i], true
	}
	return boundField{}, false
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
	pending := make(map[reflect.Type]*wireLayout)
	if err := validateWireType(owner, pending); err != nil {
		return err
	}
	// Recursive types may point back to a root that has not yet been checked.
	// Publish layouts only after the whole graph is known to be valid.
	for typ, layout := range pending {
		if layout != nil {
			wireLayouts.LoadOrStore(typ, layout)
		}
	}
	return nil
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

func validateWireType(owner reflect.Type, pending map[reflect.Type]*wireLayout) error {
	if owner == nil {
		return errors.New("protocol: wire type is required")
	}
	owner, err := wireReferent(owner)
	if err != nil {
		return err
	}
	if wireScalar(owner) || owner.Kind() == reflect.Interface {
		return nil
	}
	if _, ok := wireLayouts.Load(owner); ok {
		return nil
	}
	if _, seen := pending[owner]; seen {
		return nil
	}
	pending[owner] = nil
	if wireCustomCodec(owner) {
		return fmt.Errorf("protocol: %s requires an explicit wire projection", owner)
	}
	switch owner.Kind() {
	case reflect.Slice, reflect.Array:
		return validateWireType(owner.Elem(), pending)
	case reflect.Map:
		if owner.Key().Kind() != reflect.String {
			return fmt.Errorf("protocol: %s requires string object keys", owner)
		}
		if err := validateWireType(owner.Key(), pending); err != nil {
			return err
		}
		return validateWireType(owner.Elem(), pending)
	case reflect.Struct:
		return validateWireFields(owner, pending)
	case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16,
		reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16,
		reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return nil
	default:
		return fmt.Errorf("protocol: unsupported wire type %s", owner)
	}
}

func validateWireFields(owner reflect.Type, pending map[reflect.Type]*wireLayout) error {
	layout, err := describeWireStruct(owner)
	if err != nil {
		return err
	}
	pending[owner] = layout
	for _, field := range layout.fields {
		if err := validateWireType(field.Type, pending); err != nil {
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
			candidate.Implements(reflect.TypeFor[encoding.TextAppender]()) ||
			candidate.Implements(reflect.TypeFor[encoding.TextMarshaler]()) ||
			candidate.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
			return true
		}
	}
	return false
}

func describeWireStruct(owner reflect.Type) (*wireLayout, error) {
	if owner == nil || owner.Kind() != reflect.Struct || wireScalar(owner) {
		return &wireLayout{}, nil
	}
	var layout wireLayout
	if err := layout.include(owner, nil, make(map[reflect.Type]bool)); err != nil {
		return nil, err
	}
	layout.byName = make(map[string]int, len(layout.fields))
	for i, field := range layout.fields {
		// A Go selector can be shadowed even by fields excluded from JSON.
		selector, ok := owner.FieldByName(field.GoName)
		if _, seen := layout.byName[field.Name]; seen || !ok || !slices.Equal(selector.Index, field.index) {
			return nil, fmt.Errorf("protocol: ambiguous JSON field %s.%s", owner, field.Name)
		}
		layout.byName[field.Name] = i
	}
	return &layout, nil
}

func (l *wireLayout) include(owner reflect.Type, prefix []int, visiting map[reflect.Type]bool) error {
	if visiting[owner] {
		return fmt.Errorf("protocol: recursive embedding of %s", owner)
	}
	visiting[owner] = true
	defer delete(visiting, owner)
	for field := range owner.Fields() {
		field.Index = slices.Concat(prefix, field.Index)
		if err := l.add(owner, field, visiting); err != nil {
			return err
		}
	}
	return nil
}

func (l *wireLayout) add(owner reflect.Type, field reflect.StructField, visiting map[reflect.Type]bool) error {
	tag, tagged := field.Tag.Lookup("json")
	if tag == "-" {
		return nil
	}
	name, options, hasOptions := strings.Cut(tag, ",")
	inline := field.Anonymous && name == ""
	if !field.IsExported() && !inline {
		if tagged {
			return fmt.Errorf("protocol: unexported field %s.%s has a JSON tag", owner, field.Name)
		}
		return nil
	}
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\'\"`") {
		return fmt.Errorf("protocol: invalid JSON field %s.%s", owner, field.Name)
	}
	if err := validateWireOptions(owner, field.Name, options, hasOptions, inline); err != nil {
		return err
	}
	if inline {
		base := field.Type
		if base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		if base.Kind() != reflect.Struct || wireCustomCodec(base) {
			return fmt.Errorf("protocol: embedded %s.%s must be a plain struct", owner, field.Name)
		}
		l.embeds = append(l.embeds, base)
		return l.include(base, field.Index, visiting)
	}

	if name == "" {
		name = field.Name
	}
	member := WireField{
		Name: name, GoName: field.Name, Type: field.Type,
		Optional: options != "", Nullable: field.Tag.Get("wire") == "nullable",
	}
	switch {
	case field.Type.Implements(reflect.TypeFor[wirePatch]()):
		if options != "omitzero" {
			return fmt.Errorf("protocol: patch field %s must omit absent values", field.Name)
		}
		patch := reflect.Zero(field.Type).Interface().(wirePatch)
		member.Type = reflect.TypeOf(patch.patchValue())
		member.Nullable = true
		member.patch = true
	case member.Nullable && field.Type.Kind() != reflect.Pointer:
		return fmt.Errorf("protocol: nullable field %s must be a pointer", field.Name)
	}
	l.fields = append(l.fields, boundField{WireField: member, index: field.Index})
	return nil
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
