package plugin

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/extension"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const terminalSchemaResource = "urn:flame:terminal-schema"

type schemaNode struct {
	parts []*jsonschema.Schema
}

func newSchemaNode(document jsontext.Value) (schemaNode, error) {
	resource, err := jsonschema.UnmarshalJSON(bytes.NewReader(document))
	if err != nil {
		return schemaNode{}, fmt.Errorf("terminal schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(nil)
	compiler.DefaultDraft(jsonschema.Draft2020)
	if err := compiler.AddResource(terminalSchemaResource, resource); err != nil {
		return schemaNode{}, fmt.Errorf("terminal schema: %w", err)
	}
	compiled, err := compiler.Compile(terminalSchemaResource)
	if err != nil {
		return schemaNode{}, fmt.Errorf("terminal schema: %w", err)
	}
	return conjoinedSchema(compiled), nil
}

func conjoinedSchema(schemas ...*jsonschema.Schema) schemaNode {
	var node schemaNode
	var collect func(*jsonschema.Schema)
	collect = func(part *jsonschema.Schema) {
		node.parts = append(node.parts, part)
		if part.Ref != nil {
			collect(part.Ref)
		}
		for _, member := range part.AllOf {
			collect(member)
		}
	}
	for _, part := range schemas {
		collect(part)
	}
	return node
}

func (n schemaNode) properties() map[string]schemaNode {
	properties := make(map[string]schemaNode)
	for _, part := range n.parts {
		for name, property := range part.Properties {
			current := properties[name]
			current.parts = append(current.parts, conjoinedSchema(property).parts...)
			properties[name] = current
		}
	}
	return properties
}

func (n schemaNode) property(path string) (schemaNode, bool) {
	if !validTerminalPath(path) {
		return schemaNode{}, false
	}
	current := n
	for segment := range jsontext.Pointer(path).Tokens() {
		if !current.acceptsType(framevalue.SchemaTypeObject) {
			return schemaNode{}, false
		}
		var ok bool
		current, ok = current.properties()[segment]
		if !ok {
			return schemaNode{}, false
		}
	}
	return current, true
}

func (n schemaNode) items() (schemaNode, bool) {
	if !n.isType(framevalue.SchemaTypeArray) {
		return schemaNode{}, false
	}
	var items []*jsonschema.Schema
	for _, part := range n.parts {
		if part.Items2020 != nil {
			items = append(items, part.Items2020)
		}
	}
	if len(items) == 0 {
		return schemaNode{}, false
	}
	return conjoinedSchema(items...), true
}

func (n schemaNode) acceptsType(kind framevalue.SchemaType) bool {
	for _, part := range n.parts {
		if part.Bool != nil && !*part.Bool {
			return false
		}
		if part.Types == nil {
			continue
		}
		allowed := part.Types.ToStrings()
		if slices.Contains(allowed, string(kind)) {
			continue
		}
		if kind == framevalue.SchemaTypeInteger && slices.Contains(allowed, string(framevalue.SchemaTypeNumber)) {
			continue
		}
		return false
	}
	return true
}

func (n schemaNode) types() []framevalue.SchemaType {
	types := slices.DeleteFunc(framevalue.ProfileSchema().Types, func(kind framevalue.SchemaType) bool {
		return !n.acceptsType(kind)
	})
	if slices.Contains(types, framevalue.SchemaTypeNumber) {
		types = slices.DeleteFunc(types, func(kind framevalue.SchemaType) bool { return kind == framevalue.SchemaTypeInteger })
	}
	return types
}

func (n schemaNode) inputTypes() []framevalue.SchemaType {
	return slices.DeleteFunc(n.types(), func(kind framevalue.SchemaType) bool { return kind == framevalue.SchemaTypeNull })
}

func (n schemaNode) isType(kind framevalue.SchemaType) bool {
	return slices.Equal(n.types(), []framevalue.SchemaType{kind})
}

func (n schemaNode) formKind() (extension.TerminalFormKind, []string, bool) {
	for _, part := range n.parts {
		if part.Enum != nil {
			return n.choiceForm(part.Enum.Values)
		}
	}
	types := n.inputTypes()
	if len(types) != 1 {
		return "", nil, false
	}
	switch types[0] {
	case framevalue.SchemaTypeString:
		return extension.TerminalFormText, nil, true
	case framevalue.SchemaTypeInteger:
		return extension.TerminalFormInteger, nil, true
	case framevalue.SchemaTypeNumber:
		return extension.TerminalFormNumber, nil, true
	case framevalue.SchemaTypeBoolean:
		return extension.TerminalFormBoolean, nil, true
	default:
		return "", nil, false
	}
}

func (n schemaNode) choiceForm(values []any) (extension.TerminalFormKind, []string, bool) {
	var options []string
	for _, value := range values {
		if value == nil || n.validateValue(value) != nil {
			continue
		}
		text, ok := value.(string)
		if !ok {
			return "", nil, false
		}
		// A schema may repeat a value, but there is only one choice to make of it.
		if !slices.Contains(options, text) {
			options = append(options, text)
		}
	}
	if len(options) == 0 {
		return "", nil, false
	}
	return extension.TerminalFormChoice, options, true
}

func (n schemaNode) validate(document jsontext.Value) error {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(document))
	if err != nil {
		return err
	}
	return n.validateValue(value)
}

func (n schemaNode) validateValue(value any) error {
	for _, part := range n.parts {
		if err := part.Validate(value); err != nil {
			return err
		}
	}
	return nil
}

func (n schemaNode) required() []string {
	var required []string
	for _, part := range n.parts {
		for _, name := range part.Required {
			if !slices.Contains(required, name) {
				required = append(required, name)
			}
		}
	}
	return required
}

func (n schemaNode) requireBound(prefix string, bound []string) error {
	join := func(name string) string { return string(jsontext.Pointer(prefix).AppendToken(name)) }
	partial := func(path string) bool {
		return slices.ContainsFunc(bound, func(value string) bool {
			return value != path && jsontext.Pointer(path).Contains(jsontext.Pointer(value))
		})
	}
	for _, name := range n.required() {
		if path := join(name); !slices.Contains(bound, path) && !partial(path) {
			return fmt.Errorf("required input %q is not bound", path)
		}
	}
	for name, child := range n.properties() {
		path := join(name)
		if !partial(path) {
			continue
		}
		if err := child.requireBound(path, bound); err != nil {
			return err
		}
	}
	return nil
}
