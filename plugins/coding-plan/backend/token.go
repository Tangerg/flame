package main

import (
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/models/protocol/openai"
)

func qwenPlan(id, endpoint string) adapter.Definition {
	d := plan(id, endpoint, chatDialect(openai.TokenLimitMaxTokens),
		codingModel("qwen3.8-flash", "Qwen3.8 Flash"),
		codingModel("qwen3.8-max", "Qwen3.8 Max"),
		codingModel("qwen4-max", "Qwen4 Max"),
		codingModel("deepseek-v4.1-flash", "DeepSeek V4.1 Flash"),
		codingModel("deepseek-v4-pro", "DeepSeek V4 Pro"),
		codingModel("glm-5.4", "GLM-5.4"),
	)
	d.KeyPrefixes = []string{"sk-sp-"}
	return d
}

// General and Hy share a personal TokenHub key. Only the two Hy models
// are available on an Hy-only subscription.
func tencentPlan(id, endpoint string) adapter.Definition {
	d := plan(id, endpoint, chatDialect(openai.TokenLimitMaxTokens),
		codingModel("hy4-flash", "Hy4 Flash"),
		codingModel("hy4", "Hy4"),
		codingModel("glm-5.4", "GLM-5.4"),
		codingModel("glm-5.3-flash", "GLM-5.3 Flash"),
		codingModel("kimi-k3.1-pro", "Kimi K3.1 Pro"),
		codingModel("deepseek-v4.1-flash-1214", "DeepSeek V4.1 Flash 1214"),
	)
	d.KeyPrefixes = []string{"sk-tp-"}
	return d
}
