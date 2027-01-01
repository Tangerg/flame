package plugin

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
)

type ModelInputRequest struct {
	Selection ModelSelection `json:"selection"`
	Request   chat.Request   `json:"request"`
}

func (r ModelInputRequest) Validate() error {
	if err := r.Selection.Validate(); err != nil {
		return err
	}
	return r.Request.Validate()
}

// ModelInputResult replaces only the fields it supplies. The zero value
// accepts the request unchanged. Runtime keeps the original tool catalog.
type ModelInputResult struct {
	Messages []chat.Message `json:"messages,omitzero" jsonschema:"minItems=1"`
	Options  *chat.Options  `json:"options,omitzero"`
}

var modelInputMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ModelInputRequest, ModelInputResult], frame.MethodConfig{Name: "flame.model-input/transform.v2", Kind: frame.Query, Target: extension.ScopeCall, Description: "Inspect the model request before final admission. Return only replacement messages or options. Omitted fields stay unchanged."})

func ModelInputMethod() (frame.TypedMethod[ModelInputRequest, ModelInputResult], error) {
	return modelInputMethod()
}

func ModelInputContract() (*plugincontract.Capability, error) { return modelInputContract() }

var modelInputContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: "flame.model-input.v1", Composition: plugincontract.Decoration, Scope: extension.ScopeCall}, modelInputMethod)

// Apply shares the unchanged parts of the original request.
func (r ModelInputResult) Apply(original *chat.Request) (*chat.Request, error) {
	if err := original.Validate(); err != nil {
		return nil, err
	}
	if r.Messages == nil && r.Options == nil {
		return original, nil
	}
	next := *original
	if r.Messages != nil {
		next.Messages = r.Messages
	}
	if r.Options != nil {
		if r.Options.Model != original.Options.Model || r.Options.ReasoningEffort != original.Options.ReasoningEffort {
			return nil, errors.New("model input: transformation cannot replace the captured model options")
		}
		reserved, output := original.Options.MaxOutputTokens, r.Options.MaxOutputTokens
		if (reserved == nil) != (output == nil) || (reserved != nil && *output > *reserved) {
			return nil, errors.New("model input: transformation cannot increase or replace the original output envelope")
		}
		next.Options = *r.Options
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	if err := chat.ValidateContextReplacement(original.Messages, next.Messages, original.Discovery != nil); err != nil {
		return nil, err
	}
	return &next, nil
}
