package plugins

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type PointBinding struct {
	Source plugin.ContributionSource
	Value  framevalue.JSON
}

func pointKey(source plugin.ContributionSource) string {
	return source.Installation.String() + "/" + source.Contribution.String()
}

const pointSelectionRule = "flame-point/1"

func (b *Bindings) ResolvePoint(ctx context.Context, owner plugin.Dependency, id plugin.ContributionID, target plugincontract.PointContext, order []plugin.ContributionSource) ([]PointBinding, error) {
	snapshots, err := b.installations.List(ctx)
	if err != nil {
		return nil, err
	}
	contract, err := declaredPoint(snapshots, owner, id)
	if err != nil {
		return nil, err
	}
	if target.Target.Scope != contract.Definition().Scope || target.Target.Scope == extension.ScopeCall || target.Target.Scope == extension.ScopeInstallation && target.Target.Reference != owner.InstallationID.String() {
		return nil, ErrTarget
	}
	applicable, err := contract.Applicable(target)
	if err != nil {
		return nil, errors.Join(plugin.ErrInvalid, err)
	}
	if !applicable {
		if len(order) != 0 {
			return nil, plugin.ErrInvalid
		}
		return []PointBinding{}, nil
	}
	providers := pointProviders(snapshots, contract.Identity())
	if err := activatePointProviders(ctx, b.host, providers); err != nil {
		return nil, err
	}
	result, plan, err := capturePointComposition(ctx, b.host, contract, order)
	if err != nil {
		return nil, err
	}
	if err := b.host.Admission().Admit(ctx, func(admitted context.Context) error {
		current, found, err := b.installations.Get(admitted, owner.InstallationID)
		if err != nil {
			return err
		}
		if !found || !current.Installation.Enabled() || current.Installation.Dependency() != owner {
			return plugin.ErrStale
		}
		_, err = b.host.ValidatePlanUnder(admitted, plan)
		return err
	}); err != nil {
		return nil, FrameworkError(err)
	}
	return result, nil
}

func declaredPoint(snapshots []plugin.Snapshot, owner plugin.Dependency, id plugin.ContributionID) (*plugincontract.Point, error) {
	for _, snapshot := range snapshots {
		if snapshot.Installation.Dependency() != owner || !snapshot.Installation.Enabled() {
			continue
		}
		for _, point := range snapshot.Selected.Declaration().Points {
			if point.ID == id {
				return plugincontract.ParsePoint(point.Contract.Bytes())
			}
		}
		return nil, plugin.ErrInvalid
	}
	return nil, plugin.ErrStale
}

func capturePointComposition(ctx context.Context, host framehost.Host, contract *plugincontract.Point, order []plugin.ContributionSource) ([]PointBinding, framehost.BindingPlan, error) {
	point, _, err := dataPointDeclarations(contract)
	if err != nil {
		return nil, framehost.BindingPlan{}, err
	}
	snapshot, err := host.Snapshot(ctx, "", point.Ref())
	if err != nil {
		return nil, framehost.BindingPlan{}, FrameworkError(err)
	}
	candidates, err := framehost.Candidates(snapshot, point)
	if err != nil {
		return nil, framehost.BindingPlan{}, FrameworkError(err)
	}
	bound, err := bindPointCandidates(contract, candidates)
	if err != nil {
		return nil, framehost.BindingPlan{}, err
	}
	keys, err := bound.orderKeys(order)
	if err != nil {
		return nil, framehost.BindingPlan{}, err
	}
	composed, err := contract.Resolve(bound.values, keys)
	if err != nil {
		return nil, framehost.BindingPlan{}, errors.Join(plugin.ErrInvalid, err)
	}
	result := make([]PointBinding, 0, len(composed))
	selected := make([]framehost.Candidate[framevalue.JSON, framevalue.JSON], 0, len(composed))
	for _, value := range composed {
		candidate := bound.byKey[value.Key]
		result = append(result, candidate.binding)
		selected = append(selected, candidate.candidate)
	}
	selection, err := framehost.Select(snapshot, point, pointSelectionRule, selected...)
	if err != nil {
		return nil, framehost.BindingPlan{}, FrameworkError(err)
	}
	plan, err := framehost.Capture(snapshot, selection.Ref())
	if err != nil {
		return nil, framehost.BindingPlan{}, FrameworkError(err)
	}
	return result, plan, nil
}

func pointProviders(snapshots []plugin.Snapshot, contract framevalue.JSON) []frame.UnitRef {
	var providers []frame.UnitRef
	for _, s := range snapshots {
		if !s.Installation.Enabled() {
			continue
		}
		if slices.ContainsFunc(s.Selected.Declaration().PointValues, func(v plugin.PointValue) bool { return v.Contract == contract }) {
			providers = append(providers, frame.UnitRef{InstallationID: s.Installation.ID().Host(), Release: s.Selected.Digest(), UnitID: PointValuesUnit})
		}
	}
	return providers
}

type boundPointCandidate struct {
	binding   PointBinding
	candidate framehost.Candidate[framevalue.JSON, framevalue.JSON]
}

type boundPointCandidates struct {
	byKey  map[string]boundPointCandidate
	values []plugincontract.PointValue
}

func bindPointCandidates(contract *plugincontract.Point, candidates []framehost.Candidate[framevalue.JSON, framevalue.JSON]) (boundPointCandidates, error) {
	bound := boundPointCandidates{byKey: make(map[string]boundPointCandidate, len(candidates)), values: make([]plugincontract.PointValue, 0, len(candidates))}
	for _, candidate := range candidates {
		binding, err := readPointBinding(contract, candidate)
		if err != nil {
			return boundPointCandidates{}, err
		}
		key := pointKey(binding.Source)
		if _, exists := bound.byKey[key]; exists {
			return boundPointCandidates{}, plugin.ErrInvalid
		}
		bound.byKey[key] = boundPointCandidate{binding: binding, candidate: candidate}
		bound.values = append(bound.values, plugincontract.PointValue{Key: key, Data: binding.Value})
	}
	return bound, nil
}

func (b boundPointCandidates) orderKeys(order []plugin.ContributionSource) ([]string, error) {
	if order == nil {
		return nil, nil
	}
	keys := make([]string, len(order))
	for index, source := range order {
		key := pointKey(source)
		if candidate, found := b.byKey[key]; !found || source != candidate.binding.Source {
			return nil, plugin.ErrStale
		}
		keys[index] = key
	}
	return keys, nil
}

func activatePointProviders(ctx context.Context, host framehost.Host, providers []frame.UnitRef) error {
	for _, provider := range providers {
		if err := host.WaitUnitDrain(ctx, "", provider.InstallationID, provider.UnitID); err != nil {
			return FrameworkError(err)
		}
	}
	plan, err := host.Plan(ctx, framehost.PlanRequest{UnitRoots: providers})
	if err == nil {
		_, err = host.Activate(ctx, plan)
	}
	return FrameworkError(err)
}

func readPointBinding(contract *plugincontract.Point, candidate framehost.Candidate[framevalue.JSON, framevalue.JSON]) (PointBinding, error) {
	source := candidate.Source()
	installation, err := identity.ParseHostInstallation(source.InstallationID)
	if err != nil {
		return PointBinding{}, err
	}
	contribution, err := plugin.ParseContributionID(source.Export)
	if err != nil {
		return PointBinding{}, err
	}
	if err := source.Release.Validate(); err != nil {
		return PointBinding{}, err
	}
	return PointBinding{
		Source: plugin.ContributionSource{Installation: installation, Release: source.Release, Contribution: contribution, Contract: contract.Definition().Reference, ContractDigest: contract.Identity().Digest()},
		Value:  candidate.Metadata,
	}, nil
}
