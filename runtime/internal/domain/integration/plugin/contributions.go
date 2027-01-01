package plugin

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

type ContributionID string

func ParseContributionID(value string) (ContributionID, error) {
	id := ContributionID(value)
	return id, id.Validate()
}

func (id ContributionID) String() string { return string(id) }

func (id ContributionID) Validate() error {
	if !identity.ValidDeclarationID(string(id)) {
		return fmt.Errorf("%w: contribution identity", ErrInvalid)
	}
	return nil
}

// Contribution is one implementation of a contract. Contracts are the same if
// their identities are.
type Contribution struct {
	ID       ContributionID             `json:"id"`
	Contract *plugincontract.Capability `json:"contract"`
	// An admitted model adapter names its providers in sorted order.
	ModelProviders []string      `json:"modelProviders,omitzero"`
	Background     bool          `json:"background,omitzero"`
	Requires       []Requirement `json:"requires,omitzero"`
}

type Requirement struct {
	ID       ContributionID             `json:"id"`
	Contract *plugincontract.Capability `json:"contract"`
	Optional bool                       `json:"optional,omitzero"`
}

func (c Contribution) clone() Contribution {
	c.ModelProviders = slices.Clone(c.ModelProviders)
	c.Requires = slices.Clone(c.Requires)
	return c
}

func (c Contribution) name() string { return c.ID.String() }

func (d *Declaration) admitContribution(c *Contribution) error {
	if err := validateDeclarationID(c.name()); err != nil {
		return err
	}
	if c.Contract == nil {
		return errors.New("it has no contract")
	}
	if d.Backend == nil {
		return errors.New("the plugin has no backend that serves it")
	}
	if err := c.admitModelProviders(); err != nil {
		return err
	}
	if err := admitEach("requirement", c.Requires, Requirement.name, (*Requirement).admit); err != nil {
		return err
	}
	if !c.Background {
		return nil
	}
	if d.Backend.OnDemand {
		return errors.New("an on-demand backend does no background work")
	}
	for _, other := range d.Contributions {
		if other.Background && other.ID != c.ID {
			return fmt.Errorf("the background work is already %q", other.ID)
		}
	}
	return nil
}

func (r Requirement) name() string { return r.ID.String() }

func (r *Requirement) admit() error {
	if r.Contract == nil {
		return errors.New("it has no contract")
	}
	return validateDeclarationID(r.name())
}

func (r Requirement) same(other Requirement) bool {
	return r.ID == other.ID && r.Optional == other.Optional && r.Contract.Identity() == other.Contract.Identity()
}

func (r Release) Contribution(id ContributionID) (Contribution, bool) {
	contribution, found := r.declaration.contribution(id)
	return contribution.clone(), found
}

func (c *Contribution) admitModelProviders() error {
	config := c.Contract.Config()
	if _, reserved := extension.ProviderFromRole(config.Reference); reserved {
		return fmt.Errorf("the contract %s is a role of a model adapter", config.Reference)
	}
	if config.Reference != extension.ModelProviderContract {
		if len(c.ModelProviders) != 0 {
			return errors.New("only a model adapter names model providers")
		}
		return nil
	}
	if config.Composition != plugincontract.Selection || len(c.ModelProviders) == 0 {
		return errors.New("a model adapter is a selection and names the providers that it serves")
	}
	slices.Sort(c.ModelProviders)
	for i, id := range c.ModelProviders {
		if err := flamemodel.ValidateProviderIdentity(id); err != nil {
			return err
		}
		if i > 0 && c.ModelProviders[i-1] == id {
			return fmt.Errorf("the model provider %q is named twice", id)
		}
	}
	return nil
}

// SelectionRoles are the roles that a person can choose the contribution for.
func (c Contribution) SelectionRoles() []string {
	config := c.Contract.Config()
	if config.Composition != plugincontract.Selection {
		return nil
	}
	if len(c.ModelProviders) == 0 {
		return []string{config.Reference}
	}
	roles := make([]string, 0, len(c.ModelProviders))
	for _, provider := range c.ModelProviders {
		roles = append(roles, extension.ModelProviderRole(provider))
	}
	return roles
}

func (c Contribution) OffersRole(role string) bool {
	if len(c.ModelProviders) == 0 {
		return slices.Contains(c.SelectionRoles(), role)
	}
	id, ok := extension.ProviderFromRole(role)
	if !ok {
		return false
	}
	_, found := slices.BinarySearch(c.ModelProviders, id)
	return found
}
