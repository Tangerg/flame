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

func (c requirementCatalog) eachCandidate(composition plugincontract.Composition, visit func(plugin.ContributionSource, plugin.Contribution, bool)) error {
	ids := slices.SortedFunc(maps.Keys(c.installations), func(a, b identity.InstallationID) int { return strings.Compare(a.String(), b.String()) })
	for _, id := range ids {
		s := c.installations[id]
		for _, declaration := range s.Selected.Declaration().Contributions {
			contract, err := plugincontract.ParseCapability(declaration.Contract.Bytes())
			if err != nil {
				return err
			}
			if contract.Config().Composition != composition {
				continue
			}
			visit(plugin.SourceOf(id, s.Selected, declaration, contract), declaration, s.Installation.ServerEnabled(declaration.Server))
		}
	}
	return nil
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
		provider, state := source.Resolve(snapshot)
		if state != plugin.Available {
			return plugin.ErrUnavailable
		}
		if _, err := c.dependencies(snapshot, provider.Server); err != nil {
			return err
		}
	}
	for _, snapshot := range c.installations {
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			if !snapshot.Installation.ServerEnabled(declaration.Server) {
				continue
			}
			for _, slot := range declaration.Requires {
				required, err := plugincontract.ParseCapability(slot.Contract.Bytes())
				if err != nil {
					return err
				}
				if required.Config().Reference == ref {
					if _, err := c.dependencies(snapshot, declaration.Server); err != nil {
						return err
					}
					break
				}
			}
		}
	}
	return nil
}

var ErrDependencyMissing = errors.New("plugin: required dependency has no enabled implementation")

func (b *Bindings) checkActivation(tx context.Context, id identity.InstallationID) error {
	catalog, err := readRequirementCatalog(tx, b.installations, b.selections, b.store)
	if err != nil {
		return err
	}
	return catalog.checkActivation(id)
}

func (catalog requirementCatalog) checkActivation(id identity.InstallationID) error {
	snapshot, found := catalog.installations[id]
	if !found {
		return plugin.ErrStale
	}
	for _, server := range snapshot.Selected.Servers() {
		if !snapshot.Installation.ServerEnabled(server.Name) {
			continue
		}
		if _, err := catalog.dependencies(snapshot, server.Name); err != nil {
			if errors.Is(err, plugin.ErrUnavailable) {
				return errors.Join(ErrDependencyMissing, err)
			}
			return err
		}
	}
	return nil
}

// Disabled installations do not appear in candidate lists. Reconstruct
// only the dependency edges that still name the release being removed.
func (b *Bindings) checkRemoval(tx context.Context, removed plugin.Snapshot) error {
	catalog, err := readRequirementCatalog(tx, b.installations, b.selections, b.store)
	if err != nil {
		return err
	}
	for _, snapshot := range catalog.installations {
		for _, declaration := range snapshot.Selected.Declaration().Contributions {
			if !snapshot.Installation.ServerEnabled(declaration.Server) {
				continue
			}
			for _, slot := range declaration.Requires {
				if slot.Optional {
					continue
				}
				required, err := plugincontract.ParseCapability(slot.Contract.Bytes())
				if err != nil {
					return err
				}
				ref := required.Config().Reference
				for _, provider := range removed.Selected.Declaration().Contributions {
					if provider.Contract != slot.Contract {
						continue
					}
					switch required.Config().Composition {
					case plugincontract.Selection:
						if choice := catalog.selections[ref]; choice.Matches(removed, provider) {
							return plugin.ErrDependencyInUse
						}
					case plugincontract.Decoration:
						for _, member := range catalog.compositions[ref].Members() {
							if member.Matches(removed, provider) {
								return plugin.ErrDependencyInUse
							}
						}
					case plugincontract.Collection:
						others, err := catalog.candidates(slot)
						if err != nil {
							return err
						}
						if len(others) == 0 {
							return plugin.ErrDependencyInUse
						}
					}
				}
			}
		}
	}
	return nil
}
