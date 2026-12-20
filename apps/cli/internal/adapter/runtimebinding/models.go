package runtimebinding

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) modelRole(ctx context.Context, kind models.RoleKind) (*protocol.RoleModel, error) {
	result, err := r.client.GetModelRole(ctx, protocol.GetModelRoleRequest{Role: protocol.ModelRole(kind)}, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	if result == nil || result.Role != protocol.ModelRole(kind) || result.Version == "" {
		return nil, runtimeContractViolation("model role does not identify the requested selection")
	}
	return result, nil
}

func (r *Connection) Roles(ctx context.Context) (models.Roles, error) {
	var roles models.Roles
	for _, kind := range []models.RoleKind{models.UtilityRole, models.EmbeddingRole} {
		value, err := r.modelRole(ctx, kind)
		if err != nil {
			return models.Roles{}, err
		}
		role, err := projectModelRole(value)
		if err != nil {
			return models.Roles{}, err
		}
		if kind == models.UtilityRole {
			roles.Utility = role
		} else {
			roles.Embedding = role
		}
	}
	return roles, roles.Validate()
}

func (r *Connection) SetRole(ctx context.Context, role models.Role) (models.Role, error) {
	if err := role.Validate(); err != nil {
		return models.Role{}, err
	}
	current, err := r.modelRole(ctx, role.Kind())
	if err != nil {
		return models.Role{}, err
	}
	next := protocol.RoleModel{Role: current.Role, Version: current.Version}
	if provider, model, configured := role.ProviderModel(); configured {
		next.Model = &protocol.ModelChoice{Provider: provider, Model: model}
	}
	saved, err := r.client.SetModelRole(ctx, next, r.commandOptions())
	if err != nil {
		return models.Role{}, classifyError(err)
	}
	if saved == nil || saved.Role != current.Role || saved.Version == "" || saved.Version == current.Version {
		return models.Role{}, runtimeContractViolation("set role did not acknowledge the new selection")
	}
	return projectModelRole(saved)
}

func projectModelRole(value *protocol.RoleModel) (models.Role, error) {
	if value.Model == nil {
		if value.Role == protocol.RoleUtility {
			return models.RuntimeDefaultUtilityRole(), nil
		}
		return models.DisabledEmbeddingRole(), nil
	}
	role, err := models.NewConfiguredRole(models.RoleKind(value.Role), value.Model.Provider, value.Model.Model)
	if err != nil {
		return models.Role{}, runtimeContractViolation("invalid model role: %v", err)
	}
	return role, nil
}

func (r *Connection) Providers(ctx context.Context) ([]models.Provider, error) {
	result, err := r.client.ListProviders(ctx, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	values := result.Data
	providers, err := projectUniqueValuesFallible("list providers", values, projectProvider, func(provider models.Provider) string {
		return provider.ID()
	})
	if err != nil {
		return nil, err
	}
	return providers, nil
}

func (r *Connection) UpdateProvider(ctx context.Context, update models.UpdateProvider) (models.Provider, error) {
	if err := update.Validate(); err != nil {
		return models.Provider{}, err
	}
	options := r.commandOptions()
	request := protocol.UpdateProviderRequest{Provider: update.Provider}
	request.BaseURL = projectProviderChange(update.BaseURL)
	request.APIKey = projectProviderChange(update.APIKey)
	result, err := r.client.UpdateProvider(ctx, request, options)
	if err != nil {
		return models.Provider{}, classifyError(err)
	}
	if result == nil {
		return models.Provider{}, runtimeContractViolation("update provider returned nil")
	}
	provider, err := projectProvider(*result)
	if err != nil {
		return models.Provider{}, runtimeContractViolation("update provider returned an invalid provider: %v", err)
	}
	if provider.ID() != update.Provider {
		return models.Provider{}, runtimeContractViolation("update provider returned id %q for %q", provider.ID(), update.Provider)
	}
	return provider, nil
}

func (r *Connection) TestProvider(ctx context.Context, providerID string) (protocol.ProviderTestOutcome, error) {
	if err := flamemodel.ValidateProviderIdentity(providerID); err != nil {
		return "", fmt.Errorf("test provider: %w", err)
	}
	result, err := r.client.TestProvider(ctx, protocol.TestProviderRequest{Provider: providerID}, r.callOptions())
	if err != nil {
		return "", classifyError(err)
	}
	if result == nil {
		return "", runtimeContractViolation("test provider returned nil")
	}
	if err := protocol.ValidateWireTree(*result); err != nil {
		return "", runtimeContractViolation("test provider returned an invalid result: %v", err)
	}
	return result.Outcome, nil
}

func projectProvider(value protocol.Provider) (models.Provider, error) {
	var credential *models.Credential
	if value.Credential != nil {
		projected, err := models.NewCredential(
			value.Credential.Masked,
			value.Credential.Source,
		)
		if err != nil {
			return models.Provider{}, err
		}
		credential = &projected
	}
	return models.NewProvider(models.ProviderSpec{
		ID: value.ID, BaseURL: value.BaseURL, Credential: credential, Configured: value.Configured,
		Endpoint: value.Endpoint, RequiresBaseURL: value.RequiresBaseURL, EmbeddingCapable: value.EmbeddingCapable,
	})
}

func projectProviderChange(change *models.ValueChange) *protocol.ProviderConfigChange {
	if change == nil {
		return nil
	}
	projected := &protocol.ProviderConfigChange{Type: change.Kind}
	if change.Kind == protocol.ProviderConfigSet {
		value := change.Value
		projected.Value = &value
	}
	return projected
}
