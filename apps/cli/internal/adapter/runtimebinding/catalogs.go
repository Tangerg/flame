package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListModels(ctx context.Context) ([]protocol.Model, error) {
	providers, err := r.Providers(ctx)
	if err != nil {
		return nil, err
	}
	var models []protocol.Model
	var discoveryErrors []error
	for _, provider := range providers {
		if !provider.Configured() {
			continue
		}
		id := provider.ID()
		result, err := r.client.ListModels(ctx, protocol.ListModelsRequest{Provider: id}, r.callOptions())
		if err != nil {
			err = classifyError(err)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
				errors.Is(err, conversation.ErrDisconnected) || errors.Is(err, conversation.ErrIncompatibleRuntime) {
				return nil, err
			}
			discoveryErrors = append(discoveryErrors, fmt.Errorf("%s: %w", id, err))
			continue
		}
		values := result.Data
		seenModels := make(map[string]struct{}, len(values))
		for _, value := range values {
			if value.Provider != id {
				return nil, runtimeContractViolation("models for provider %q returned model %q from %q", id, value.ID, value.Provider)
			}
			if _, duplicate := seenModels[value.ID]; duplicate {
				return nil, runtimeContractViolation("models for provider %q repeats model %q", id, value.ID)
			}
			seenModels[value.ID] = struct{}{}
			models = append(models, value)
		}
	}
	return models, errors.Join(discoveryErrors...)
}

func (r *Connection) GetApprovalMode(ctx context.Context) (protocol.Policy, error) {
	result, err := r.client.GetApprovalMode(ctx, r.callOptions())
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
	result, err := r.client.GetSessionApprovalMode(ctx, request, r.callOptions())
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
	options := r.commandOptions()
	result, err := r.client.SetApprovalMode(ctx, request, options)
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
	result, err := r.client.SetPlanMode(ctx, request, r.commandOptions())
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
		page, err := r.client.ListRules(ctx, protocol.ListRulesRequest{SessionID: sessionID, PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}}, r.callOptions())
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
	removed, err := r.client.RemoveRule(ctx, request, r.commandOptions())
	if err != nil {
		return classifyError(err)
	}
	if removed == nil || removed.ID != request.RuleID {
		return runtimeContractViolation("the removed rule differs from the selected rule")
	}
	return nil
}

func (r *Connection) PutRule(ctx context.Context, request protocol.PutRuleRequest) error {
	saved, err := r.client.PutRule(ctx, request, r.commandOptions())
	if err != nil {
		return classifyError(err)
	}
	if saved == nil || saved.ID == "" || (request.RuleID != "" && request.RuleID != saved.ID) {
		return runtimeContractViolation("the returned rule differs from the selected rule")
	}
	return nil
}
