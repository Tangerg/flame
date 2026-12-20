package plugins

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (b *Bindings) catalog(ctx context.Context) (requirementCatalog, error) {
	var catalog requirementCatalog
	err := b.readSnapshot(ctx, func(tx context.Context) error {
		var err error
		catalog, err = readRequirementCatalog(tx, b.installations, b.selections, b.store)
		return err
	})
	return catalog, err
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
func (c requirementCatalog) bindingVersion(name, revision string, candidates []plugin.ContributionSource) string {
	h := framevalue.NewDigester()
	fmt.Fprintf(h, "%q %q", name, revision)
	for _, source := range candidates {
		fmt.Fprintf(h, " %q %q %q %q", source.Installation.String(), source.Contribution.String(), source.Release.String(), source.ContractDigest.String())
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

func (b *Bindings) bindingsChanged() {
	b.publish.Notify(invalidation.Notice{Resource: invalidation.Plugins}, invalidation.Notice{Resource: invalidation.Models})
}

func (c requirementCatalog) checkBindings(ref string) error {
	sources := c.compositions[ref].Members()
	if chosen := c.selections[ref]; chosen.Selected() {
		sources = append(sources, chosen.ContributionSource)
	}
	for _, source := range sources {
		snapshot := c.installations[source.Installation]
		provider, _, err := source.Match(snapshot.Selected)
		if err != nil {
			return err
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
