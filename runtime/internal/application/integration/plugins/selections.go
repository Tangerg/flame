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
	ApplyExternalSelection(context.Context, func(context.Context) (bool, error)) error
}

type Role struct {
	Role       string
	Version    string
	Selected   plugin.ContributionSource
	Candidates []plugin.ContributionSource
}

func (b *Bindings) Roles(ctx context.Context, role string) ([]Role, error) {
	catalog, err := b.catalog(ctx)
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
	for role, choice := range c.selections {
		rows[role] = Role{Role: role, Selected: choice.ContributionSource}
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
		row.Version = c.bindingVersion(name, c.selections[name].Revision, row.Candidates)
		rows[name] = row
	}
	return rows, nil
}

func (b *Bindings) Choose(ctx context.Context, role, version string, selected plugin.ContributionSource, reply operation.Reply[Role]) error {
	var changes catalogChanges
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
			if current.Selected == selected && catalog.selections[role].Revision != "" {
				return current, nil
			}
			record := plugin.SelectionRecord{Role: role, Revision: operation.Identity(tx), ContributionSource: selected}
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
			changes.add(invalidation.Bindings)
			changed = current.Selected != selected
			if changed {
				changes.add(b.selectionResources(role)...)
			}
			current.Selected = selected
			current.Version = catalog.bindingVersion(role, record.Revision, current.Candidates)
			return current, nil
		})
		return changed, err
	}
	var err error
	if role == mcpconnector.Reference {
		err = b.connector.ApplyExternalSelection(ctx, commit)
	} else {
		_, err = commit(ctx)
	}
	if err == nil {
		changes.publish(b.publish)
	}
	return err
}
