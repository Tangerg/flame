package main

import (
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/Tangerg/scope/models/protocol/openai"
)

func kimiCode(id, endpoint string) adapter.Definition {
	flash := imageModel("k3.2-flash", "Kimi K3.2 Flash")
	flash.Limits.ContextWindow = 1048576
	// The Pro context window depends on the subscriber's tier.
	pro := imageModel("k3.1-pro", "Kimi K3.1 Pro")
	for _, m := range []*catalog.Model{&flash, &pro} {
		m.Reasoning.Levels = []string{"low", "high", "max"}
		m.Reasoning.DefaultLevel = "high"
	}
	return plan(id, endpoint, chatDialect(openai.TokenLimitMaxCompletionTokens), flash, pro).WithModelListProbe()
}
