package model

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/samber/lo"
)

func publishedCost(profile modelprovider.Profile, served string, usage chat.Usage) (modelcall.Cost, error) {
	facts, published := profile.Model(served)
	if !published {
		return modelcall.Cost{}, nil
	}
	cost, err := catalogCost(facts.Pricing, usage)
	if err != nil {
		return modelcall.Cost{}, fmt.Errorf("model: price %q/%q: %w", profile.ID, served, err)
	}
	return cost, nil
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
