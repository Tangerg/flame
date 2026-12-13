package plugin

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/core/chat"
)

var toolProposalMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[chat.ToolCall, chat.ToolCall], frame.MethodConfig{Name: "flame.tool-proposal/transform.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Transform a captured Tool proposal's arguments before final schema admission and approval, preserving its logical identity and Tool name."})

func ToolProposalMethod() (frame.TypedMethod[chat.ToolCall, chat.ToolCall], error) {
	return toolProposalMethod()
}

func ToolProposalContract() (*plugincontract.Capability, error) { return toolProposalContract() }

var toolProposalContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: "flame.tool-proposal.v1", Composition: plugincontract.Decoration, Scope: extension.ScopeCall}, toolProposalMethod)

func ValidateToolProposal(original, transformed chat.ToolCall) error {
	if err := original.Validate(); err != nil {
		return err
	}
	if err := transformed.Validate(); err != nil {
		return err
	}
	if original.ID != transformed.ID || original.Name != transformed.Name {
		return errors.New("tool proposal: transformation cannot replace call identity or Tool name")
	}
	return nil
}
