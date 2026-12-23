package builtin

import (
	"context"
	"fmt"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// questioner is a call the user settles. ask changes nothing; answered receives
// the exact question the user saw, however long ago it was asked.
type questioner[Args any] interface {
	ask(ctx context.Context, args Args) (transcript.Question, error)
	answered(ctx context.Context, question transcript.Question) (string, error)
}

type questionTool[Args any] struct {
	definition toolcontract.Definition
	signature  toolcontract.Signature[Args, string]
	questioner questioner[Args]
}

func newQuestionTool[Args any](config toolcontract.FuncConfig, questioner questioner[Args]) (toolcontract.Tool, error) {
	signature, err := toolcontract.NewSignature[Args, string]()
	if err != nil {
		return nil, fmt.Errorf("%s: derive signature: %w", config.Name, err)
	}
	definition := toolcontract.Definition{
		Name: config.Name, Description: config.Description, Effect: config.Effect,
		InputSchema: signature.InputSchema(), OutputSchema: signature.OutputSchema(),
	}
	if err := definition.Validate(); err != nil {
		return nil, fmt.Errorf("%s: invalid definition: %w", config.Name, err)
	}
	return &questionTool[Args]{definition: definition, signature: signature, questioner: questioner}, nil
}

func (t *questionTool[Args]) Definition() toolcontract.Definition { return t.definition }

func (t *questionTool[Args]) InputValidator() func([]byte) error {
	return t.signature.InputValidator()
}

func (t *questionTool[Args]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	if continued, ok := invocation.Continuation(); ok {
		return t.settle(ctx, continued)
	}
	args, err := t.signature.Decode(invocation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	request, err := t.request(ctx, invocation, args)
	if err != nil {
		return toolcontract.Result{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", t.definition.Name, err))
	}
	return toolcontract.Result{InputRequest: request}, nil
}

func (t *questionTool[Args]) request(ctx context.Context, invocation toolcontract.Invocation, args Args) (*toolcontract.InputRequest, error) {
	question, err := t.questioner.ask(ctx, args)
	if err != nil {
		return nil, err
	}
	arguments, err := tool.ParseArguments(invocation.Arguments())
	if err != nil {
		return nil, fmt.Errorf("admitted arguments: %w", err)
	}
	prompt := runs.QuestionPrompt{ToolName: t.definition.Name, Arguments: arguments, Fields: question.Fields, Review: question.Review}
	if err := prompt.Validate(); err != nil {
		return nil, err
	}
	return runinput.Request(ctx, prompt)
}

func (t *questionTool[Args]) settle(ctx context.Context, continued toolcontract.Continuation) (toolcontract.Result, error) {
	interrupt, resolution, err := runinput.Resolve(continued)
	if err != nil {
		return toolcontract.Result{}, err
	}
	prompt, asked := interrupt.(runs.QuestionPrompt)
	if !asked {
		return toolcontract.Result{}, fmt.Errorf("%s: the continued call did not ask a question", t.definition.Name)
	}
	question, err := prompt.Question().Answer(*resolution.Question())
	if err != nil {
		return toolcontract.Result{}, fmt.Errorf("%s: restored answer: %w", t.definition.Name, err)
	}
	text, err := t.questioner.answered(ctx, question)
	if err != nil {
		return toolcontract.Result{}, err
	}
	output, err := t.signature.Encode(text)
	return toolcontract.Result{Output: output}, err
}
