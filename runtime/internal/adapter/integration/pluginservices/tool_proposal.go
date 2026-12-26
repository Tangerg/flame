package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
)

func (o *CallComposition) ResolveToolProposals(ctx context.Context) ([]plugin.ContributionSource, error) {
	contract, err := pluginsdk.ToolProposalContract()
	if err != nil {
		return nil, err
	}
	return plugins.ResolveComposition(ctx, o.calls.installations, o.calls.compositions, contract)
}

func (o *CallComposition) PrepareToolProposal(ctx context.Context, sources []plugin.ContributionSource, proposal chat.ToolCall) (chat.ToolCall, error) {
	if err := proposal.Validate(); err != nil {
		return chat.ToolCall{}, err
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return chat.ToolCall{}, errInvocationRequired
	}
	if invocation.ID != proposal.ID || invocation.Target.Scope != extension.ScopeCall || invocation.Target.Reference != proposal.ID {
		return chat.ToolCall{}, errors.New("tool proposal: calling owner differs from the captured proposal")
	}
	method, err := pluginsdk.ToolProposalMethod()
	if err != nil {
		return chat.ToolCall{}, err
	}
	current := proposal
	for _, source := range sources {
		result, err := callContribution(ctx, o.calls.backends, source, method, current)
		if err != nil {
			return chat.ToolCall{}, err
		}
		if err := pluginsdk.ValidateToolProposal(current, result); err != nil {
			return chat.ToolCall{}, err
		}
		current = result
	}
	return current, nil
}
