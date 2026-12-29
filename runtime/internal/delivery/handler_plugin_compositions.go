package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func parseContributionSource(in protocol.Source) (plugin.ContributionSource, error) {
	installation, release, err := parseInstallationRelease(in.InstallationID, in.Release)
	if err != nil {
		return plugin.ContributionSource{}, err
	}
	contribution, err := plugin.ParseContributionID(in.ContributionID)
	if err != nil {
		return plugin.ContributionSource{}, protocol.InvalidParameters(err)
	}
	digest, err := framevalue.ParseDigest(in.ContractDigest)
	if err != nil {
		return plugin.ContributionSource{}, protocol.InvalidParameters(err)
	}
	return plugin.ContributionSource{Installation: installation, Release: release, Contribution: contribution, Contract: in.Contract, ContractDigest: digest}, nil
}

func parseChoice(in protocol.BindingChoice) (plugin.BindingChoice, error) {
	installation, installationErr := identity.ParseInstallation(in.InstallationID)
	contribution, contributionErr := plugin.ParseContributionID(in.ContributionID)
	digest, digestErr := framevalue.ParseDigest(in.ContractDigest)
	if err := errors.Join(installationErr, contributionErr, digestErr); err != nil {
		return plugin.BindingChoice{}, protocol.InvalidParameters(err)
	}
	return plugin.BindingChoice{Installation: installation, Contribution: contribution, ContractDigest: digest}, nil
}

func (h *handler) ResolveBindings(ctx context.Context, in protocol.ResolveBindingsRequest) (*protocol.Resolved, error) {
	var result protocol.Resolved
	switch in.Kind {
	case protocol.BindingComposition:
		if in.Contract == nil || in.Owner != nil {
			return nil, protocol.InvalidParameters(plugin.ErrInvalid)
		}
		sources, ready, err := h.PluginBindings.ResolveComposition(ctx, *in.Contract)
		if err != nil {
			return nil, wireBindingError(err, protocol.ErrContractInvalid)
		}
		result.Ready = ready
		if ready {
			result.Bindings = presentAll(sources, presentBindingSource)
		}
	case protocol.BindingRequirements:
		if in.Owner == nil || in.Contract != nil {
			return nil, protocol.InvalidParameters(plugin.ErrInvalid)
		}
		owner, err := parseContributionSource(*in.Owner)
		if err != nil {
			return nil, err
		}
		resolved, err := h.PluginBindings.ResolveRequirements(ctx, owner)
		if err != nil {
			return nil, wireBindingError(err, protocol.ErrContractInvalid)
		}
		result.Ready = resolved.Ready
		for _, slot := range resolved.Slots {
			state := protocol.DependencySatisfied
			if len(slot.Sources) == 0 {
				state = protocol.DependencyMissing
				if slot.Optional {
					state = protocol.DependencyOptionalEmpty
				}
			}
			result.Requirements = append(result.Requirements, protocol.Dependency{ID: slot.ID.String(), State: state, Bindings: presentAll(slot.Sources, presentBindingSource)})
		}
	default:
		return nil, protocol.InvalidParameters(plugin.ErrInvalid)
	}
	version, err := bindingVersion(in, result)
	if err != nil {
		return nil, err
	}
	result.Version = version
	return &result, nil
}

func bindingVersion(request, result any) (string, error) {
	hash := framevalue.NewDigester()
	if err := json.MarshalWrite(hash, []any{request, result}, json.Deterministic(true)); err != nil {
		return "", err
	}
	return hash.Digest().String(), nil
}

func wireBindingError(err, invalid error) error {
	switch {
	case errors.Is(err, plugins.ErrTarget):
		return protocol.ErrTargetInvalid
	case errors.Is(err, plugins.ErrDependencyMissing):
		return missingPlugin(protocol.ErrDependencyMissing, err)
	case errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrUnavailable):
		return protocol.ErrSourceChanged
	case errors.Is(err, plugin.ErrInvalid):
		return invalid
	}
	return err
}

func parseBindingSources(input []protocol.Source) ([]plugin.ContributionSource, error) {
	if input == nil {
		return nil, nil
	}
	sources := make([]plugin.ContributionSource, len(input))
	for i, source := range input {
		value, err := parseContributionSource(source)
		if err != nil {
			return nil, err
		}
		sources[i] = value
	}
	return sources, nil
}
func presentBindingSource(source plugin.ContributionSource) protocol.Source {
	return protocol.Source{InstallationID: source.Installation.String(), Release: source.Release.String(), ContributionID: source.Contribution.String(), Contract: source.Contract, ContractDigest: source.ContractDigest.String()}
}

func presentChoice(choice plugin.BindingChoice) protocol.BindingChoice {
	return protocol.BindingChoice{InstallationID: choice.Installation.String(), ContributionID: choice.Contribution.String(), ContractDigest: choice.ContractDigest.String()}
}

func presentResolved(binding plugins.Resolution) *protocol.Source {
	if binding.Availability != plugin.Available {
		return nil
	}
	return new(presentBindingSource(binding.Resolved))
}

func presentRole(value plugins.Role) protocol.Role {
	row := protocol.Role{
		Role: value.Role, Version: value.Version, Candidates: presentAll(value.Candidates, presentBindingSource),
		Resolved: presentResolved(value.Binding), Availability: protocol.BindingAvailability(value.Binding.Availability),
	}
	if value.Binding.Availability != plugin.Unselected {
		row.Choice = new(presentChoice(value.Binding.Choice))
	}
	return row
}

func (h *handler) ListRoles(ctx context.Context, in protocol.ListRolesRequest) (*protocol.Page[protocol.Role], error) {
	rows, err := h.PluginBindings.Roles(ctx, in.Role)
	if err != nil {
		return nil, err
	}
	return catalogPage(ctx, h, presentAll(rows, presentRole), BindingsRoles, in.PageQuery, in.Role, func(v protocol.Role) string { return v.Role })
}
func (h *handler) commitRole(ctx context.Context, in protocol.ChooseRoleRequest, o atomicOutcome) error {
	var selected plugin.ContributionSource
	if in.Selected != nil {
		source, err := parseContributionSource(*in.Selected)
		if err != nil {
			return err
		}
		selected = source
	}
	reply := atomicReply(o.complete, func(row plugins.Role) ([]byte, error) { return encodeAtomicResult(o.method, new(presentRole(row))) })
	err := h.PluginBindings.Choose(ctx, in.Role, in.Version, selected, reply)
	return wireBindingError(err, protocol.ErrRoleInvalid)
}

func presentComposition(row plugins.Composition) protocol.Composition {
	return protocol.Composition{Contract: row.Contract, Version: row.Version, Members: presentAll(row.Members, func(binding plugins.Resolution) protocol.CompositionMember {
		return protocol.CompositionMember{Choice: presentChoice(binding.Choice), Resolved: presentResolved(binding), Availability: protocol.BindingAvailability(binding.Availability)}
	}), Candidates: presentAll(row.Candidates, presentBindingSource)}
}

func (h *handler) ListCompositions(ctx context.Context, in protocol.ListCompositionsRequest) (*protocol.Page[protocol.Composition], error) {
	rows, err := h.PluginBindings.ListCompositions(ctx, in.Contract)
	if err != nil {
		return nil, err
	}
	return catalogPage(ctx, h, presentAll(rows, presentComposition), BindingsCompositions, in.PageQuery, in.Contract, func(v protocol.Composition) string { return v.Contract })
}
func (h *handler) commitComposition(ctx context.Context, in protocol.ComposeRequest, o atomicOutcome) error {
	members, err := parseBindingSources(in.Members)
	if err != nil {
		return err
	}
	reply := atomicReply(o.complete, func(row plugins.Composition) ([]byte, error) {
		return encodeAtomicResult(o.method, new(presentComposition(row)))
	})
	err = h.PluginBindings.Compose(ctx, in.Contract, in.Version, members, reply)
	return wireBindingError(err, protocol.ErrCompositionInvalid)
}

func (h *handler) ResolvePluginPoint(ctx context.Context, in protocol.ResolvePluginPointRequest) (*protocol.PointResult, error) {
	installation, release, err := parseInstallationRelease(in.Owner.InstallationID, in.Owner.Release)
	if err != nil {
		return nil, err
	}
	if actor, ok := operation.ActorFrom(ctx); ok && (actor.InstallationID() != installation || actor.Release() != release) {
		return nil, protocol.ErrAudienceForbidden
	}
	if component, ok := operation.ComponentFrom(ctx); ok && (component.Installation != installation || component.Digest != release) {
		return nil, protocol.ErrAudienceForbidden
	}
	id, err := plugin.ParseContributionID(in.PointID)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	if err := h.authorizePluginTarget(ctx, in.Target); err != nil {
		return nil, err
	}
	order, err := parseBindingSources(in.Order)
	if err != nil {
		return nil, err
	}
	values, err := h.PluginBindings.ResolvePoint(ctx, plugin.Dependency{InstallationID: installation, Digest: release}, id, plugincontract.PointContext{Target: in.Target, Attributes: in.Attributes}, order)
	if err != nil {
		return nil, wireBindingError(err, protocol.ErrContractInvalid)
	}
	matches := presentAll(values, func(value plugins.PointBinding) protocol.PluginPointValue {
		return presentPointValue(value.Source, value.Value)
	})
	version, err := bindingVersion(in, matches)
	if err != nil {
		return nil, err
	}
	return &protocol.PointResult{Version: version, Matches: matches}, nil
}
