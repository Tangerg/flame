package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"strings"
	"unicode"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

type ToolConfig struct {
	Name        string
	Title       string
	Description string
	Effect      tool.Effect
}

// NewTool builds a model Tool over wire types. Published Flame JSON is
// camelCase while every Tool the model reads is snake_case, so the wire types
// stay the single owner of each field and only their names are projected.
// The projection follows the wire schema: map keys and opaque values keep
// their spelling.
func NewTool[P, R any](config ToolConfig, function func(context.Context, P) (R, error)) (tool.Tool, error) {
	if function == nil {
		return nil, fmt.Errorf("plugin: Tool %q requires a function", config.Name)
	}
	model, err := newModelTool[P, R](config)
	if err != nil {
		return nil, err
	}
	return functionTool[P, R]{model, function}, nil
}

// ToolCommand binds a model Tool to the same method and retained reply as
// its business command. Execute receives the admitted JSON used by the receipt
// digest. The command owner decodes it once, after checking for replay.
type ToolCommand[R any] struct {
	Method  string
	Execute func(context.Context, frame.Invocation) (R, error)
	// DecodeReply adds any owner-specific checks to the standard reply codec.
	DecodeReply func([]byte) (R, error)
}

func NewCommandTool[P, R any](config ToolConfig, command ToolCommand[R]) (tool.Tool, error) {
	if !frame.ValidName(command.Method) || command.Execute == nil {
		return nil, fmt.Errorf("plugin: Tool %q requires a command method and handler", config.Name)
	}
	if command.DecodeReply == nil {
		command.DecodeReply = DecodeReply[R]
	}
	model, err := newModelTool[P, R](config)
	if err != nil {
		return nil, err
	}
	return commandTool[P, R]{model, command}, nil
}

func newModelTool[P, R any](config ToolConfig) (*modelTool[P, R], error) {
	if strings.TrimSpace(config.Title) == "" || strings.TrimSpace(config.Description) == "" {
		return nil, fmt.Errorf("plugin: Tool %q requires a title and description", config.Name)
	}
	signature, err := tool.NewSignature[P, R]()
	if err != nil {
		return nil, fmt.Errorf("plugin: Tool %q signature: %w", config.Name, err)
	}
	definition := tool.Definition{
		Name: config.Name, Title: config.Title, Description: config.Description, Effect: config.Effect,
		InputSchema: signature.InputSchema(), OutputSchema: signature.OutputSchema(),
	}
	input, err := newProjection(definition.InputSchema.JSON())
	if err != nil {
		return nil, fmt.Errorf("plugin: Tool %q input: %w", config.Name, err)
	}
	if definition.InputSchema, err = modelSchema(definition.InputSchema); err != nil {
		return nil, fmt.Errorf("plugin: Tool %q input: %w", config.Name, err)
	}
	var output *projection
	if definition.OutputSchema.Valid() {
		if output, err = newProjection(definition.OutputSchema.JSON()); err != nil {
			return nil, fmt.Errorf("plugin: Tool %q output: %w", config.Name, err)
		}
		if definition.OutputSchema, err = modelSchema(definition.OutputSchema); err != nil {
			return nil, fmt.Errorf("plugin: Tool %q output: %w", config.Name, err)
		}
	}
	if err := definition.Validate(); err != nil {
		return nil, fmt.Errorf("plugin: Tool %q: %w", config.Name, err)
	}
	return &modelTool[P, R]{
		definition: definition,
		input:      input,
		output:     output,
		signature:  signature,
	}, nil
}

// WireInput translates admitted model Tool arguments into P's wire JSON and
// leaves a wire request unchanged. A write Tool stores the admitted arguments,
// because Runtime identifies its receipt by their digest, and decodes the
// wire JSON.
func WireInput[P any](admitted framevalue.JSON) (framevalue.JSON, error) {
	schema, err := jsonschema.For[P]()
	if err != nil {
		return framevalue.JSON{}, err
	}
	input, err := newProjection(schema.JSON())
	if err != nil {
		return framevalue.JSON{}, err
	}
	wire, err := input.toWire(admitted.Bytes())
	if err != nil {
		return framevalue.JSON{}, err
	}
	return framevalue.ParseJSON(wire)
}

// DecodeInput decodes admitted model Tool arguments, or the wire request of a
// human command, into P.
func DecodeInput[P any](input framevalue.JSON) (P, error) {
	var value P
	wire, err := WireInput[P](input)
	if err != nil {
		return value, err
	}
	err = wire.Decode(&value)
	return value, err
}

type modelTool[P, R any] struct {
	definition tool.Definition
	input      *projection
	output     *projection
	signature  tool.Signature[P, R]
}

type functionTool[P, R any] struct {
	*modelTool[P, R]
	function func(context.Context, P) (R, error)
}

type commandTool[P, R any] struct {
	*modelTool[P, R]
	command ToolCommand[R]
}

func (t modelTool[P, R]) Definition() tool.Definition { return t.definition }

func (t modelTool[P, R]) InputValidator() func([]byte) error {
	validate := t.signature.InputValidator()
	return func(arguments []byte) error {
		wire, err := t.input.toWire(arguments)
		if err != nil {
			return err
		}
		return validate(wire)
	}
}

func (t functionTool[P, R]) Call(ctx context.Context, invocation tool.Invocation) (tool.Result, error) {
	if err := ctx.Err(); err != nil {
		return tool.Result{}, err
	}
	wire, err := t.input.toWire(invocation.Arguments())
	if err != nil {
		return tool.Result{}, err
	}
	var input P
	if err := jsonv2.Unmarshal(wire, &input, jsonv2.RejectUnknownMembers(true)); err != nil {
		return tool.Result{}, fmt.Errorf("plugin: decode Tool arguments: %w", err)
	}
	return t.result(t.function(ctx, input))
}

func (t commandTool[P, R]) Call(ctx context.Context, invocation tool.Invocation) (tool.Result, error) {
	if err := ctx.Err(); err != nil {
		return tool.Result{}, err
	}
	input, err := framevalue.ParseJSON(invocation.Arguments())
	if err != nil {
		return tool.Result{}, err
	}
	command, err := frame.NewCommandInvocation(string(invocation.IdempotencyKey()), t.command.Method, input)
	if err != nil {
		return tool.Result{}, err
	}
	return t.outcome(t.command.Execute(ctx, command))
}

func (t commandTool[P, R]) receipt() commandReceipt {
	return commandReceipt{method: t.command.Method, decode: func(reply []byte) (tool.Result, error) {
		return t.outcome(t.command.DecodeReply(reply))
	}}
}

func (t commandTool[P, R]) outcome(value R, err error) (tool.Result, error) {
	return t.result(value, RefusedToolFailure(err))
}

func (t modelTool[P, R]) result(value R, err error) (tool.Result, error) {
	if err != nil {
		return tool.Result{}, err
	}
	output, err := t.signature.Encode(value)
	if err != nil {
		return tool.Result{}, fmt.Errorf("plugin: encode Tool result: %w", err)
	}
	if output, err = t.output.modelOutput(output); err != nil {
		return tool.Result{}, err
	}
	return tool.Result{Output: output}, nil
}

func (p *projection) modelOutput(output tool.Output) (tool.Output, error) {
	if p == nil || len(output.Details) == 0 {
		return output, nil
	}
	details, err := p.toModel(output.Details)
	if err != nil {
		return tool.Output{}, err
	}
	return tool.NewJSONOutput(details)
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

func modelSchema(wire jsonschema.Schema) (jsonschema.Schema, error) {
	var out bytes.Buffer
	encoder := jsontext.NewEncoder(&out)
	if err := writeModelSchema(encoder, jsontext.Value(wire.JSON())); err != nil {
		return jsonschema.Schema{}, err
	}
	return jsonschema.Parse(out.Bytes())
}

func writeModelSchema(encoder *jsontext.Encoder, schema jsontext.Value) error {
	return eachMember(encoder, schema, func(keyword string, child jsontext.Value) error {
		if err := encoder.WriteToken(jsontext.String(keyword)); err != nil {
			return err
		}
		switch keyword {
		case "properties":
			seen := make(map[string]bool)
			return eachMember(encoder, child, func(name string, property jsontext.Value) error {
				snake := snakeCase(name)
				if seen[snake] {
					return fmt.Errorf("properties collide as %q", snake)
				}
				seen[snake] = true
				if err := encoder.WriteToken(jsontext.String(snake)); err != nil {
					return err
				}
				return writeModelSchema(encoder, property)
			})
		case "$defs":
			return eachMember(encoder, child, func(name string, definition jsontext.Value) error {
				if err := encoder.WriteToken(jsontext.String(name)); err != nil {
					return err
				}
				return writeModelSchema(encoder, definition)
			})
		case "required":
			return eachElement(encoder, child, func(_ int, name jsontext.Value) error {
				var field string
				if jsonv2.Unmarshal(name, &field) != nil {
					return encoder.WriteValue(name)
				}
				return encoder.WriteToken(jsontext.String(snakeCase(field)))
			})
		case "additionalProperties", "items", "not":
			return writeModelSchema(encoder, child)
		case "allOf", "anyOf", "oneOf", "prefixItems":
			return eachElement(encoder, child, func(_ int, branch jsontext.Value) error {
				return writeModelSchema(encoder, branch)
			})
		}
		return encoder.WriteValue(child)
	})
}

// eachMember copies an object, letting write emit each member; any other
// value is copied unchanged.
func eachMember(encoder *jsontext.Encoder, value jsontext.Value, write func(string, jsontext.Value) error) error {
	if value.Kind() != '{' {
		return encoder.WriteValue(value)
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(value))
	if _, err := decoder.ReadToken(); err != nil {
		return err
	}
	if err := encoder.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for decoder.PeekKind() != '}' {
		token, err := decoder.ReadToken()
		if err != nil {
			return err
		}
		name := token.String()
		child, err := decoder.ReadValue()
		if err != nil {
			return err
		}
		if err := write(name, child.Clone()); err != nil {
			return err
		}
	}
	return encoder.WriteToken(jsontext.EndObject)
}

// eachElement copies an array, letting write emit each element; any other
// value is copied unchanged.
func eachElement(encoder *jsontext.Encoder, value jsontext.Value, write func(int, jsontext.Value) error) error {
	if value.Kind() != '[' {
		return encoder.WriteValue(value)
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(value))
	if _, err := decoder.ReadToken(); err != nil {
		return err
	}
	if err := encoder.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}
	for index := 0; decoder.PeekKind() != ']'; index++ {
		child, err := decoder.ReadValue()
		if err != nil {
			return err
		}
		if err := write(index, child.Clone()); err != nil {
			return err
		}
	}
	return encoder.WriteToken(jsontext.EndArray)
}

// projection renames the declared members of values that match its wire
// schema. A value's members come from its schema, its $ref target and its
// allOf, anyOf and oneOf branches.
type projection struct {
	root        map[string]any
	definitions map[string]any
}

type schemaSet []map[string]any

func newProjection(raw json.RawMessage) (*projection, error) {
	var root map[string]any
	if err := jsonv2.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	definitions, _ := root["$defs"].(map[string]any)
	return &projection{root: root, definitions: definitions}, nil
}

func (p *projection) toModel(value []byte) ([]byte, error) {
	return p.translate(value, func(set schemaSet, name string) (string, schemaSet) {
		if child, declared := set.property(name); declared {
			return snakeCase(name), p.expand(child...)
		}
		return name, p.expand(set.additional()...)
	})
}

func (p *projection) toWire(value []byte) ([]byte, error) {
	return p.translate(value, func(set schemaSet, name string) (string, schemaSet) {
		for _, schema := range set {
			properties, _ := schema["properties"].(map[string]any)
			for wire := range properties {
				if snakeCase(wire) == name {
					child, _ := set.property(wire)
					return wire, p.expand(child...)
				}
			}
		}
		return name, p.expand(set.additional()...)
	})
}

func (p *projection) translate(value []byte, member func(schemaSet, string) (string, schemaSet)) ([]byte, error) {
	var out bytes.Buffer
	encoder := jsontext.NewEncoder(&out)
	if err := p.write(encoder, jsontext.Value(value), p.expand(p.root), member); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

func (p *projection) write(encoder *jsontext.Encoder, value jsontext.Value, set schemaSet, member func(schemaSet, string) (string, schemaSet)) error {
	switch value.Kind() {
	case '{':
		return eachMember(encoder, value, func(name string, child jsontext.Value) error {
			renamed, childSet := member(set, name)
			if err := encoder.WriteToken(jsontext.String(renamed)); err != nil {
				return err
			}
			return p.write(encoder, child, childSet, member)
		})
	case '[':
		return eachElement(encoder, value, func(index int, child jsontext.Value) error {
			return p.write(encoder, child, p.expand(set.items(index)...), member)
		})
	}
	return encoder.WriteValue(value)
}

func (p *projection) expand(nodes ...any) schemaSet {
	var set schemaSet
	visited := make(map[string]bool)
	var add func(any)
	add = func(node any) {
		schema, ok := node.(map[string]any)
		if !ok {
			return
		}
		set = append(set, schema)
		if ref, ok := schema["$ref"].(string); ok {
			name, local := strings.CutPrefix(ref, "#/$defs/")
			if local && !visited[name] {
				visited[name] = true
				add(p.definitions[name])
			}
		}
		for _, key := range []string{"allOf", "anyOf", "oneOf"} {
			branches, _ := schema[key].([]any)
			for _, branch := range branches {
				add(branch)
			}
		}
	}
	for _, node := range nodes {
		add(node)
	}
	return set
}

func (s schemaSet) property(name string) ([]any, bool) {
	var children []any
	for _, schema := range s {
		properties, _ := schema["properties"].(map[string]any)
		if child, found := properties[name]; found {
			children = append(children, child)
		}
	}
	return children, len(children) > 0
}

func (s schemaSet) additional() []any {
	var children []any
	for _, schema := range s {
		if child, found := schema["additionalProperties"]; found {
			children = append(children, child)
		}
	}
	return children
}

func (s schemaSet) items(index int) []any {
	var children []any
	for _, schema := range s {
		if prefix, ok := schema["prefixItems"].([]any); ok && index < len(prefix) {
			children = append(children, prefix[index])
			continue
		}
		if child, found := schema["items"]; found {
			children = append(children, child)
		}
	}
	return children
}
