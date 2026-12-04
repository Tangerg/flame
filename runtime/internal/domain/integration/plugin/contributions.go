package plugin

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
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

type Contribution struct {
	ModelProviders []string
	Background     bool
	AfterRun       bool
	ID             ContributionID
	Server         mcpserver.ServerName
	Export         string
	Contract       framevalue.JSON
	Requires       []Requirement
}

type Requirement struct {
	ID       ContributionID
	Contract framevalue.JSON
	Optional bool
}

func (c Contribution) clone() Contribution {
	c.ModelProviders = slices.Clone(c.ModelProviders)
	c.Requires = slices.Clone(c.Requires)
	return c
}

func (b *Builder) AdmitContribution(value Contribution) error {
	value = value.clone()
	if err := value.ID.Validate(); err != nil {
		return err
	}
	if !plugincontract.ValidExportName(value.Export) {
		return refuse(DiagnosticInvalidDeclaration, "invalid contribution export %q", value.Export)
	}
	contract, err := plugincontract.ParseCapability(value.Contract.Bytes())
	if err != nil {
		return refuse(DiagnosticInvalidDeclaration, "invalid contribution contract: %v", err)
	}
	value.Contract = contract.Identity()
	if err := admitModelProviders(value.ModelProviders, contract); err != nil {
		return refuse(DiagnosticInvalidDeclaration, "contribution %q: %v", value.ID, err)
	}
	seen := make(map[ContributionID]bool, len(value.Requires))
	for i, requirement := range value.Requires {
		if err := requirement.ID.Validate(); err != nil {
			return err
		}
		if seen[requirement.ID] {
			return refuse(DiagnosticInvalidDependencies, "duplicate dependency %q", requirement.ID)
		}
		seen[requirement.ID] = true
		required, err := plugincontract.ParseCapability(requirement.Contract.Bytes())
		if err != nil {
			return refuse(DiagnosticInvalidDependencies, "invalid dependency %q contract: %v", requirement.ID, err)
		}
		value.Requires[i].Contract = required.Identity()
	}
	if slices.ContainsFunc(b.declaration.Contributions, func(current Contribution) bool { return current.ID == value.ID }) {
		return refuse(DiagnosticInvalidDeclaration, "duplicate contribution %q", value.ID)
	}
	if slices.ContainsFunc(b.declaration.PointValues, func(current PointValue) bool { return current.ID == value.ID }) {
		return refuse(DiagnosticInvalidDeclaration, "duplicate contribution %q", value.ID)
	}
	if slices.ContainsFunc(b.declaration.Contributions, func(current Contribution) bool {
		return current.Server == value.Server && current.Export == value.Export && current.Contract != value.Contract
	}) {
		return refuse(DiagnosticInvalidDeclaration, "contribution %q conflicts with the same server export", value.ID)
	}
	server, found := b.release().server(value.Server)
	if !found {
		return refuse(DiagnosticInvalidDependencies, "contribution %q requires a declared server", value.ID)
	}
	if server.OnDemand && (value.Background || value.AfterRun) {
		return refuse(DiagnosticInvalidDeclaration, "on-demand server %q contributes automatic work", server.Name)
	}
	if value.Background && slices.ContainsFunc(b.declaration.Contributions, func(current Contribution) bool {
		return current.Background && current.Server == value.Server
	}) {
		return refuse(DiagnosticInvalidDeclaration, "server %q already has a background contribution", server.Name)
	}
	b.declaration.Contributions = append(b.declaration.Contributions, value)
	return nil
}

func (r Release) Contribution(id ContributionID) (Contribution, bool) {
	index := slices.IndexFunc(r.declaration.Contributions, func(value Contribution) bool { return value.ID == id })
	if index < 0 {
		return Contribution{}, false
	}
	return r.declaration.Contributions[index].clone(), true
}

func (r Release) HasImplementation(server mcpserver.ServerName, required *plugincontract.Capability) bool {
	return required != nil && slices.ContainsFunc(r.declaration.Contributions, func(value Contribution) bool {
		return value.Server == server && value.Contract == required.Identity()
	})
}

func admitModelProviders(providers []string, contract *plugincontract.Capability) error {
	descriptor := contract.Descriptor()
	if _, reserved := extension.ProviderFromRole(descriptor.Reference); reserved {
		return fmt.Errorf("model provider selection roles are reserved for the model adapter contract")
	}
	if descriptor.Reference != extension.ModelProviderContract {
		if len(providers) != 0 {
			return fmt.Errorf("model provider scopes require the model adapter contract")
		}
		return nil
	}
	if descriptor.Composition != plugincontract.Selection || len(providers) == 0 {
		return fmt.Errorf("model adapter requires explicit provider scopes")
	}
	slices.Sort(providers)
	for i, id := range providers {
		if err := flamemodel.ValidateProviderIdentity(id); err != nil {
			return err
		}
		if i > 0 && providers[i-1] == id {
			return fmt.Errorf("duplicate model provider scope %q", id)
		}
	}
	return nil
}

func (c Contribution) SelectionRoles() []string {
	if len(c.ModelProviders) == 0 {
		contract, err := plugincontract.ParseCapability(c.Contract.Bytes())
		if err != nil || contract.Descriptor().Composition != plugincontract.Selection {
			return nil
		}
		return []string{contract.Descriptor().Reference}
	}
	roles := make([]string, 0, len(c.ModelProviders))
	for _, provider := range c.ModelProviders {
		roles = append(roles, extension.ModelProviderRole(provider))
	}
	return roles
}
