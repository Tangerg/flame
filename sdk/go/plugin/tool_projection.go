package plugin

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"unicode"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/jsonschema"
)

// A Tool's advertised fields and its translation come from the same schema.
// Each object has its own names. Two unrelated types may spell account_url
// as accountURL and accountUrl, and a map key is never a field.
type projection struct {
	fields     map[string]projectedField
	additional *projection
	items      *projection
	prefix     []*projection
	shapes     schemaSet
}

type projectedField struct {
	name  string
	value *projection
}

type schemaSet []*projection

type fieldDirection uint8

const (
	toModel fieldDirection = iota
	toWire
)

type projectionBuilder struct {
	direction   fieldDirection
	definitions map[string]*projection
	nodes       []*projection
	changed     bool
}

func modelSchema(wire jsonschema.Schema, direction fieldDirection) (jsonschema.Schema, *projection, error) {
	if !wire.IsObjectDocument() {
		return wire, nil, nil
	}

	var doc map[string]any
	if err := json.Unmarshal(wire.JSON(), &doc, framevalue.Numbers()); err != nil {
		return jsonschema.Schema{}, nil, err
	}

	definitions, _ := doc["$defs"].(map[string]any)
	builder := projectionBuilder{direction: direction, definitions: make(map[string]*projection, len(definitions))}
	for name := range definitions {
		builder.definitions["#/$defs/"+name] = new(projection)
	}
	for name, value := range definitions {
		if err := builder.visit(builder.definitions["#/$defs/"+name], value); err != nil {
			return jsonschema.Schema{}, nil, err
		}
	}
	root := new(projection)
	if err := builder.visit(root, doc); err != nil {
		return jsonschema.Schema{}, nil, err
	}
	if !builder.changed {
		return wire, nil, nil
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return jsonschema.Schema{}, nil, err
	}
	model, err := jsonschema.Parse(raw)
	if err != nil {
		return jsonschema.Schema{}, nil, err
	}

	// A reference or a branch describes the same value. Resolve their
	// transitive closure once, after recursive definitions have been linked.
	for _, node := range builder.nodes {
		set := schemaSet{node}
		for i := 0; i < len(set); i++ {
			for _, other := range set[i].shapes {
				if !slices.Contains(set, other) {
					set = append(set, other)
				}
			}
		}
		node.shapes = slices.Clip(set)
	}
	return model, root, nil
}

func (s *projectionBuilder) name(wire string) string {
	model := snakeCase(wire)
	if model != wire {
		s.changed = true
	}
	return model
}

func (s *projectionBuilder) visit(node *projection, raw any) error {
	doc, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	s.nodes = append(s.nodes, node)
	if ref, ok := doc["$ref"].(string); ok {
		if target := s.definitions[ref]; target != nil {
			node.shapes = append(node.shapes, target)
		}
	}
	if properties, ok := doc["properties"].(map[string]any); ok {
		model := make(map[string]any, len(properties))
		node.fields = make(map[string]projectedField, len(properties))
		for wire, value := range properties {
			name := s.name(wire)
			if _, duplicate := model[name]; duplicate {
				return fmt.Errorf("plugin: repeated model field %q", name)
			}
			model[name] = value
			child := new(projection)
			if err := s.visit(child, value); err != nil {
				return err
			}
			if s.direction == toWire {
				node.fields[name] = projectedField{wire, child}
			} else {
				node.fields[wire] = projectedField{name, child}
			}
		}
		doc["properties"] = model
	}
	required, _ := doc["required"].([]any)
	for i, key := range required {
		required[i] = s.name(key.(string))
	}
	for _, key := range []string{"additionalProperties", "items", "not"} {
		if value, ok := doc[key].(map[string]any); ok {
			child := new(projection)
			if err := s.visit(child, value); err != nil {
				return err
			}
			switch key {
			case "additionalProperties":
				node.additional = child
			case "items":
				node.items = child
			}
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf", "prefixItems"} {
		entries, _ := doc[key].([]any)
		for _, value := range entries {
			child := new(projection)
			if err := s.visit(child, value); err != nil {
				return err
			}
			if key == "prefixItems" {
				node.prefix = append(node.prefix, child)
			} else {
				node.shapes = append(node.shapes, child)
			}
		}
	}
	return nil
}

// Most fields have a single schema. Its clipped slice is immutable even
// when several branches contribute to the next field.
func (s schemaSet) with(p *projection) schemaSet {
	if p == nil {
		return s
	}
	if len(s) == 0 {
		return p.shapes
	}
	return append(s, p.shapes...)
}

func (s schemaSet) property(name string) (string, schemaSet) {
	var next schemaSet
	var renamed string
	var declared bool
	for _, p := range s {
		if field, ok := p.fields[name]; ok {
			renamed, declared = field.name, true
			next = next.with(field.value)
		}
	}
	if declared {
		return renamed, next
	}
	for _, p := range s {
		next = next.with(p.additional)
	}
	return name, next
}

func (s schemaSet) item(index int) schemaSet {
	var next schemaSet
	for _, p := range s {
		if index < len(p.prefix) {
			next = next.with(p.prefix[index])
		} else {
			next = next.with(p.items)
		}
	}
	return next
}

func snakeCase(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for index, r := range runes {
		if unicode.IsUpper(r) {
			previous := index > 0 && !unicode.IsUpper(runes[index-1])
			acronymEnd := index > 0 && index+1 < len(runes) && unicode.IsUpper(runes[index-1]) && unicode.IsLower(runes[index+1])
			if previous || acronymEnd {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// A projection replaces only declared names. Copy all other bytes straight
// from the original document, including opaque JSON and numeric literals.
type projectionStream struct {
	*jsontext.Decoder
	source []byte
	out    []byte
	start  int
	key    []byte
}

func (p *projection) translate(value []byte) ([]byte, error) {
	s := projectionStream{Decoder: jsontext.NewDecoder(bytes.NewBuffer(value)), source: value}
	if err := s.walk(p.shapes); err != nil {
		return nil, err
	}
	if s.out == nil {
		return value, nil
	}
	return append(s.out, value[s.start:]...), nil
}

func (s *projectionStream) walk(set schemaSet) error {
	kind := s.PeekKind()
	if len(set) == 0 || kind != '{' && kind != '[' {
		return s.SkipValue()
	}
	if _, err := s.ReadToken(); err != nil {
		return err
	}
	if kind == '[' {
		for i := 0; s.PeekKind() != ']'; i++ {
			if err := s.walk(set.item(i)); err != nil {
				return err
			}
		}
	} else {
		for s.PeekKind() != '}' {
			next, err := s.readField(set)
			if err != nil {
				return err
			}
			if err := s.walk(next); err != nil {
				return err
			}
		}
	}
	_, err := s.ReadToken()
	return err
}

func (s *projectionStream) readField(set schemaSet) (schemaSet, error) {
	key, err := s.ReadValue()
	if err != nil {
		return nil, err
	}
	s.key, err = jsontext.AppendUnquote(s.key[:0], key)
	if err != nil {
		return nil, err
	}
	name := string(s.key)
	renamed, next := set.property(name)
	if name == renamed {
		return next, nil
	}

	if s.out == nil {
		s.out = make([]byte, 0, len(s.source))
	}
	end := int(s.InputOffset())
	s.out = append(s.out, s.source[s.start:end-len(key)]...)
	s.start = end
	s.out, err = jsontext.AppendQuote(s.out, renamed)
	return next, err
}
