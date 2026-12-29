package main

//go:generate sh -c "go run . | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../package/io.github.tangerg.flame/contracts"

import (
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() { plugincontract.Publish(codemode.Contract) }
