package main

import (
	"errors"
	"fmt"
	"os"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
)

func runContract(args []string) error {
	if len(args) != 1 {
		return errors.New("expected one contract name")
	}
	var contract *plugincontract.Capability
	var err error
	switch args[0] {
	case "model-provider":
		contract, err = modelprovider.Contract()
	case "model-input":
		contract, err = pluginsdk.ModelInputContract()
	case "model-selection":
		contract, err = pluginsdk.ModelSelectionContract()
	case "research-artifact":
		contract, _, err = researchartifact.Contract()
	case "run-context":
		contract, err = pluginsdk.RunContextContract()
	case "run-maintenance":
		contract, err = runmaintenance.Contract()
	default:
		return fmt.Errorf("unknown contract %q", args[0])
	}
	if err != nil {
		return err
	}
	return contract.WriteDescriptor(os.Stdout)
}
