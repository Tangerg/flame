package main

import (
	"github.com/Tangerg/flame/plugins/coding-plan/internal/account"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() { plugincontract.Publish(account.Capability) }
