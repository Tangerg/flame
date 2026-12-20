package builtin

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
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
		"header":  {MaxLength: new(uint64(transcript.MaximumQuestionHeaderCharacters))},
		"options": {MinItems: new(uint64(questioncontract.MinimumOptions)), MaxItems: new(uint64(questioncontract.MaximumOptions))},
	}}
}

type optionArg struct {
	Label       string `json:"label" jsonschema:"minLength=1" jsonschema_description:"The choice as shown to the user, in a few words."`
	Description string `json:"description,omitempty" jsonschema_description:"One line on what the choice means or implies."`
}

func (a askUserArgs) toFields() []transcript.QuestionField {
	fields := make([]transcript.QuestionField, len(a.Questions))
	for i, q := range a.Questions {
		fields[i] = transcript.QuestionField{Prompt: q.Question, Header: q.Header, Kind: questioncontract.Text}
		if len(q.Options) == 0 {
			continue
		}
		fields[i].Kind, fields[i].Multiple, fields[i].AllowCustom = questioncontract.Choice, q.MultiSelect, true
		for _, o := range q.Options {
			fields[i].Options = append(fields[i].Options, transcript.QuestionOption{Label: o.Label, Description: o.Description})
		}
	}
	return fields
}

func NewAskUser() (toolcontract.Tool, error) {
	return newQuestionTool(
		toolcontract.FuncConfig{
			Name: string(builtincontract.AskUser),
			Description: fmt.Sprintf("Ask the user up to %d questions and wait for the answers.\n\n"+
				"Use it only when you cannot continue without a decision, a clarification or information only the user has; do not use it for progress updates or to confirm what the user already asked for. "+
				"For a multiple-choice question give %d to %d options with your recommended option first; the user can still type their own answer. Omit options for a free-text question.",
				questioncontract.MaximumFields, questioncontract.MinimumOptions, questioncontract.MaximumOptions),
		},
		askUserPlan,
	)
}

func askUserPlan(_ context.Context, args askUserArgs) (questionPlan, error) {
	fields := args.toFields()
	question := transcript.Question{Fields: fields}
	return questionPlan{question: question, answer: func(answer run.QuestionAnswer) (string, error) {
		answered := question
		answered.Answers = answer.Answers()
		if err := answered.Validate(); err != nil {
			return "", fmt.Errorf("%s: restored answer: %w", builtincontract.AskUser, err)
		}
		return answerText(fields, answered.Answers), nil
	}}, nil
}

func answerText(fields []transcript.QuestionField, answers [][]string) string {
	if len(fields) == 1 {
		if len(answers[0]) == 0 {
			return "The user skipped this question."
		}
		return strings.Join(answers[0], "\n")
	}
	var b strings.Builder
	for i, q := range fields {
		label := q.Header
		if label == "" {
			label = q.Prompt
		}
		if len(answers[i]) == 0 {
			fmt.Fprintf(&b, "%s (skipped)\n", label)
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", label, strings.Join(answers[i], ", "))
	}
	return strings.TrimSpace(b.String())
}
