package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) modelRole(ctx context.Context, kind models.RoleKind) (*protocol.RoleModel, error) {
	result, err := r.client.GetModelRole(ctx, protocol.GetModelRoleRequest{Role: protocol.ModelRole(kind)})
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
		next.Model = &protocol.SessionModel{Provider: provider, Model: model, ReasoningEffort: role.ReasoningEffort()}
	}
	saved, err := r.submit(ctx, "models.setRole", next, r.client.SetModelRole)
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
	role, err := models.NewConfiguredRole(models.RoleKind(value.Role), value.Model.Provider, value.Model.Model, value.Model.ReasoningEffort)
	if err != nil {
		return models.Role{}, runtimeContractViolation("invalid model role: %v", err)
	}
	return role, nil
}

func (r *Connection) UpdateProvider(ctx context.Context, request protocol.UpdateProviderRequest) (protocol.Provider, error) {
	saved, err := r.submit(ctx, "providers.update", request, r.client.UpdateProvider)
	if err != nil {
		return protocol.Provider{}, classifyError(err)
	}
	if saved == nil || saved.ID != request.Provider || saved.Version == request.Version {
		return protocol.Provider{}, runtimeContractViolation("provider update did not acknowledge %q", request.Provider)
	}
	return *saved, nil
}

// TestProvider asks anew each time. A test changes nothing, so the next one does
// not wait until the outcome of one that was left is known.
func (r *Connection) TestProvider(ctx context.Context, request protocol.TestProviderRequest) (protocol.ProbeState, error) {
	if err := protocol.ValidateWireTree(request); err != nil {
		return "", err
	}
	options, err := r.originalCommandOptions(mutation.NewCommandID())
	if err != nil {
		return "", err
	}
	result, err := r.deliver(ctx, mutation.Initial, "providers.test", options, func() (*protocol.Probe, error) {
		return r.client.TestProvider(ctx, request, options)
	})
	if err != nil {
		return "", err
	}
	if result == nil || result.Target.Type != "provider" || result.Target.ID != request.Provider {
		return "", runtimeContractViolation("probe does not identify provider %q", request.Provider)
	}
	return result.State, nil
}
