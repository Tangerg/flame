package delivery

import (
	"context"
	json "encoding/json/v2"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	framevalue "github.com/Tangerg/frame/sdk/go/value"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func parseContributionSource(in protocol.Source) (plugins.ContributionSource, error) {
	installation, release, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return plugins.ContributionSource{}, err
	}
	contribution, err := plugin.ParseContributionID(in.ContributionID)
	if err != nil {
		return plugins.ContributionSource{}, protocol.InvalidParameters(err)
	}
	digest, err := framevalue.ParseDigest(in.ContractDigest)
	if err != nil {
		return plugins.ContributionSource{}, protocol.InvalidParameters(err)
	}
	return plugins.ContributionSource{Installation: installation, Release: release, Contribution: contribution, Contract: in.Contract, ContractDigest: digest}, nil
}

func (s *Handler) ResolveBindings(ctx context.Context, in protocol.ResolveBindingsRequest) (*protocol.Resolved, error) {
	var result protocol.Resolved
	switch in.Kind {
	case protocol.BindingComposition:
		if in.Contract == nil || in.Owner != nil {
			return nil, protocol.InvalidParameters(plugin.ErrInvalid)
		}
		contract, err := plugincontract.ParseCapability([]byte(*in.Contract))
		if err != nil || contract.Config().Composition != plugincontract.Decoration {
			return nil, protocol.NewFailure(protocol.ErrContractInvalid, "expected a decoration contract", err)
		}
		bindings, err := s.pluginBindings.ResolveComposition(ctx, contract)
		if err != nil {
			return nil, wirePluginError(err)
		}
		result.Ready = true
		result.Bindings, err = presentSources(bindings)
		if err != nil {
			return nil, err
		}
	case protocol.BindingRequirements:
		if in.Owner == nil || in.Contract != nil {
			return nil, protocol.InvalidParameters(plugin.ErrInvalid)
		}
		owner, err := parseContributionSource(*in.Owner)
		if err != nil {
			return nil, err
		}
		resolved, err := s.pluginBindings.ResolveRequirements(ctx, owner)
		if err != nil {
			return nil, wirePluginError(err)
		}
		result.Ready = resolved.Ready
		for _, slot := range resolved.Slots {
			bindings, err := presentSources(slot.Bindings)
			if err != nil {
				return nil, err
			}
			state := protocol.DependencySatisfied
			if len(bindings) == 0 {
				state = protocol.DependencyMissing
				if slot.Optional {
					state = protocol.DependencyOptionalEmpty
				}
			}
			result.Requirements = append(result.Requirements, protocol.Dependency{ID: slot.ID.String(), State: state, Bindings: bindings})
		}
	default:
		return nil, protocol.InvalidParameters(plugin.ErrInvalid)
	}
	hash := framevalue.NewDigester()
	if err := json.MarshalWrite(hash, struct {
		Request    protocol.ResolveBindingsRequest
		Resolution protocol.Resolved
	}{in, result}, json.Deterministic(true)); err != nil {
		return nil, err
	}
	result.Version = hash.Digest().String()
	return &result, nil
}

func presentComposition(value plugin.OrderedComposition) *protocol.PluginComposition {
	order := value.Members()
	members := make([]protocol.PluginCompositionMember, len(order))
	for index, member := range order {
		members[index] = protocol.PluginCompositionMember{InstallationID: member.Installation.String(), Contribution: member.Contribution.String()}
	}
	return &protocol.PluginComposition{Contract: value.ContractIdentity().String(), Members: members}
}

func (s *Handler) ListPluginCompositions(ctx context.Context) (*protocol.List[protocol.PluginComposition], error) {
	values, err := s.pluginBindings.ListCompositions(ctx)
	if err != nil {
		return nil, wirePluginError(err)
	}
	rows := make([]protocol.PluginComposition, len(values))
	for index, value := range values {
		rows[index] = *presentComposition(value)
	}
	return protocol.NewList(rows), nil
}

func (s *Handler) SetPluginComposition(ctx context.Context, in protocol.SetPluginCompositionRequest) (*protocol.PluginComposition, error) {
	var value plugin.OrderedComposition
	if err := s.setPluginComposition(ctx, in, operation.DirectReply(&value)); err != nil {
		return nil, err
	}
	return presentComposition(value), nil
}

func (s *Handler) commitPluginComposition(ctx context.Context, in protocol.SetPluginCompositionRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(value plugin.OrderedComposition) ([]byte, error) {
		return encodeAtomicResult(outcome.method, presentComposition(value))
	})
	return outcome.settleRefusal(ctx, s.setPluginComposition(ctx, in, reply))
}

func (s *Handler) setPluginComposition(ctx context.Context, in protocol.SetPluginCompositionRequest, reply operation.Reply[plugin.OrderedComposition]) error {
	members := make([]plugin.CompositionMember, len(in.Members))
	for index, member := range in.Members {
		installation, err := parseInstallationID(member.InstallationID)
		if err != nil {
			return err
		}
		contribution, err := plugin.ParseContributionID(member.Contribution)
		if err != nil {
			return protocol.InvalidParameters(err)
		}
		members[index] = plugin.CompositionMember{Installation: installation, Contribution: contribution}
	}
	value, err := plugin.NewOrderedComposition([]byte(in.Contract), members)
	if err != nil {
		return wirePluginError(err)
	}
	return wirePluginError(s.pluginBindings.SetComposition(ctx, value, reply))
}
