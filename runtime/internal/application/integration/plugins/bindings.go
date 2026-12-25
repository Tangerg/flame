package plugins

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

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

func (b ContributionBinding) Choice() plugin.BindingChoice {
	return plugin.BindingChoice{Installation: b.InstallationID(), Contribution: b.ContributionID, ContractDigest: b.Contract.Digest()}
}

func (b ContributionBinding) Dependency() plugin.Dependency {
	return plugin.Dependency{InstallationID: b.InstallationID(), Digest: b.Digest}
}

func (b ContributionBinding) Source(contract *plugincontract.Capability) plugin.ContributionSource {
	return plugin.ContributionSource{
		Installation: b.InstallationID(), Release: b.Digest, Contribution: b.ContributionID,
		Contract: contract.Config().Reference, ContractDigest: b.Contract.Digest(),
	}
}

// EnabledContributions lists every contribution of a contract whose backend is
// enabled now, in an order that only the installed set decides. The provider a
// role chooses is one of them.
func EnabledContributions(ctx context.Context, store Store, required *plugincontract.Capability) ([]ContributionBinding, error) {
	if required == nil {
		return nil, plugin.ErrInvalid
	}
	installed, err := store.List(ctx)
	if err != nil {
		return nil, err
	}
	return enabledContributions(slices.Values(installed), required, nil)
}

// enabledContributions keeps the contributions that chosen admits. Without it
// every enabled implementation of the contract counts.
func enabledContributions(installed iter.Seq[plugin.Snapshot], contract *plugincontract.Capability, chosen func(plugin.Snapshot, plugin.Contribution) bool) ([]ContributionBinding, error) {
	var bindings []ContributionBinding
	for snapshot := range installed {
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			if declaration.Contract != contract.Identity() || !snapshot.Installation.ServerEnabled(declaration.Server) ||
				chosen != nil && !chosen(snapshot, declaration) {
				continue
			}
			binding, err := BindContribution(snapshot, declaration)
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, binding)
		}
	}
	slices.SortFunc(bindings, func(a, b ContributionBinding) int {
		return cmp.Or(
			strings.Compare(a.InstallationID().String(), b.InstallationID().String()),
			strings.Compare(a.ContributionID.String(), b.ContributionID.String()),
		)
	})
	return bindings, nil
}

// RoleResolution carries a Binding only while it is Available. Distributed
// reports that the distribution supplied the selected release.
type RoleResolution struct {
	Binding      ContributionBinding
	Availability plugin.Availability
	Distributed  bool
	// name is what an error calls the plugin or its absence.
	name string
}

// Required is the Binding for work that cannot go on without the role.
func (r RoleResolution) Required() (ContributionBinding, error) {
	return r.Binding, r.Availability.Require(r.name)
}

func ResolveRole(ctx context.Context, host framehost.Host, store Store, selections SelectionStore, required *plugincontract.Capability, role string) (RoleResolution, error) {
	if !host.Valid() || required == nil || required.Config().Composition != plugincontract.Selection {
		return RoleResolution{}, plugin.ErrInvalid
	}
	resolved := RoleResolution{Availability: plugin.Unselected, name: role}
	err := store.ReadSnapshot(ctx, func(tx context.Context) error {
		selection, found, err := selections.Get(tx, role)
		if err != nil || !found || !selection.Snapshot().Selected() {
			return err
		}
		resolved, err = resolveSelection(tx, store, required, selection.Snapshot())
		return err
	})
	if err != nil {
		return RoleResolution{}, err
	}
	return resolved.admitted(host)
}

// ResolveChoice finds the release that now serves a recorded choice. The role
// may name another provider by then. It never stands in for the recorded one.
func ResolveChoice(ctx context.Context, host framehost.Host, store Store, required *plugincontract.Capability, choice plugin.BindingChoice) (RoleResolution, error) {
	if !host.Valid() || required == nil || required.Config().Composition != plugincontract.Selection {
		return RoleResolution{}, plugin.ErrInvalid
	}
	if err := choice.Validate(); err != nil {
		return RoleResolution{}, err
	}
	resolved, err := resolveSelection(ctx, store, required, plugin.SelectionRecord{Role: required.Config().Reference, Choice: choice})
	if err != nil {
		return RoleResolution{}, err
	}
	return resolved.admitted(host)
}

func resolveSelection(ctx context.Context, store Store, required *plugincontract.Capability, record plugin.SelectionRecord) (RoleResolution, error) {
	snapshot, _, err := store.Get(ctx, record.Choice.Installation)
	if err != nil {
		return RoleResolution{}, err
	}
	declaration, state := record.Resolve(snapshot)
	if state == plugin.Available && declaration.Contract != required.Identity() {
		state = plugin.Incompatible
	}
	resolved := RoleResolution{Availability: state, name: record.Choice.Contribution.String()}
	if state == plugin.Missing {
		return resolved, nil
	}
	resolved.name = snapshot.Selected.Label().Title
	switch state {
	case plugin.Incompatible:
		return RoleResolution{}, state.Require(resolved.name)
	case plugin.Available:
		resolved.Distributed = snapshot.Installation.DistributionEntry() != ""
		resolved.Binding, err = BindContribution(snapshot, declaration)
	}
	return resolved, err
}

func (r RoleResolution) admitted(host framehost.Host) (RoleResolution, error) {
	if r.Availability == plugin.Available && !ReleaseEnabled(host, r.Binding.Dependency()) {
		return RoleResolution{}, plugin.NotRunning(r.name, errNotAdmitted)
	}
	return r, nil
}

var errNotAdmitted = errors.New("the framework does not run its selected release")

// CapturedContribution finds the contribution that a call was given. It never
// consults the current role choice, and fails with ErrStale once that release
// does not serve the role any more.
func CapturedContribution(ctx context.Context, host framehost.Host, store Store, required *plugincontract.Capability, source extension.ContributionSource) (ContributionBinding, error) {
	if !host.Valid() || required == nil {
		return ContributionBinding{}, plugin.ErrInvalid
	}
	if err := source.Validate(); err != nil {
		return ContributionBinding{}, err
	}
	installation, err := identity.ParseInstallation(source.InstallationID)
	if err != nil {
		return ContributionBinding{}, err
	}
	release, err := framevalue.ParseDigest(source.Release)
	if err != nil {
		return ContributionBinding{}, err
	}
	snapshot, _, err := store.Get(ctx, installation)
	if err != nil {
		return ContributionBinding{}, err
	}
	exact := plugin.ContributionSource{Installation: installation, Release: release, Contribution: plugin.ContributionID(source.Contribution), Contract: required.Config().Reference, ContractDigest: required.Identity().Digest()}
	declaration, err := exact.Active(snapshot)
	if err == nil && !slices.Contains(declaration.SelectionRoles(), required.Config().Reference) {
		err = plugin.Incompatible.Require(snapshot.Selected.Label().Title)
	}
	if errors.Is(err, plugin.ErrUnavailable) {
		err = fmt.Errorf("%w: %w", plugin.ErrStale, err)
	}
	if err != nil {
		return ContributionBinding{}, err
	}
	binding, err := BindContribution(snapshot, declaration)
	if err != nil {
		return ContributionBinding{}, err
	}
	return binding, requireReleases(host, []plugin.Dependency{binding.Dependency()})
}

func (b ContributionBinding) ContributionSource() extension.ContributionSource {
	return extension.ContributionSource{InstallationID: b.InstallationID().String(), Release: b.Digest.String(), Contribution: b.ContributionID.String()}
}
