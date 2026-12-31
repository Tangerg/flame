package main

import (
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/models/protocol/openai"
)

func glmPlan(id, endpoint string) adapter.Definition {
	flagship := imageModel("glm-5.4", "GLM-5.4", "low", "high", "max")
	flagship.Reasoning.DefaultLevel = "max"
	return plan(id, endpoint, chatDialect(openai.TokenLimitMaxTokens),
		flagship,
		codingModel("glm-5.3", "GLM-5.3"),
		imageModel("glm-5.3-flash", "GLM-5.3 Flash"),
	)
}
