package plugin

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/model"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/core/chat"
)

type ModelSelection struct {
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoningEffort,omitzero"`
}

func (s ModelSelection) Validate() error {
	selection, err := model.NewWithReasoningEffort(s.Provider, s.Model, s.ReasoningEffort)
	if err != nil {
		return err
	}
	return selection.ValidateExact()
}

type ModelSelectionRequest struct {
	Context  model.SelectionContext `json:"context"`
	Proposed ModelSelection         `json:"proposed"`
	Request  *chat.Request          `json:"request,omitzero"`
}

func (r ModelSelectionRequest) Validate() error {
	if err := r.Context.Validate(); err != nil {
		return err
	}
	if err := r.Proposed.Validate(); err != nil {
		return err
	}
	if r.Request != nil {
		return r.Request.Validate()
	}
	return nil
}

var modelSelectionMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ModelSelectionRequest, ModelSelection], frame.MethodConfig{Name: "flame.model-selection/select.v2", Kind: frame.Query, Target: extension.ScopeCall, Description: "Select the exact model using the actual calling use and captured limits before provider construction, request-capacity admission and metering."})

func ModelSelectionMethod() (frame.TypedMethod[ModelSelectionRequest, ModelSelection], error) {
	return modelSelectionMethod()
}

var modelSelectionContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: "flame.model-selection.v2", Composition: plugincontract.Selection, Scope: extension.ScopeCall}, modelSelectionMethod)

func ModelSelectionContract() (*plugincontract.Capability, error) { return modelSelectionContract() }
