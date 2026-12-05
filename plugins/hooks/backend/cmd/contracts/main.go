package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	hookmcp "github.com/Tangerg/flame/sdk/go/plugin/hookprovider/mcp"
)

func main() { plugincontract.Publish(hookmcp.Contract) }
