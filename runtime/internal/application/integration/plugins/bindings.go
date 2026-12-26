package plugins

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// EnabledContributions lists every contribution of a contract whose plugin is
// enabled now, in an order that only the installed set decides. The provider a
// role chooses is one of them.
func EnabledContributions(ctx context.Context, store Store, required *plugincontract.Capability) ([]plugin.ContributionSource, error) {
	if required == nil {
		return nil, plugin.ErrInvalid
	}
	installed, err := store.List(ctx)
	if err != nil {
		return nil, err
	}
	return enabledContributions(slices.Values(installed), required, nil), nil
}

// enabledContributions keeps the contributions that chosen admits. Without it
// every enabled implementation of the contract counts.
func enabledContributions(installed iter.Seq[plugin.Snapshot], contract *plugincontract.Capability, chosen func(plugin.Snapshot, plugin.Contribution) bool) []plugin.ContributionSource {
	var sources []plugin.ContributionSource
	for snapshot := range installed {
		if !snapshot.Installation.Enabled() {
			continue
		}
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			if declaration.Contract.Identity() == contract.Identity() && (chosen == nil || chosen(snapshot, declaration)) {
				sources = append(sources, plugin.SourceOf(snapshot.Installation.ID(), snapshot.Selected, declaration))
			}
		}
	}
	slices.SortFunc(sources, func(a, b plugin.ContributionSource) int {
		return cmp.Or(
			strings.Compare(a.Installation.String(), b.Installation.String()),
			strings.Compare(a.Contribution.String(), b.Contribution.String()),
		)
	})
	return sources
}

// RoleResolution carries a Source only while it is Available. Distributed
// reports that the distribution supplied the selected release.
type RoleResolution struct {
	Source       plugin.ContributionSource
	Availability plugin.Availability
	Distributed  bool
	// name is what an error calls the plugin or its absence.
	name string
}

// Required is the Source for work that cannot go on without the role.
func (r RoleResolution) Required() (plugin.ContributionSource, error) {
	return r.Source, r.Availability.Require(r.name)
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
	if state == plugin.Available && declaration.Contract.Identity() != required.Identity() {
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
		resolved.Source = plugin.SourceOf(snapshot.Installation.ID(), snapshot.Selected, declaration)
	}
	return resolved, nil
}

func (r RoleResolution) admitted(host framehost.Host) (RoleResolution, error) {
	if r.Availability == plugin.Available && !ReleaseEnabled(host, r.Source.Dependency()) {
		return RoleResolution{}, plugin.NotRunning(r.name, errNotAdmitted)
	}
	return r, nil
}

var errNotAdmitted = errors.New("the framework does not run its selected release")

// CapturedContribution finds the contribution that a call was given. It never
// consults the current role choice, and fails with ErrStale once that release
// does not serve the role any more.
func CapturedContribution(ctx context.Context, host framehost.Host, store Store, required *plugincontract.Capability, source extension.ContributionSource) (plugin.ContributionSource, error) {
	var none plugin.ContributionSource
	if !host.Valid() || required == nil {
		return none, plugin.ErrInvalid
	}
	if err := source.Validate(); err != nil {
		return none, err
	}
	installation, err := identity.ParseInstallation(source.InstallationID)
	if err != nil {
		return none, err
	}
	release, err := framevalue.ParseDigest(source.Release)
	if err != nil {
		return none, err
	}
	snapshot, _, err := store.Get(ctx, installation)
	if err != nil {
		return none, err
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
		return none, err
	}
	return exact, requireReleases(host, []plugin.Dependency{exact.Dependency()})
}
