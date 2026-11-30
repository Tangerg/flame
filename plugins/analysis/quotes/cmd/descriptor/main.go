package main

import (
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/plugins/analysis/quotes"
)

func main() {
	plugincontract.Publish(func() (*plugincontract.Capability, error) {
		capability, _, err := quotes.Contract()
		return capability, err
	})
}
