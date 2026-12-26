package plugins

import (
	"context"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

type SelectionStore interface {
	Get(context.Context, string) (plugin.ProviderSelection, bool, error)
	List(context.Context) ([]plugin.ProviderSelection, error)
	Save(context.Context, plugin.ProviderSelection) error
}

type connectorSelection interface {
	ApplyConnectorSelection(context.Context, func(context.Context) (bool, error)) error
}

type Role struct {
	Role       string
	Version    string
	Binding    Resolution
	Candidates []plugin.ContributionSource
}

func (b *Bindings) Roles(ctx context.Context, role string) ([]Role, error) {
	catalog, err := readRequirementCatalog(ctx, b.installations, b.selections, b.store)
	if err != nil {
		return nil, err
	}
	rows, err := catalog.roles()
	if err != nil {
		return nil, err
	}
	var result []Role
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		if role == "" || name == role {
			result = append(result, rows[name])
		}
	}
	return result, nil
}

func (c requirementCatalog) roles() (map[string]Role, error) {
	rows := map[string]Role{}
	for role := range c.selections {
		rows[role] = Role{Role: role}
	}
	err := c.eachCandidate(plugincontract.Selection, func(source plugin.ContributionSource, declaration plugin.Contribution, enabled bool) {
		for _, role := range declaration.SelectionRoles() {
			row := rows[role]
			row.Role = role
			if enabled {
				row.Candidates = append(row.Candidates, source)
			}
			rows[role] = row
		}
	})
	if err != nil {
		return nil, err
	}
	for name, row := range rows {
		row.Binding = c.resolve(c.selections[name].Choice, row.Candidates)
		row.Version = c.bindingVersion(name, c.selections[name].Revision, row.Candidates, row.Binding)
		rows[name] = row
	}
	return rows, nil
}

func (b *Bindings) Choose(ctx context.Context, role, version string, selected plugin.ContributionSource, reply operation.Reply[Role]) error {
	var changes catalogChanges
	saved := false
	commit := func(ctx context.Context) (bool, error) {
		changed := false
		err := reply(ctx, func(tx context.Context) (Role, error) {
			catalog, err := readRequirementCatalog(tx, b.installations, b.selections, b.store)
			if err != nil {
				return Role{}, err
			}
			rows, err := catalog.roles()
			if err != nil {
				return Role{}, err
			}
			current, found := rows[role]
			if !found {
				return Role{}, plugin.ErrInvalid
			}
			if version != current.Version {
				return Role{}, plugin.ErrStale
			}
			if selected != (plugin.ContributionSource{}) && !slices.Contains(current.Candidates, selected) {
				return Role{}, catalog.invalidCandidate(selected)
			}
			if current.Binding.Choice == selected.Choice() && catalog.selections[role].Revision != "" {
				return current, nil
			}
			record := plugin.SelectionRecord{Role: role, Revision: operation.Identity(tx), Choice: selected.Choice()}
			choice, err := plugin.NewProviderSelection(record)
			if err != nil {
				return Role{}, err
			}
			catalog.selections[role] = record
			if err := catalog.checkBindings(role); err != nil {
				return Role{}, err
			}
			if err := b.selections.Save(tx, choice); err != nil {
				return Role{}, err
			}
			saved = true
			changes.add(invalidation.Bindings)
			changed = current.Binding.Resolved != selected
			if changed {
				changes.add(b.selectionResources(role)...)
			}
			current.Binding = catalog.resolve(record.Choice, current.Candidates)
			current.Version = catalog.bindingVersion(role, record.Revision, current.Candidates, current.Binding)
			return current, nil
		})
		return changed, err
	}
	var err error
	if role == mcpconnector.Reference {
		err = b.connector.ApplyConnectorSelection(ctx, commit)
	} else {
		_, err = commit(ctx)
	}
	if err == nil && saved {
		b.realizeChoice(ctx)
		changes.publish(b.publish)
	}
	return err
}
