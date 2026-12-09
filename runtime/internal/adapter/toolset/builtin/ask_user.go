package builtin

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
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

func (a askUserArgs) arguments() (string, error) {
	b, err := json.Marshal(a)
	if err != nil {
		return "", fmt.Errorf("%s: encode arguments: %w", builtincontract.AskUser, err)
	}
	return string(b), nil
}

func NewAskUser(interrupt runs.InterruptFunc) (toolcontract.Tool, error) {
	return newInterruptTool[askUserArgs](
		toolcontract.FuncConfig{
			Name: string(builtincontract.AskUser),
			Description: fmt.Sprintf("Ask the user up to %d questions and wait for the answers.\n\n"+
				"Use it only when you cannot continue without a decision, a clarification or information only the user has; do not use it for progress updates or to confirm what the user already asked for. "+
				"For a multiple-choice question give %d to %d options with your recommended option first; the user can still type their own answer. Omit options for a free-text question.",
				questioncontract.MaximumFields, questioncontract.MinimumOptions, questioncontract.MaximumOptions),
		},
		interrupt,
		askUserPlan,
		askUserResolve,
	)
}

func askUserPlan(_ context.Context, args askUserArgs) (runs.Interrupt, error) {
	arguments, err := args.arguments()
	if err != nil {
		return nil, err
	}
	pending := runs.QuestionPrompt{
		ToolName:  string(builtincontract.AskUser),
		Arguments: arguments,
		Fields:    args.toFields(),
	}
	if err := pending.Validate(); err != nil {
		return nil, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", builtincontract.AskUser, err))
	}
	return pending, nil
}

func askUserResolve(_ context.Context, args askUserArgs, resolution run.InterruptResolution) (string, error) {
	in := runs.QuestionPrompt{ToolName: string(builtincontract.AskUser), Fields: args.toFields()}
	return answerText(in, resolution.Question().Answers()), nil
}

func answerText(in runs.QuestionPrompt, answers [][]string) string {
	if len(in.Fields) == 1 {
		return strings.Join(answers[0], "\n")
	}
	var b strings.Builder
	for i, q := range in.Fields {
		label := q.Header
		if label == "" {
			label = q.Prompt
		}
		fmt.Fprintf(&b, "%s: %s\n", label, strings.Join(answers[i], ", "))
	}
	return strings.TrimSpace(b.String())
}
