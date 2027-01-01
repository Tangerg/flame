package mcp

import (
	"cmp"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/question"
	sdk "github.com/Tangerg/go-sdk/mcp"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const (
	formMode       = "form"
	acceptAction   = "accept"
	declineAction  = "decline"
	arrayProperty  = "array"
	booleanType    = "boolean"
	stringProperty = "string"
)

// form is what a server asks of the user. Each of its Fields stands for one
// property of the object that the server wants back.
type form struct {
	asker      *question.Asker
	fields     []question.Field
	properties []formProperty
}

type formProperty struct {
	formSchema
	name     string
	required bool
}

// formSchema has the keywords that MCP allows for a requested object and for its
// properties.
type formSchema struct {
	Type        string                `json:"type"`
	Title       string                `json:"title"`
	Description string                `json:"description"`
	Properties  map[string]formSchema `json:"properties"`
	Required    []string              `json:"required"`
	Format      string                `json:"format"`
	Minimum     *float64              `json:"minimum"`
	Maximum     *float64              `json:"maximum"`
	MinLength   *float64              `json:"minLength"`
	MaxLength   *float64              `json:"maxLength"`
	MinItems    *float64              `json:"minItems"`
	MaxItems    *float64              `json:"maxItems"`
	Enum        []string              `json:"enum"`
	EnumNames   []string              `json:"enumNames"`
	OneOf       []formChoice          `json:"oneOf"`
	AnyOf       []formChoice          `json:"anyOf"`
	Items       *formSchema           `json:"items"`
	Default     jsontext.Value        `json:"default"`
}

type formChoice struct {
	Const       string `json:"const"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (c formChoice) label() string { return strings.TrimSpace(cmp.Or(c.Title, c.Const)) }

// elicitedForm reads a request that a server sends while its call waits.
func elicitedForm(server mcpserver.Name, params *sdk.ElicitParams) (*form, error) {
	if params.Mode != "" && params.Mode != formMode {
		return nil, fmt.Errorf("mcp: an elicitation in %s mode is not supported", params.Mode)
	}
	requested, err := jsonv1.Marshal(params.RequestedSchema)
	if err != nil {
		return nil, fmt.Errorf("mcp: requested form: %w", err)
	}
	return newForm(server, params.Message, requested)
}

// continuedForm reads a request that a server returns in place of a result. The
// schema of an answer holds the requested one.
func continuedForm(server mcpserver.Name, request toolcontract.InputRequest) (*form, error) {
	var message string
	if err := json.Unmarshal(request.Prompt(), &message); err != nil {
		return nil, fmt.Errorf("mcp: requested form: %w", err)
	}
	var answer struct {
		OneOf []struct {
			Properties struct {
				Content jsontext.Value `json:"content"`
			} `json:"properties"`
		} `json:"oneOf"`
	}
	if err := json.Unmarshal(request.ResponseSchema().JSON(), &answer); err != nil {
		return nil, fmt.Errorf("mcp: requested form: %w", err)
	}
	for _, branch := range answer.OneOf {
		if branch.Properties.Content != nil {
			return newForm(server, message, branch.Properties.Content)
		}
	}
	return nil, fmt.Errorf("mcp: the server %s requests no form", server)
}

func newForm(server mcpserver.Name, message string, requested []byte) (*form, error) {
	var schema formSchema
	if err := json.Unmarshal(requested, &schema); err != nil {
		return nil, fmt.Errorf("mcp: requested form: %w", err)
	}
	f := &form{asker: &question.Asker{Name: server.String(), Message: strings.TrimSpace(message)}, fields: []question.Field{}}
	for _, name := range schema.propertyOrder() {
		property := formProperty{formSchema: schema.Properties[name], name: name, required: slices.Contains(schema.Required, name)}
		field, err := property.field()
		if err != nil {
			return nil, err
		}
		f.properties, f.fields = append(f.properties, property), append(f.fields, field)
	}
	if len(f.fields) == 1 && f.asker.Message != "" {
		// The message asks for the only answer, and the property explains it.
		only := &f.fields[0]
		only.Description = strings.TrimSpace(only.Prompt + "\n" + only.Description)
		only.Prompt, f.asker.Message = f.asker.Message, ""
	}
	if err := question.Validate(f.asker, f.fields); err != nil {
		return nil, fmt.Errorf("mcp: requested form: %w", err)
	}
	return f, nil
}

// propertyOrder follows the list of the required properties, the only order that
// survives decoding.
func (s formSchema) propertyOrder() []string {
	order := slices.DeleteFunc(slices.Clone(s.Required), func(name string) bool {
		_, known := s.Properties[name]
		return !known
	})
	for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
	}
	return order
}

func (p formProperty) field() (question.Field, error) {
	field := question.Field{
		Prompt: cmp.Or(strings.TrimSpace(p.Title), p.name), Description: strings.TrimSpace(p.Description),
		Required: p.required && !p.takesEmpty(),
	}
	choices := p.choices()
	for _, choice := range choices {
		field.Choices = append(field.Choices, question.Choice{Label: choice.label(), Description: choice.Description})
	}
	switch {
	case p.Type == booleanType:
		field.Kind = question.Confirm
	case p.Type == arrayProperty:
		field.Kind, field.Minimum, field.Maximum = question.Multi, atLeast(p.MinItems), p.MaxItems
	case len(choices) > 0:
		field.Kind = question.Single
	case p.Type == string(question.Number), p.Type == string(question.Integer):
		field.Kind, field.Format, field.Minimum, field.Maximum = question.Text, question.Format(p.Type), p.Minimum, p.Maximum
	case p.Type == stringProperty:
		format, err := textFormat(p.Format)
		if err != nil {
			return question.Field{}, err
		}
		field.Kind, field.Format, field.Minimum, field.Maximum = question.Text, format, atLeast(p.MinLength), p.MaxLength
	default:
		return question.Field{}, fmt.Errorf("mcp: the property %q of a form has the unsupported type %q", p.name, p.Type)
	}
	if proposed := p.proposed(choices); field.Accept(proposed) == nil && len(proposed.Words()) > 0 {
		field.Proposed = &proposed
	}
	return field, nil
}

// takesEmpty reports whether an empty list is an answer too.
func (p formProperty) takesEmpty() bool {
	return p.Type == arrayProperty && (p.MinItems == nil || *p.MinItems < 1)
}

// atLeast drops a bound that every answer meets.
func atLeast(minimum *float64) *float64 {
	if minimum != nil && *minimum <= 1 {
		return nil
	}
	return minimum
}

func textFormat(format string) (question.Format, error) {
	switch format {
	case "", string(question.Email), string(question.URI), string(question.Date):
		return question.Format(format), nil
	case "date-time":
		return question.DateTime, nil
	default:
		return "", fmt.Errorf("mcp: the format %q of a form is not supported", format)
	}
}

func (s formSchema) choices() []formChoice {
	switch {
	case s.Items != nil:
		return s.Items.choices()
	case s.OneOf != nil:
		return s.OneOf
	case s.AnyOf != nil:
		return s.AnyOf
	}
	choices := make([]formChoice, len(s.Enum))
	for index, value := range s.Enum {
		choices[index] = formChoice{Const: value}
		if index < len(s.EnumNames) {
			choices[index].Title = s.EnumNames[index]
		}
	}
	return choices
}

// proposed reads the default of the property. One of another type proposes nothing.
func (p formProperty) proposed(choices []formChoice) question.Value {
	var words []string
	switch p.Default.Kind() {
	case 't':
		return question.Value{Chosen: []string{question.Yes}}
	case 'f':
		return question.Value{Chosen: []string{question.No}}
	case '0':
		return question.Value{Text: string(p.Default)}
	case '"':
		words = make([]string, 1)
		_ = json.Unmarshal(p.Default, &words[0])
	case '[':
		_ = json.Unmarshal(p.Default, &words)
	}
	if len(choices) == 0 {
		return question.Value{Text: strings.Join(words, "")}
	}
	var chosen []string
	for _, choice := range choices {
		if slices.Contains(words, choice.Const) {
			chosen = append(chosen, choice.label())
		}
	}
	return question.Value{Chosen: chosen}
}

// reply is what the server gets for an answer that the Fields accepted.
func (f *form) reply(answer run.QuestionAnswer) *sdk.ElicitResult {
	if answer.Declined() {
		return &sdk.ElicitResult{Action: declineAction}
	}
	content := make(sdk.ElicitContent, len(f.properties))
	for index, value := range answer.Values() {
		property := f.properties[index]
		if result := property.content(f.fields[index], value); result != nil {
			content[property.name] = result
		}
	}
	return &sdk.ElicitResult{Action: acceptAction, Content: content}
}

func (p formProperty) content(field question.Field, value question.Value) any {
	constants := make([]string, 0, len(value.Chosen))
	for _, choice := range p.choices() {
		if slices.Contains(value.Chosen, choice.label()) {
			constants = append(constants, choice.Const)
		}
	}
	switch {
	case field.Kind == question.Multi:
		if len(constants) > 0 || p.required {
			return constants
		}
		return nil
	case len(value.Words()) == 0:
		return nil
	case field.Kind == question.Confirm:
		return value.Chosen[0] == question.Yes
	case field.Kind == question.Single:
		return constants[0]
	case field.Format == question.Number, field.Format == question.Integer:
		return jsonv1.RawMessage(strings.TrimSpace(value.Text))
	case field.Format != "":
		return strings.TrimSpace(value.Text)
	default:
		return value.Text
	}
}
