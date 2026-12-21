package plugins

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ContributionBinding struct {
	server         mcpserver.ID
	ContributionID plugin.ContributionID
	Digest         framevalue.Digest
	Contract       framevalue.JSON
	Activation     plugin.Activation
}

func BindContribution(snapshot plugin.Snapshot, declaration plugin.Contribution) (ContributionBinding, error) {
	server, err := snapshot.Installation.ServerID(declaration.Server)
	if err != nil {
		return ContributionBinding{}, err
	}
	return NewContributionBinding(server, snapshot.Selected.Digest(), declaration.ID, declaration.Contract)
}

func NewContributionBinding(server mcpserver.ID, release framevalue.Digest, id plugin.ContributionID, contract framevalue.JSON) (ContributionBinding, error) {
	if _, installed := server.Origin().Installation(); !installed {
		return ContributionBinding{}, fmt.Errorf("%w: contribution requires an installed server", plugin.ErrInvalid)
	}
	return ContributionBinding{server: server, ContributionID: id, Digest: release, Contract: contract}, nil
}

func (b ContributionBinding) ServerID() mcpserver.ID { return b.server }

func (b ContributionBinding) InstallationID() identity.InstallationID {
	id, _ := b.server.Origin().Installation()
	return id
}

func (b ContributionBinding) Dependency() plugin.Dependency {
	return plugin.Dependency{InstallationID: b.InstallationID(), Digest: b.Digest}
}

func (b ContributionBinding) SameContribution(other ContributionBinding) bool {
	b.Activation = plugin.Activation{}
	other.Activation = plugin.Activation{}
	return b == other
}

func SelectedContribution(ctx context.Context, host framehost.Host, store Store, selections SelectionStore, required *plugincontract.Capability) (ContributionBinding, bool, error) {
	if required == nil {
		return ContributionBinding{}, false, plugin.ErrInvalid
	}
	binding, state, err := SelectedContributionForRole(ctx, host, store, selections, required, required.Config().Reference)
	return binding, state == SelectionActive, err
}

type SelectionState uint8

const (
	SelectionAbsent SelectionState = iota
	SelectionInactive
	SelectionActive
)

func SelectedContributionForRole(ctx context.Context, host framehost.Host, store Store, selections SelectionStore, required *plugincontract.Capability, role string) (ContributionBinding, SelectionState, error) {
	if !host.Valid() || required == nil || required.Config().Composition != plugincontract.Selection {
		return ContributionBinding{}, SelectionAbsent, plugin.ErrInvalid
	}
	choice, found, err := selections.Get(ctx, role)
	if err != nil || !found || !choice.Snapshot().Selected() {
		return ContributionBinding{}, SelectionAbsent, err
	}
	binding, available, err := resolveContribution(ctx, host, store, required, choice.Snapshot())
	if !available {
		return binding, SelectionInactive, err
	}
	return binding, SelectionActive, err
}

func CapturedContribution(ctx context.Context, host framehost.Host, store Store, required *plugincontract.Capability, source extension.ContributionSource) (ContributionBinding, bool, error) {
	if err := source.Validate(); err != nil {
		return ContributionBinding{}, false, err
	}
	installation, err := identity.ParseInstallation(source.InstallationID)
	if err != nil {
		return ContributionBinding{}, false, err
	}
	release, err := framevalue.ParseDigest(source.Release)
	if err != nil {
		return ContributionBinding{}, false, err
	}
	record := plugin.SelectionRecord{Role: required.Config().Reference, ContributionSource: plugin.ContributionSource{Installation: installation, Release: release, Contribution: plugin.ContributionID(source.Contribution), Contract: required.Config().Reference, ContractDigest: required.Identity().Digest()}}
	return resolveContribution(ctx, host, store, required, record)
}

func (b ContributionBinding) ContributionSource() extension.ContributionSource {
	return extension.ContributionSource{InstallationID: b.InstallationID().String(), Release: b.Digest.String(), Contribution: b.ContributionID.String()}
}

func resolveContribution(ctx context.Context, host framehost.Host, store Store, required *plugincontract.Capability, record plugin.SelectionRecord) (ContributionBinding, bool, error) {
	snapshot, found, err := store.Get(ctx, record.Installation)
	if err != nil || !found {
		return ContributionBinding{}, false, err
	}
	if record.Release != snapshot.Selected.Digest() || record.Contract != required.Config().Reference || record.ContractDigest != required.Identity().Digest() {
		return ContributionBinding{}, false, plugin.ErrUnavailable
	}
	contribution, declared := snapshot.Selected.Contribution(record.Contribution)
	if !declared || !snapshot.Installation.ServerEnabled(contribution.Server) {
		return ContributionBinding{}, false, nil
	}
	if contribution.Contract != required.Identity() || !slices.Contains(contribution.SelectionRoles(), record.Role) {
		return ContributionBinding{}, false, fmt.Errorf("%w: selected contribution contract differs from the consumer requirement", plugin.ErrUnavailable)
	}
	binding, err := BindContribution(snapshot, contribution)
	if err != nil {
		return ContributionBinding{}, false, err
	}
	if !ReleaseEnabled(host, binding.Dependency()) {
		return ContributionBinding{}, false, plugin.ErrUnavailable
	}
	return binding, true, nil
}
