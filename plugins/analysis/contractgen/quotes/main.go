package main

//go:generate sh -c "go run . > ../../contracts/quotes/descriptor.generated.json"
//go:generate cp ../../contracts/quotes/descriptor.generated.json ../../package/io.github.tangerg.flame/contracts/quotes.generated.json
//go:generate cp ../../contracts/quotes/descriptor.generated.json ../../../knowledgebase/package/io.github.tangerg.flame/contracts/quotes.generated.json
//go:generate sh -c "mkdir -p ../../../knowledgebase/contracts/quotes && (printf '%s\n' '// Code generated from the Analysis quote contract. DO NOT EDIT.'; cat ../../contracts/quotes/contract.go) > ../../../knowledgebase/contracts/quotes/contract.generated.go"
//go:generate cp ../../contracts/quotes/descriptor.generated.json ../../../knowledgebase/contracts/quotes/descriptor.generated.json

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/plugins/analysis/contracts/quotes"
	"github.com/Tangerg/frame"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	method, err := pluginmcp.NewMethod[quotes.Input, quotes.Result](frame.MethodConfig{
		Name: quotes.Normalize, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Normalize cited decimal prices by tax, exchange rate and common quantity; summarize the spread across comparable offers.",
	})
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.quote-comparison.v1", Scope: extension.ScopeInstallation, Composition: plugincontract.Collection,
	}, method.Descriptor())
}
