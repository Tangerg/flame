package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) catalogItems[T any](load func(protocol.PageQuery) (*protocol.Page[T], error), id func(T) string) ([]T, error) {
	var result []T
	var pages pagination.Traversal
	for {
		page, err := load(protocol.PageQuery{Cursor: pages.Cursor(), Limit: &c.discovery.Limits.PageSize})
		if err != nil {
			return nil, classifyError(err)
		}
		if page == nil {
			return nil, runtimeContractViolation("missing catalog page")
		}
		result = append(result, page.Data...)
		// A whole page can leave the catalog after its IDs were selected.
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, runtimeContractViolation("catalog page: %v", err)
		}
		if pages.Cursor() == "" {
			break
		}
	}
	if err := requireUniqueIdentities("catalog", result, id); err != nil {
		return nil, err
	}
	return result, nil
}

// ListModels returns what it could read, even if it could not ask every provider.
func (c *Connection) ListModels(ctx context.Context) (models.Catalog, error) {
	providers, err := c.catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Provider], error) {
		return c.client.ListProviders(ctx, protocol.ListProvidersRequest{PageQuery: q})
	}, func(p protocol.Provider) string { return p.ID })
	if err != nil {
		return models.Catalog{}, err
	}
	catalog := models.Catalog{Providers: providers}
	var discoveryErrors []error
	for _, provider := range providers {
		if !models.Connected(provider) {
			continue
		}
		id := provider.ID
		values, err := c.catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.ModelInfo], error) {
			return c.client.ListModels(ctx, protocol.ListModelsRequest{Provider: id, PageQuery: q})
		}, func(m protocol.ModelInfo) string { return m.Model })
		if err != nil {
			if ctx.Err() != nil {
				return models.Catalog{}, ctx.Err()
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
				errors.Is(err, conversation.ErrDisconnected) || errors.Is(err, conversation.ErrIncompatibleRuntime) {
				return models.Catalog{}, err
			}
			discoveryErrors = append(discoveryErrors, fmt.Errorf("%s: %w", id, err))
			continue
		}
		for _, value := range values {
			if value.Provider != id {
				return models.Catalog{}, runtimeContractViolation("models for provider %q returned model %q from %q", id, value.Model, value.Provider)
			}
			if value.Enabled {
				catalog.Models = append(catalog.Models, value)
			}
		}
	}
	return catalog, errors.Join(discoveryErrors...)
}

func (c *Connection) GetApprovalMode(ctx context.Context) (protocol.Policy, error) {
	result, err := c.client.GetApprovalMode(ctx)
	if err != nil {
		return protocol.Policy{}, classifyError(err)
	}
	if result == nil {
		return protocol.Policy{}, runtimeContractViolation("get approval mode returned nil")
	}
	return *result, nil
}

func (c *Connection) GetSessionApprovalMode(ctx context.Context, sessionID string) (protocol.EffectiveMode, error) {
	request := protocol.GetSessionRequest{SessionID: sessionID}
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.EffectiveMode{}, err
	}
	result, err := c.client.GetSessionApprovalMode(ctx, request)
	if err != nil {
		return protocol.EffectiveMode{}, classifyError(err)
	}
	if result == nil {
		return protocol.EffectiveMode{}, runtimeContractViolation("get session approval mode returned nil")
	}
	return *result, nil
}

func (c *Connection) SetApprovalMode(ctx context.Context, request protocol.SetApprovalModeRequest) (protocol.Policy, error) {
	const theOnlyMode = ""
	result, err := c.change(ctx, "policy.setMode", theOnlyMode, request, c.client.SetApprovalMode)
	if err != nil {
		return protocol.Policy{}, err
	}
	if result == nil {
		return protocol.Policy{}, runtimeContractViolation("set approval mode returned nil")
	}
	return *result, nil
}

func (c *Connection) SetPlanMode(ctx context.Context, request protocol.SetPlanModeRequest) (protocol.EffectiveMode, error) {
	if err := c.requireFeature(protocol.FeaturePlan); err != nil {
		return protocol.EffectiveMode{}, err
	}
	result, err := c.change(ctx, "policy.setPlanMode", request.SessionID, request, c.client.SetPlanMode)
	if err != nil {
		return protocol.EffectiveMode{}, err
	}
	if result == nil {
		return protocol.EffectiveMode{}, runtimeContractViolation("set plan mode returned nil")
	}
	return *result, nil
}

func (c *Connection) ListRules(ctx context.Context, sessionID string) ([]protocol.Rule, error) {
	return c.catalogItems(func(page protocol.PageQuery) (*protocol.Page[protocol.Rule], error) {
		return c.client.ListRules(ctx, protocol.ListRulesRequest{SessionID: sessionID, PageQuery: page})
	}, func(rule protocol.Rule) string { return rule.ID })
}

func (c *Connection) RemoveRule(ctx context.Context, rule protocol.RuleTarget) error {
	removed, err := c.change(ctx, "rules.remove", rule.RuleID, rule, c.client.RemoveRule)
	if err != nil {
		return err
	}
	if removed == nil || removed.ID != rule.RuleID {
		return runtimeContractViolation("the removed rule differs from the selected rule")
	}
	return nil
}

func (c *Connection) PutRule(ctx context.Context, request protocol.PutRuleRequest) error {
	// Whatever a rule decides, it is known by the calls that it covers.
	covered := request.Spec
	covered.Decision, covered.ExpiresAt = "", time.Time{}
	saved, err := c.change(ctx, "rules.put", covered, request, c.client.PutRule)
	if err != nil {
		return err
	}
	if saved == nil || request.Replaces != nil && saved.ID != request.Replaces.RuleID {
		return runtimeContractViolation("the returned rule differs from the selected rule")
	}
	return nil
}
