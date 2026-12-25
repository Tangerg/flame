package builtin

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"

	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

type askUserArgs struct {
	Questions []questionArg `json:"questions" jsonschema:"required,minItems=1" jsonschema_description:"The questions to ask, in the order the user should answer them."`
}

type questionArg struct {
	Question    string      `json:"question" jsonschema:"minLength=1" jsonschema_description:"The complete question, ending with a question mark."`
	Header      string      `json:"header,omitempty" jsonschema_description:"Very short label for the question, such as Database."`
	Options     []optionArg `json:"options,omitempty" jsonschema_description:"Choices for a multiple-choice question, recommended choice first. Omit for a free-text answer."`
	MultiSelect bool        `json:"multi_select,omitzero" jsonschema_description:"Let the user pick more than one option. Only valid with options."`
}

func (askUserArgs) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"questions": {MaxItems: new(uint64(questioncontract.MaximumFields))},
	}}
}

func (questionArg) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"header":  {MaxLength: new(uint64(questioncontract.MaximumHeaderCharacters))},
		"options": {MinItems: new(uint64(questioncontract.MinimumChoices)), MaxItems: new(uint64(questioncontract.MaximumChoices))},
	}}
}

type optionArg struct {
	Label       string `json:"label" jsonschema:"minLength=1" jsonschema_description:"The choice as shown to the user, in a few words."`
	Description string `json:"description,omitempty" jsonschema_description:"One line on what the choice means or implies."`
}

func (q questionArg) field() questioncontract.Field {
	field := questioncontract.Field{Header: q.Header, Prompt: q.Question, Kind: questioncontract.Text}
	if len(q.Options) == 0 {
		return field
	}
	field.Kind, field.AllowCustom = questioncontract.Single, true
	if q.MultiSelect {
		field.Kind = questioncontract.Multi
	}
	for _, option := range q.Options {
		field.Choices = append(field.Choices, questioncontract.Choice(option))
	}
	return field
}

type userQuestioner struct{}

func NewAskUser() (toolcontract.Tool, error) {
	return newQuestionTool[askUserArgs](
		toolcontract.FuncConfig{
			Name: string(builtincontract.AskUser), Effect: toolcontract.EffectSafe,
			Description: fmt.Sprintf("Ask the user up to %d questions and wait for the answers.\n\n"+
				"Use it only when you cannot continue without a decision, a clarification or information only the user has; do not use it for progress updates or to confirm what the user already asked for. "+
				"For a multiple-choice question give %d to %d options with your recommended option first; the user can still type their own answer. Omit options for a free-text question.",
				questioncontract.MaximumFields, questioncontract.MinimumChoices, questioncontract.MaximumChoices),
		},
		userQuestioner{},
	)
}

func (userQuestioner) ask(_ context.Context, args askUserArgs) (transcript.Question, error) {
	fields := make([]questioncontract.Field, len(args.Questions))
	for i, question := range args.Questions {
		fields[i] = question.field()
	}
	return transcript.Question{Fields: fields}, nil
}

func (userQuestioner) answered(_ context.Context, question transcript.Question) (string, error) {
	if len(question.Fields) == 1 {
		words := question.Answers[0].Words()
		if len(words) == 0 {
			return "The user skipped this question.", nil
		}
		return strings.Join(words, "\n"), nil
	}
	lines := make([]string, len(question.Fields))
	for i, field := range question.Fields {
		lines[i] = cmp.Or(field.Header, field.Prompt)
		if words := question.Answers[i].Words(); len(words) > 0 {
			lines[i] += ": " + strings.Join(words, ", ")
		} else {
			lines[i] += " (skipped)"
		}
	}
	return strings.Join(lines, "\n"), nil
}
