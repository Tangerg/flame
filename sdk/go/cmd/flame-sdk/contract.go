package main

import (
	"fmt"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
)

func runContract(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("expected one contract name")
	}
	var contract *plugincontract.Capability
	var err error
	switch args[0] {
	case "model-context":
		contract, err = plugin.ModelContextContract()
	case "model-input":
		contract, err = plugin.ModelInputContract()
	case "model-selection":
		contract, err = plugin.ModelSelectionContract()
	case "research-artifact":
		contract, _, err = researchartifact.Contract()
	default:
		return fmt.Errorf("unknown contract %q", args[0])
	}
	if err != nil {
		return err
	}
	return contract.WriteDescriptor(os.Stdout)
}
