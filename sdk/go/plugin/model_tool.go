package plugin

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"unicode"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

// ToolConfig is what a Tool is called. The model chooses it by Name and
// Description, and people see its Title.
type ToolConfig struct {
	Name        string
	Title       string
	Description string
}

// NewQueryTool builds a model Tool that changes nothing over wire types.
// Published Flame JSON is camelCase while every Tool the model reads is
// snake_case, so the wire types stay the single owner of each field and only
// their names are projected. The projection follows the wire schema: map keys
// and opaque values keep their spelling.
func NewQueryTool[P, R any](config ToolConfig, query func(context.Context, P) (R, error)) (Tool, error) {
	if query == nil {
		return Tool{}, fmt.Errorf("plugin: tool %q requires a query", config.Name)
	}
	model, err := newModelTool[P, R](config, toolcontract.EffectSafe)
	if err != nil {
		return Tool{}, err
	}
	binding, err := toolcontract.Bind(queryTool[P, R]{model, query})
	return Tool{binding: binding}, err
}

// ToolCommand shares Frame's typed invocation handler with the model Tool.
// The invocation retains the exact model arguments for receipt identity. P is
// their decoded value with wire field names.
type ToolCommand[P, R any] struct {
	Method  string
	Execute func(context.Context, frame.Invocation, P) (R, error)
	// Failure states a result that the model has to read as a failed call.
	Failure func(R) error
}

// NewCommandTool builds a model Tool over the wire types of NewQueryTool whose
// command leaves a receipt. After an error that is not a refusal, that receipt
// decides whether the command took effect.
func NewCommandTool[P, R any](config ToolConfig, command ToolCommand[P, R]) (Tool, error) {
	if !frame.ValidName(command.Method) || command.Execute == nil {
		return Tool{}, fmt.Errorf("plugin: tool %q requires a command method and handler", config.Name)
	}
	model, err := newModelTool[P, R](config, toolcontract.EffectUnsafe)
	if err != nil {
		return Tool{}, err
	}
	served := commandTool[P, R]{model, command}
	binding, err := toolcontract.Bind(served)
	return Tool{binding: binding, receipt: commandReceipt{method: command.Method, decode: func(reply []byte) (toolcontract.Result, error) {
		return served.outcome(DecodeReply[R](reply))
	}}}, err
}

func newModelTool[P, R any](config ToolConfig, effect toolcontract.Effect) (*modelTool[P, R], error) {
	if strings.TrimSpace(config.Title) == "" || strings.TrimSpace(config.Description) == "" {
		return nil, fmt.Errorf("plugin: tool %q requires a title and description", config.Name)
	}
	signature, err := toolcontract.NewSignature[P, R]()
	if err != nil {
		return nil, fmt.Errorf("plugin: tool %q signature: %w", config.Name, err)
	}
	definition := toolcontract.Definition{
		Name: config.Name, Title: config.Title, Description: config.Description, Effect: effect,
		InputSchema: signature.InputSchema(), OutputSchema: signature.OutputSchema(),
	}
	var input, output *projection
	if definition.InputSchema, input, err = modelSchema(definition.InputSchema); err != nil {
		return nil, fmt.Errorf("plugin: tool %q input: %w", config.Name, err)
	}
	if definition.OutputSchema, output, err = modelSchema(definition.OutputSchema); err != nil {
		return nil, fmt.Errorf("plugin: tool %q output: %w", config.Name, err)
	}
	if err := definition.Validate(); err != nil {
		return nil, fmt.Errorf("plugin: tool %q: %w", config.Name, err)
	}
	return &modelTool[P, R]{
		definition: definition,
		input:      input,
		output:     output,
		signature:  signature,
	}, nil
}

// WireInput projects a retained model document back to its wire field names.
// Live Tool handlers receive the typed projection directly.
func WireInput[P any](admitted framevalue.JSON) (framevalue.JSON, error) {
	schema, err := jsonschema.For[P]()
	if err != nil {
		return framevalue.JSON{}, err
	}
	_, input, err := modelSchema(schema)
	if err != nil {
		return framevalue.JSON{}, err
	}
	if input == nil {
		return admitted, admitted.Validate()
	}
	wire, err := input.toWire(admitted.Bytes())
	if err != nil {
		return framevalue.JSON{}, err
	}
	return framevalue.ParseJSON(wire)
}

type modelTool[P, R any] struct {
	definition toolcontract.Definition
	input      *projection
	output     *projection
	signature  toolcontract.Signature[P, R]
}

type queryTool[P, R any] struct {
	*modelTool[P, R]
	query func(context.Context, P) (R, error)
}

type commandTool[P, R any] struct {
	*modelTool[P, R]
	command ToolCommand[P, R]
}

func (t modelTool[P, R]) Definition() toolcontract.Definition { return t.definition }

func (t modelTool[P, R]) InputValidator() func([]byte) error {
	validate := t.signature.InputValidator()
	if t.input == nil {
		return validate
	}
	return func(arguments []byte) error {
		wire, err := t.input.toWire(arguments)
		if err != nil {
			return err
		}
		return validate(wire)
	}
}

func (t modelTool[P, R]) decode(invocation toolcontract.Invocation) (P, error) {
	if t.input == nil {
		return t.signature.Decode(invocation)
	}
	var input P
	wire, err := t.input.toWire([]byte(invocation.Arguments()))
	if err != nil {
		return input, err
	}
	if err := json.Unmarshal(wire, &input, json.RejectUnknownMembers(true)); err != nil {
		return input, fmt.Errorf("plugin: decode tool arguments: %w", err)
	}
	return input, nil
}

func (t queryTool[P, R]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	input, err := t.decode(invocation)
	if err != nil {
		return toolcontract.Result{}, ToolFailure(toolcontract.EffectSafe, err)
	}
	result, err := t.result(t.query(ctx, input))
	return result, ToolFailure(toolcontract.EffectSafe, err)
}

func (t commandTool[P, R]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	input, err := t.decode(invocation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	original, err := framevalue.ParseJSON([]byte(invocation.Arguments()))
	if err != nil {
		return toolcontract.Result{}, err
	}
	command, err := frame.NewCommandInvocation(string(invocation.IdempotencyKey()), t.command.Method, original)
	if err != nil {
		return toolcontract.Result{}, err
	}
	return t.outcome(t.command.Execute(ctx, command, input))
}

func (t commandTool[P, R]) outcome(value R, err error) (toolcontract.Result, error) {
	if err == nil && t.command.Failure != nil {
		err = t.command.Failure(value)
	}
	return t.result(value, err)
}

func (t modelTool[P, R]) result(value R, err error) (toolcontract.Result, error) {
	if err != nil {
		return toolcontract.Result{}, err
	}
	output, err := t.signature.Encode(value)
	if err != nil {
		return toolcontract.Result{}, fmt.Errorf("plugin: encode tool result: %w", err)
	}
	if output, err = t.output.modelOutput(output); err != nil {
		return toolcontract.Result{}, err
	}
	return toolcontract.Result{Output: output}, nil
}

func (p *projection) modelOutput(output toolcontract.Output) (toolcontract.Output, error) {
	if p == nil || len(output.Details) == 0 {
		return output, nil
	}
	details, err := p.toModel(output.Details)
	if err != nil {
		return toolcontract.Output{}, err
	}
	return toolcontract.NewJSONOutput(details)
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

func modelSchema(wire jsonschema.Schema) (jsonschema.Schema, *projection, error) {
	if !wire.Valid() {
		return wire, nil, nil
	}
	raw := wire.JSON()
	var out bytes.Buffer
	p := &projection{wireNames: make(map[string][]string)}
	if err := p.writeSchema(newProjectionStream(raw, &out)); err != nil {
		return jsonschema.Schema{}, nil, err
	}
	model := bytes.TrimSuffix(out.Bytes(), []byte("\n"))
	if bytes.Equal(raw, model) {
		return wire, nil, nil
	}
	schema, err := jsonschema.Parse(model)
	if err != nil {
		return jsonschema.Schema{}, nil, err
	}
	if err := json.Unmarshal(raw, &p.root); err != nil {
		return jsonschema.Schema{}, nil, err
	}
	p.definitions, _ = p.root["$defs"].(map[string]any)
	return schema, p, nil
}

func (p *projection) writeSchema(s projectionStream) error {
	return s.object(func(keyword string) error {
		if err := s.text(keyword); err != nil {
			return err
		}
		switch keyword {
		case "properties":
			return s.object(func(name string) error {
				snake := snakeCase(name)
				if !slices.Contains(p.wireNames[snake], name) {
					p.wireNames[snake] = append(p.wireNames[snake], name)
				}
				if err := s.text(snake); err != nil {
					return fmt.Errorf("plugin: project property %q: %w", name, err)
				}
				return p.writeSchema(s)
			})
		case "$defs":
			return s.object(func(name string) error {
				if err := s.text(name); err != nil {
					return err
				}
				return p.writeSchema(s)
			})
		case "required":
			return s.array(func(int) error {
				if s.in.PeekKind() != '"' {
					return s.copyValue()
				}
				field, err := s.in.ReadToken()
				if err != nil {
					return err
				}
				return s.text(snakeCase(field.String()))
			})
		case "additionalProperties", "items", "not":
			return p.writeSchema(s)
		case "allOf", "anyOf", "oneOf", "prefixItems":
			return s.array(func(int) error { return p.writeSchema(s) })
		}
		return s.copyValue()
	})
}

// Schema and value projection share one pass over a document. Each callback
// consumes exactly one child. The encoder rejects colliding projected names.
type projectionStream struct {
	in  *jsontext.Decoder
	out *jsontext.Encoder
}

func newProjectionStream(value []byte, out *bytes.Buffer) projectionStream {
	return projectionStream{jsontext.NewDecoder(bytes.NewReader(value)), jsontext.NewEncoder(out)}
}

func (s projectionStream) text(value string) error {
	return s.out.WriteToken(jsontext.String(value))
}

func (s projectionStream) copyToken() error {
	token, err := s.in.ReadToken()
	if err != nil {
		return err
	}
	return s.out.WriteToken(token)
}

func (s projectionStream) copyValue() error {
	value, err := s.in.ReadValue()
	if err != nil {
		return err
	}
	return s.out.WriteValue(value)
}

func (s projectionStream) object(write func(string) error) error {
	if s.in.PeekKind() != '{' {
		return s.copyValue()
	}
	if err := s.copyToken(); err != nil {
		return err
	}
	for s.in.PeekKind() != '}' {
		name, err := s.in.ReadToken()
		if err != nil {
			return err
		}
		if err := write(name.String()); err != nil {
			return err
		}
	}
	return s.copyToken()
}

func (s projectionStream) array(write func(int) error) error {
	if s.in.PeekKind() != '[' {
		return s.copyValue()
	}
	if err := s.copyToken(); err != nil {
		return err
	}
	for index := 0; s.in.PeekKind() != ']'; index++ {
		if err := write(index); err != nil {
			return err
		}
	}
	return s.copyToken()
}

// projection renames the declared members of values that match its wire
// schema. A value's members come from its schema, its $ref target and its
// allOf, anyOf and oneOf branches.
type projection struct {
	root        map[string]any
	definitions map[string]any
	// Different objects may use different spellings of the same model field.
	wireNames map[string][]string
}

type schemaSet []map[string]any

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
		for _, wire := range p.wireNames[name] {
			if child, found := set.property(wire); found {
				return wire, p.expand(child...)
			}
		}
		return name, p.expand(set.additional()...)
	})
}

func (p *projection) translate(value []byte, member func(schemaSet, string) (string, schemaSet)) ([]byte, error) {
	var out bytes.Buffer
	s := newProjectionStream(value, &out)
	var write func(schemaSet) error
	write = func(set schemaSet) error {
		if len(set) == 0 {
			return s.copyValue()
		}
		switch s.in.PeekKind() {
		case '{':
			return s.object(func(name string) error {
				renamed, child := member(set, name)
				if err := s.text(renamed); err != nil {
					return err
				}
				return write(child)
			})
		case '[':
			return s.array(func(index int) error {
				return write(p.expand(set.items(index)...))
			})
		}
		return s.copyValue()
	}
	if err := write(p.expand(p.root)); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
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
