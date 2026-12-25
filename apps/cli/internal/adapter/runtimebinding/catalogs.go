package runtimebinding

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func catalogItems[T any](load func(protocol.PageQuery) (*protocol.Page[T], error), id func(T) string) ([]T, error) {
	var result []T
	var pages pagination.Traversal
	seen := make(map[string]bool)
	for {
		page, err := load(protocol.PageQuery{Cursor: pages.Cursor()})
		if err != nil {
			return nil, classifyError(err)
		}
		if page == nil || len(page.Data) == 0 && page.NextCursor != "" {
			return nil, runtimeContractViolation("empty catalog page")
		}
		for _, row := range page.Data {
			key := id(row)
			if key == "" || seen[key] {
				return nil, runtimeContractViolation("invalid or repeated catalog identity %q", key)
			}
			seen[key] = true
			result = append(result, row)
		}
		if page.NextCursor == "" {
			return result, nil
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, runtimeContractViolation("catalog page: %v", err)
		}
	}
}

// ListModels returns what it could read, even if it could not ask every provider.
func (r *Connection) ListModels(ctx context.Context) (models.Catalog, error) {
	providers, err := catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Provider], error) {
		return r.client.ListProviders(ctx, protocol.ListProvidersRequest{PageQuery: q})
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
		values, err := catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.ModelInfo], error) {
			return r.client.ListModels(ctx, protocol.ListModelsRequest{Provider: id, PageQuery: q})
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

func (r *Connection) GetApprovalMode(ctx context.Context) (protocol.Policy, error) {
	result, err := r.client.GetApprovalMode(ctx)
	if err != nil {
		return protocol.Policy{}, classifyError(err)
	}
	if result == nil {
		return protocol.Policy{}, runtimeContractViolation("get approval mode returned nil")
	}
	return *result, nil
}

func (r *Connection) GetSessionApprovalMode(ctx context.Context, sessionID string) (protocol.EffectiveMode, error) {
	request := protocol.GetSessionRequest{SessionID: sessionID}
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.EffectiveMode{}, err
	}
	result, err := r.client.GetSessionApprovalMode(ctx, request)
	if err != nil {
		return protocol.EffectiveMode{}, classifyError(err)
	}
	if result == nil {
		return protocol.EffectiveMode{}, runtimeContractViolation("get session approval mode returned nil")
	}
	return *result, nil
}

func (r *Connection) SetApprovalMode(ctx context.Context, request protocol.SetApprovalModeRequest) (protocol.Policy, error) {
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.Policy{}, err
	}
	result, err := r.submit(ctx, "policy.setMode", request, r.client.SetApprovalMode)
	if err != nil {
		return protocol.Policy{}, classifyError(err)
	}
	if result == nil {
		return protocol.Policy{}, runtimeContractViolation("set approval mode returned nil")
	}
	return *result, nil
}

func (r *Connection) SetPlanMode(ctx context.Context, request protocol.SetPlanModeRequest) (protocol.EffectiveMode, error) {
	if err := r.requireFeature(protocol.FeaturePlan); err != nil {
		return protocol.EffectiveMode{}, err
	}
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.EffectiveMode{}, err
	}
	result, err := r.submit(ctx, "policy.setPlanMode", request, r.client.SetPlanMode)
	if err != nil {
		return protocol.EffectiveMode{}, classifyError(err)
	}
	if result == nil {
		return protocol.EffectiveMode{}, runtimeContractViolation("set plan mode returned nil")
	}
	return *result, nil
}

func (r *Connection) ListRules(ctx context.Context, sessionID string) (protocol.RuleSet, error) {
	var out protocol.RuleSet
	var pages pagination.Traversal
	seen := make(map[string]bool)
	for {
		page, err := r.client.ListRules(ctx, protocol.ListRulesRequest{SessionID: sessionID, PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}})
		if err != nil {
			return protocol.RuleSet{}, classifyError(err)
		}
		if page == nil || page.Version == "" || (out.Version != "" && page.Version != out.Version) {
			return protocol.RuleSet{}, runtimeContractViolation("invalid approval rule catalog version")
		}
		if err = pages.Advance(page.NextCursor); err != nil {
			return protocol.RuleSet{}, runtimeContractViolation("list rules: %v", err)
		}
		out.Version = page.Version
		for _, rule := range page.Data {
			if seen[rule.ID] {
				return protocol.RuleSet{}, runtimeContractViolation("list approval rules repeats %q", rule.ID)
			}
			seen[rule.ID] = true
			out.Data = append(out.Data, rule)
		}
		if page.NextCursor == "" {
			return out, nil
		}
	}
}

func (r *Connection) RemoveRule(ctx context.Context, request protocol.RemoveRuleRequest) error {
	removed, err := r.submit(ctx, "rules.remove", request, r.client.RemoveRule)
	if err != nil {
		return classifyError(err)
	}
	if removed == nil || removed.ID != request.RuleID {
		return runtimeContractViolation("the removed rule differs from the selected rule")
	}
	return nil
}

func (r *Connection) PutRule(ctx context.Context, request protocol.PutRuleRequest) error {
	saved, err := r.submit(ctx, "rules.put", request, r.client.PutRule)
	if err != nil {
		return classifyError(err)
	}
	if saved == nil || saved.ID == "" || (request.RuleID != "" && request.RuleID != saved.ID) {
		return runtimeContractViolation("the returned rule differs from the selected rule")
	}
	return nil
}
