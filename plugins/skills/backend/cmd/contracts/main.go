package main

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
)

func main() { plugincontract.Publish(skilllearning.Contract) }
