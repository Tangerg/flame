package main

import (
	"github.com/Tangerg/flame/plugins/methods/internal/contract"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() {
	plugincontract.Publish(func() (*plugincontract.Capability, error) {
		methods, err := contract.New()
		if err != nil {
			return nil, err
		}
		return methods.Capability()
	})
}
