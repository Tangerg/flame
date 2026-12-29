package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) modelRole(ctx context.Context, kind models.RoleKind) (*protocol.RoleModel, error) {
	result, err := c.client.GetModelRole(ctx, protocol.GetModelRoleRequest{Role: protocol.ModelRole(kind)})
	if err != nil {
		return nil, classifyError(err)
	}
	if result == nil || result.Role != protocol.ModelRole(kind) || result.Version == "" {
		return nil, runtimeContractViolation("model role does not identify the requested selection")
	}
	return result, nil
}

func (c *Connection) Roles(ctx context.Context) (models.Roles, error) {
	var roles models.Roles
	for _, kind := range []models.RoleKind{models.UtilityRole, models.EmbeddingRole} {
		value, err := c.modelRole(ctx, kind)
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

func (c *Connection) SetRole(ctx context.Context, role models.Role) (models.Role, error) {
	if err := role.Validate(); err != nil {
		return models.Role{}, err
	}
	current, err := c.modelRole(ctx, role.Kind())
	if err != nil {
		return models.Role{}, err
	}
	next := protocol.RoleModel{Role: current.Role, Version: current.Version}
	if provider, model, configured := role.ProviderModel(); configured {
		next.Model = &protocol.SessionModel{Provider: provider, Model: model, ReasoningEffort: role.ReasoningEffort()}
	}
	saved, err := c.change(ctx, "models.setRole", next.Role, next, c.client.SetModelRole)
	if err != nil {
		return models.Role{}, err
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
	role, err := models.NewConfiguredRole(models.RoleKind(value.Role), value.Model.Provider, value.Model.Model, value.Model.ReasoningEffort)
	if err != nil {
		return models.Role{}, runtimeContractViolation("invalid model role: %v", err)
	}
	return role, nil
}

func (c *Connection) UpdateProvider(ctx context.Context, request protocol.UpdateProviderRequest) (protocol.Provider, error) {
	saved, err := c.change(ctx, "providers.update", request.Provider, request, c.client.UpdateProvider)
	if err != nil {
		return protocol.Provider{}, err
	}
	if saved == nil || saved.ID != request.Provider || saved.Version == request.Version {
		return protocol.Provider{}, runtimeContractViolation("provider update did not acknowledge %q", request.Provider)
	}
	return *saved, nil
}

func (c *Connection) TestProvider(ctx context.Context, request protocol.TestProviderRequest) (protocol.ProbeState, error) {
	result, err := c.ask(ctx, "providers.test", request, c.client.TestProvider)
	if err != nil {
		return "", err
	}
	if result == nil {
		return "", runtimeContractViolation("test provider returned nil")
	}
	return result.State, nil
}
