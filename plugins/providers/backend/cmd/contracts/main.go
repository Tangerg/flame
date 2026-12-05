package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

func main() { plugincontract.Publish(modelprovider.Contract) }
