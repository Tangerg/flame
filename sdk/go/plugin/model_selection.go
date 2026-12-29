package plugin

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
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
	selection, err := flamemodel.NewWithReasoningEffort(s.Provider, s.Model, s.ReasoningEffort)
	if err != nil {
		return err
	}
	return selection.ValidateExact()
}

// ModelSelectionRequest shows a router the request it routes. Its size and its
// output limit are facts of that request, not a separate claim about it.
type ModelSelectionRequest struct {
	Use      flamemodel.Use `json:"use"`
	Proposed ModelSelection `json:"proposed"`
	Request  chat.Request   `json:"request"`
}

func (r ModelSelectionRequest) Validate() error {
	return errors.Join(r.Use.Validate(), r.Proposed.Validate(), r.Request.Validate())
}

var modelSelectionMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ModelSelectionRequest, ModelSelection], frame.MethodConfig{Name: "flame.model-selection/select.v3", Kind: frame.Query, Target: extension.ScopeCall, Description: "Select the exact model for one request from its use, the proposed model and the request itself, before Runtime opens the provider, admits the request and meters it."})

func ModelSelectionMethod() (frame.TypedMethod[ModelSelectionRequest, ModelSelection], error) {
	return modelSelectionMethod()
}

var modelSelectionContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: "flame.model-selection.v3", Composition: plugincontract.Selection, Scope: extension.ScopeCall}, modelSelectionMethod)

func ModelSelectionContract() (*plugincontract.Capability, error) { return modelSelectionContract() }
