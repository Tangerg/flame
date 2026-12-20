package builtin

import (
	"context"
	"fmt"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type questionPlan struct {
	question transcript.Question
	answer   func(run.QuestionAnswer) (string, error)
}

type questionTool[Args any] struct {
	definition toolcontract.Definition
	signature  toolcontract.Signature[Args, string]
	plan       func(context.Context, Args) (questionPlan, error)
}

func newQuestionTool[Args any](config toolcontract.FuncConfig, plan func(context.Context, Args) (questionPlan, error)) (toolcontract.Tool, error) {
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
	return &questionTool[Args]{definition: definition, signature: signature, plan: plan}, nil
}

func (t *questionTool[Args]) Definition() toolcontract.Definition { return t.definition }

func (t *questionTool[Args]) InputValidator() func([]byte) error {
	return t.signature.InputValidator()
}

func (t *questionTool[Args]) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	args, err := t.signature.Decode(invocation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	plan, err := t.plan(ctx, args)
	if err != nil {
		return toolcontract.Result{}, err
	}
	arguments, err := tool.ParseArguments(invocation.Arguments())
	if err != nil {
		return toolcontract.Result{}, fmt.Errorf("%s: admitted arguments: %w", t.definition.Name, err)
	}
	prompt := runs.QuestionPrompt{ToolName: t.definition.Name, Arguments: arguments, Fields: plan.question.Fields, Review: plan.question.Review}
	continued, ok := invocation.Continuation()
	if !ok {
		if err := prompt.Validate(); err != nil {
			return toolcontract.Result{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("%s: %w", t.definition.Name, err))
		}
		request, err := runinput.Request(ctx, prompt)
		return toolcontract.Result{InputRequest: request}, err
	}
	resolution, err := runinput.Resolve(ctx, continued, prompt)
	if err != nil {
		return toolcontract.Result{}, err
	}
	answer := resolution.Question()
	if (plan.question.Review != nil) != (answer.Review() != nil) {
		return toolcontract.Result{}, fmt.Errorf("%s: answer differs from the requested review", t.definition.Name)
	}
	text, err := plan.answer(*answer)
	if err != nil {
		return toolcontract.Result{}, err
	}
	output, err := t.signature.Encode(text)
	if err != nil {
		return toolcontract.Result{}, err
	}
	return toolcontract.Result{Output: output}, nil
}
