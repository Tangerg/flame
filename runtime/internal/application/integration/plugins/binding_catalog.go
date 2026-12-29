package plugins

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Resolution struct {
	Choice       plugin.BindingChoice
	Resolved     plugin.ContributionSource
	Availability plugin.Availability
}

func (c requirementCatalog) resolve(choice plugin.BindingChoice, candidates []plugin.ContributionSource) Resolution {
	for _, candidate := range candidates {
		if candidate.Choice() == choice {
			return Resolution{Choice: choice, Resolved: candidate, Availability: plugin.Available}
		}
	}
	_, state := choice.Resolve(c.installations[choice.Installation])
	if state == plugin.Available {
		// Still declared, but no longer offered for this role or composition.
		state = plugin.Incompatible
	}
	return Resolution{Choice: choice, Availability: state}
}

func (c requirementCatalog) eachCandidate(composition plugincontract.Composition, visit func(plugin.ContributionSource, plugin.Contribution, bool)) {
	ids := slices.SortedFunc(maps.Keys(c.installations), func(a, b identity.InstallationID) int { return strings.Compare(a.String(), b.String()) })
	for _, id := range ids {
		s := c.installations[id]
		for _, declaration := range s.Selected.Declaration().Contributions {
			if declaration.Contract.Config().Composition == composition {
				visit(plugin.SourceOf(id, s.Selected, declaration), declaration, s.Installation.Enabled())
			}
		}
	}
}

// A choice retains its revision when its provider disappears. Include the
// candidate set so a stale editor cannot replace a different set of sources.
func (c requirementCatalog) bindingVersion(name, revision string, candidates []plugin.ContributionSource, resolutions ...Resolution) string {
	h := framevalue.NewDigester()
	fmt.Fprintf(h, "%q %q", name, revision)
	for _, source := range candidates {
		fmt.Fprintf(h, " %q %q %q %q", source.Installation.String(), source.Contribution.String(), source.Release.String(), source.ContractDigest.String())
	}
	for _, resolution := range resolutions {
		fmt.Fprintf(h, " %q", resolution.Availability)
	}
	return h.Digest().String()
}

func (c requirementCatalog) invalidCandidate(source plugin.ContributionSource) error {
	snapshot, found := c.installations[source.Installation]
	if !found || snapshot.Selected.Digest() != source.Release {
		return plugin.ErrStale
	}
	return plugin.ErrInvalid
}

func (c requirementCatalog) checkBindings(ref string) error {
	sources := c.compositions[ref].Members()
	if chosen := c.selections[ref]; chosen.Selected() {
		sources = append(sources, chosen.Choice)
	}
	for _, source := range sources {
		snapshot := c.installations[source.Installation]
		_, state := source.Resolve(snapshot)
		if err := state.Require(source.Contribution.String()); err != nil {
			return err
		}
		if _, err := c.graph(snapshot); err != nil {
			return err
		}
	}
	for _, snapshot := range c.installations {
		if !snapshot.Installation.Enabled() {
			continue
		}
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			for _, slot := range declaration.Requires {
				if slot.Contract.Config().Reference == ref {
					if _, err := c.graph(snapshot); err != nil {
						return err
					}
					break
				}
			}
		}
	}
	return nil
}

var ErrDependencyMissing = errors.New("plugins: required dependency has no enabled implementation")

func (b *Bindings) checkActivation(ctx context.Context, id identity.InstallationID) error {
	catalog, err := readRequirementCatalog(ctx, b.installations, b.selections, b.store)
	if err != nil {
		return err
	}
	return catalog.checkActivation(id)
}

func (c requirementCatalog) checkActivation(id identity.InstallationID) error {
	snapshot, found := c.installations[id]
	if !found {
		return plugin.ErrStale
	}
	if _, serves := snapshot.Selected.Backend(); !serves || !snapshot.Installation.Enabled() {
		return nil
	}
	_, err := c.graph(snapshot)
	if errors.Is(err, plugin.ErrUnavailable) {
		return errors.Join(ErrDependencyMissing, err)
	}
	return err
}

// Disabled installations do not appear in candidate lists. Reconstruct
// only the dependency edges that still name the release being removed.
func (b *Bindings) checkRemoval(ctx context.Context, removed plugin.Snapshot) error {
	catalog, err := readRequirementCatalog(ctx, b.installations, b.selections, b.store)
	if err != nil {
		return err
	}
	for _, snapshot := range catalog.installations {
		if !snapshot.Installation.Enabled() {
			continue
		}
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			for _, slot := range declaration.Requires {
				needed, err := catalog.needs(slot, removed)
				if err != nil {
					return err
				}
				if needed {
					return plugin.ErrDependencyInUse
				}
			}
		}
	}
	return nil
}

func (c requirementCatalog) needs(slot plugin.Requirement, removed plugin.Snapshot) (bool, error) {
	if slot.Optional {
		return false, nil
	}
	required := slot.Contract.Config()
	for _, provider := range removed.Selected.Declaration().Contributions {
		if provider.Contract.Identity() != slot.Contract.Identity() {
			continue
		}
		switch required.Composition {
		case plugincontract.Selection:
			if c.selections[required.Reference].Matches(removed, provider) {
				return true, nil
			}
		case plugincontract.Decoration:
			for _, member := range c.compositions[required.Reference].Members() {
				if member.Matches(removed, provider) {
					return true, nil
				}
			}
		case plugincontract.Collection:
			others, err := c.candidates(slot)
			if err != nil {
				return false, err
			}
			if len(others) == 0 {
				return true, nil
			}
		}
	}
	return false, nil
}
