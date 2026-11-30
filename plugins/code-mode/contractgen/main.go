package main

import (
	"github.com/Tangerg/flame/packages/go-sdk/plugin/codemode"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
)

func main() { contract.Publish(codemode.Contract) }
