package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
)

func main() { plugincontract.Publish(hookprovider.Contract) }
