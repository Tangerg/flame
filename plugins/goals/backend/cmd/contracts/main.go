package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	goalmcp "github.com/Tangerg/flame/sdk/go/plugin/goalworkflow/mcp"
)

func main() { plugincontract.Publish(goalmcp.Contract) }
