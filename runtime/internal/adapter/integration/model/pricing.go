package model

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/samber/lo"
)

func Pricing(providerID string, models []catalog.Model) modelcall.Pricing {
	owned := slices.Clone(models)
	for index, model := range owned {
		owned[index] = model.Clone()
	}
	return func(provider, servedModel string, usage *chat.Usage) (modelcall.Cost, error) {
		if usage == nil || provider != providerID {
			return modelcall.Cost{}, nil
		}
		index := slices.IndexFunc(owned, func(model catalog.Model) bool { return model.ID == servedModel })
		if index < 0 {
			return modelcall.Cost{}, nil
		}
		cost, err := catalogCost(owned[index].Pricing, *usage)
		if err != nil {
			return modelcall.Cost{}, fmt.Errorf("model: price %q/%q: %w", provider, servedModel, err)
		}
		return cost, nil
	}
}

func catalogCost(pricing catalog.PricingSchedule, usage chat.Usage) (modelcall.Cost, error) {
	cost, err := admittedCost(pricing, usage)
	if errors.Is(err, catalog.ErrUnknownPricing) {
		return modelcall.Cost{}, nil
	}
	if err != nil {
		return modelcall.Cost{}, err
	}
	remaining := usage.InputTokens - lo.FromPtr(usage.CacheReadInputTokens) - lo.FromPtr(usage.CacheWriteInputTokens)
	if remaining <= 0 {
		return cost, nil
	}
	var alternatives []chat.Usage
	if usage.CacheReadInputTokens == nil {
		alternative := usage
		alternative.CacheReadInputTokens = new(remaining)
		alternatives = append(alternatives, alternative)
	}
	if usage.CacheWriteInputTokens == nil {
		alternative := usage
		alternative.CacheWriteInputTokens = new(remaining)
		alternatives = append(alternatives, alternative)
	}
	for _, alternative := range alternatives {
		alternativeCost, err := admittedCost(pricing, alternative)
		if err != nil {
			return modelcall.Cost{}, err
		}
		if cost != alternativeCost {
			return modelcall.Cost{}, nil
		}
	}
	return cost, nil
}

func admittedCost(pricing catalog.PricingSchedule, usage chat.Usage) (modelcall.Cost, error) {
	usd, err := pricing.Cost(usage)
	if err != nil {
		return modelcall.Cost{}, err
	}
	return modelcall.NewCost(usd)
}
