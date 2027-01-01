package main

import (
	rpc "github.com/Tangerg/flame/plugins/session-search/internal/contract"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() {
	plugincontract.Publish(func() (*plugincontract.Capability, error) {
		contracts, err := rpc.NewContracts()
		return contracts.Capability, err
	})
}
