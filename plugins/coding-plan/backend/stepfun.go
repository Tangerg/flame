package main

import (
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/protocol/openai"
)

func stepPlan(id, endpoint string) adapter.Definition {
	dialect := chatDialect(openai.TokenLimitMaxTokens)
	// Ask for one stable field so Scope can replay reasoning with tool results.
	dialect.PrepareRequest = func(_ *chat.Request, target *openai.CompatibleRequest) error {
		return target.SetExtraField("reasoning_format", "deepseek-style")
	}
	return plan(id, endpoint, dialect,
		imageModel("step-5", "Step 5", "low", "medium", "high", "xhigh", "max"),
		imageModel("step-3.7-flash", "Step 3.7 Flash", "low", "medium", "high"),
		codingModel("step-3.5-flash-2603", "Step 3.5 Flash 2603", "low", "high"),
		codingModel("step-3.5-flash", "Step 3.5 Flash"),
		codingModel("deepseek-v4.1-flash", "DeepSeek V4.1 Flash", "low", "high", "max"),
	)
}
