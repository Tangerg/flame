package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	goalcontract "github.com/Tangerg/flame/sdk/go/plugin/goalworkflow"
)

func main() { plugincontract.Publish(goalcontract.Contract) }
