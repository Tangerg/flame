package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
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
		page, err := r.client.ListModels(ctx, protocol.ListModelsRequest{Provider: id}, r.callOptions())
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
		values, err := requireCompletePage("list models for "+id, page)
		if err != nil {
			return nil, err
		}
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

func (r *Connection) GetApprovalMode(ctx context.Context) (protocol.ApprovalModeResult, error) {
	result, err := r.client.GetApprovalMode(ctx, r.callOptions())
	if err != nil {
		return protocol.ApprovalModeResult{}, classifyError(err)
	}
	if result == nil {
		return protocol.ApprovalModeResult{}, runtimeContractViolation("get approval mode returned nil")
	}
	return *result, nil
}

func (r *Connection) SetApprovalMode(ctx context.Context, mode protocol.ApprovalMode) (protocol.ApprovalModeResult, error) {
	request := protocol.SetApprovalModeRequest{Mode: mode}
	if err := protocol.ValidateWireTree(request); err != nil {
		return protocol.ApprovalModeResult{}, err
	}
	options := r.commandOptions()
	result, err := r.client.SetApprovalMode(ctx, request, options)
	if err != nil {
		return protocol.ApprovalModeResult{}, classifyError(err)
	}
	if result == nil {
		return protocol.ApprovalModeResult{}, runtimeContractViolation("set approval mode returned nil")
	}
	return *result, nil
}

func (r *Connection) ListApprovalRules(ctx context.Context, sessionID string) ([]protocol.ApprovalRule, error) {
	request := protocol.ListApprovalRulesRequest{SessionID: sessionID}
	if err := protocol.ValidateWireTree(request); err != nil {
		return nil, fmt.Errorf("list approval rules: %w", err)
	}
	result, err := r.client.ListApprovalRules(ctx, request, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	if result == nil {
		return nil, runtimeContractViolation("list approval rules returned nil")
	}
	seen := make(map[string]struct{}, len(result.Rules))
	for _, rule := range result.Rules {
		if _, duplicate := seen[rule.ID]; duplicate {
			return nil, runtimeContractViolation("list approval rules repeats %q", rule.ID)
		}
		seen[rule.ID] = struct{}{}
	}
	return result.Rules, nil
}

func (r *Connection) DeleteApprovalRule(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("delete approval rule: id is empty")
	}
	options := r.commandOptions()
	return classifyError(r.client.ForgetApprovalRule(ctx, protocol.ForgetApprovalRuleRequest{ID: id}, options))
}

func (r *Connection) SetApprovalRule(ctx context.Context, request protocol.SetApprovalRuleRequest) error {
	if err := protocol.ValidateWireTree(request); err != nil {
		return err
	}
	return classifyError(r.client.SetApprovalRule(ctx, request, r.commandOptions()))
}
