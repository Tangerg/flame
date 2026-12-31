package main

import (
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/Tangerg/scope/models/protocol/openai"
)

// Multi-model gateways own the mapping from exact, case-sensitive IDs to
// upstream models. Only publish capabilities shared by the routed models.
func gateway(id, endpoint, first string, rest ...string) adapter.Definition {
	others := make([]catalog.Model, 0, len(rest))
	for _, name := range rest {
		others = append(others, codingModel(name, name))
	}
	return plan(id, endpoint, chatDialect(openai.TokenLimitMaxTokens), codingModel(first, first), others...)
}

func scnet() adapter.Definition {
	d := gateway("scnet-token-plan", "https://api.scnet.cn/api/llm/v1",
		"DeepSeek-V4.1-Flash", "DeepSeek-V4.1-Flash-1017", "DeepSeek-V4-Flash-0731", "DeepSeek-V4-Pro-0813",
		"Qwen3.8-Flash", "Qwen3.8-Max", "GLM-5.3", "GLM-5.3-Flash", "GLM-5.2", "GLM-5.1", "GLM-5",
		"Kimi-K3.1-Pro", "Kimi-K3", "Kimi-K2.7-Code", "Kimi-K2.6", "Kimi-K2.5",
		"MiniMax-M3", "MiniMax-M2.7", "MiniMax-M2.5",
	)
	// SCNet also accepts metered keys at the exact same URL.
	d.KeyPrefixes = []string{"sk-tp-"}
	return d
}

func arkPlans() []adapter.Definition {
	const china = "https://ark.cn-beijing.volces.com/api"
	const global = "https://ark.ap-southeast.bytepluses.com/api"
	return []adapter.Definition{
		gateway("volcengine-coding-plan", china+"/coding/v3",
			"glm-5.4", "glm-5.3-flash", "doubao-seed-evolving", "doubao-seed-2.1-pro", "doubao-seed-2.1-lite", "doubao-seed-2.0-mini",
			"deepseek-v4.1-flash", "deepseek-v4.1-flash-1214", "deepseek-v4.1-flash-economy", "deepseek-v4-flash", "deepseek-v4-pro",
			"kimi-k3.1-pro", "kimi-k2.8-preview"),
		gateway("volcengine-agent-plan", china+"/plan/v3",
			"doubao-seed-evolving", "glm-5.4", "glm-5.3-flash", "minimax-m4", "deepseek-v4.1-flash",
			"deepseek-v4.1-flash-1214", "deepseek-v4.1-flash-economy", "deepseek-v4-flash", "deepseek-v4-pro", "kimi-k3.1-pro", "kimi-k2.8-preview"),
		gateway("byteplus-coding-plan", global+"/coding/v3",
			"dola-seed-2.0-pro", "dola-seed-2.0-lite", "dola-seed-2.0-code", "glm-5.3-flash", "glm-5.2",
			"deepseek-v4.1-flash", "deepseek-v4.1-flash-1214", "deepseek-v4-flash", "deepseek-v4-pro"),
		gateway("byteplus-agent-plan", global+"/plan/v3",
			"dola-seed-2.1-turbo", "seed-2.0-mini", "seed-2.0-lite", "glm-5.4",
			"deepseek-v4.1-flash", "deepseek-v4.1-flash-1214", "deepseek-v4-flash", "deepseek-v4-pro"),
	}
}

func alibabaCoding(id, endpoint string) adapter.Definition {
	d := plan(id, endpoint, chatDialect(openai.TokenLimitMaxTokens),
		imageModel("qwen3.7-plus", "Qwen3.7 Plus"),
		imageModel("qwen3.6-plus", "Qwen3.6 Plus"),
		imageModel("qwen3.5-plus", "Qwen3.5 Plus"),
		imageModel("kimi-k2.5", "Kimi K2.5"),
		codingModel("glm-5", "GLM-5"),
		codingModel("MiniMax-M2.5", "MiniMax M2.5"),
	)
	d.KeyPrefixes = []string{"sk-sp-"}
	return d
}

func tencentCoding() adapter.Definition {
	d := gateway("tencent-coding-plan", "https://api.lkeap.cloud.tencent.com/coding/v3", "tc-code-latest")
	d.KeyPrefixes = []string{"sk-sp-"}
	return d
}

func jdToken(id string) adapter.Definition {
	d := gateway(id, "https://modelservice.jdcloud.com/tokenPlan/openai/v1",
		"maas-token-latest", "GLM-5.2", "GLM-5.1", "DeepSeek-V4-Flash-0731", "deepseek-v4-pro-0813")
	d.KeyPrefixes = []string{"pk-"}
	return d
}
