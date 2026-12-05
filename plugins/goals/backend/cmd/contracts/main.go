package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	goalmcp "github.com/Tangerg/flame/sdk/go/plugin/goalworkflow"
)

func main() { plugincontract.Publish(goalmcp.Contract) }
