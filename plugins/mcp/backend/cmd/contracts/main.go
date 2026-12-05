package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector/mcp"
)

func main() {
	plugincontract.Publish(func() (*plugincontract.Capability, error) {
		methods, err := connectormcp.NewMethods()
		return methods.Contract, err
	})
}
