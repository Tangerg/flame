package main

import (
	"github.com/Tangerg/flame/plugins/agentdocs/internal/contract"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() { plugincontract.Publish(contract.Capability) }
