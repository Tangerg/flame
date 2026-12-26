package model

import (
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

// publishedTokenLimits knows no limit of a model that nobody publishes facts
// about, such as a private one of an endpoint.
func publishedTokenLimits(profile modelprovider.Profile, model string) (modelref.TokenLimits, error) {
	facts, _ := profile.Model(model)
	return modelref.NewTokenLimits(modelref.TokenLimitValues{
		ContextWindow:   publishedTokenLimit(facts.Limits.ContextWindow),
		MaxInputTokens:  publishedTokenLimit(facts.Limits.MaxInputTokens),
		MaxOutputTokens: publishedTokenLimit(facts.Limits.MaxOutputTokens),
	})
}

// The upstream catalog spells unknown as zero; this is the one place that
// convention is translated.
func publishedTokenLimit(value int64) *int64 {
	if value == 0 {
		return nil
	}
	return &value
}
