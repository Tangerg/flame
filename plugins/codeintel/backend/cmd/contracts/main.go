package main

import (
	"github.com/Tangerg/flame/sdk/go/plugin/codeintel"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() { plugincontract.Publish(codeintel.Contract) }
