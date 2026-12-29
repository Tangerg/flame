package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/process"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/frame/sdk/go/contractgen"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type backendProtocolConstants struct {
	ContractProtocol string `json:"contractProtocol"`
	PortableProtocol string `json:"portableProtocol"`
	NodeTarget       string `json:"nodeTarget"`
	UnitID           string `json:"unitId"`
	HostImport       string `json:"hostImport"`
	ReceiptsExport   string `json:"receiptsExport"`
	ToolsExport      string `json:"toolsExport"`
	FailedCode       string `json:"failedCode"`
	NameVariable     string `json:"nameVariable"`
	RootVariable     string `json:"rootVariable"`
	DataVariable     string `json:"dataVariable"`
}

func runBackendProtocol(args []string) error {
	flags := flag.NewFlagSet("flame-sdk backend-protocol", flag.ContinueOnError)
	nodeRelease := flags.String("node-release", "", "managed Node release manifest")
	directory := flags.String("directory", "", "backend protocol and Tool declarations output directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *nodeRelease == "" || *directory == "" {
		return fmt.Errorf("node-release and directory are required")
	}
	return generateBackendProtocol(*nodeRelease, *directory)
}

// generateBackendProtocol projects the Go-owned backend unit shape so a
// TypeScript backend declares the same imports and exports Runtime plans.
func generateBackendProtocol(nodeReleasePath, directory string) error {
	nodeRelease, err := os.ReadFile(nodeReleasePath)
	if err != nil {
		return err
	}
	var node struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(nodeRelease, &node); err != nil {
		return err
	}
	if node.Version == "" {
		return fmt.Errorf("node distribution version is required")
	}
	constants := backendProtocolConstants{
		ContractProtocol: plugincontract.Protocol,
		PortableProtocol: frame.CapabilityProtocol,
		NodeTarget:       "node" + strings.Split(node.Version, ".")[0],
		UnitID:           string(backend.UnitID),
		HostImport:       backend.HostImport,
		ReceiptsExport:   backend.ReceiptsExport,
		ToolsExport:      backend.ToolsExport,
		FailedCode:       pluginsdk.FailedCode,
		NameVariable:     process.NameVariable,
		RootVariable:     process.RootVariable,
		DataVariable:     process.DataVariable,
	}
	imports, importErr := backend.FixedImports()
	exports, exportErr := backend.FixedExports()
	if err := errors.Join(importErr, exportErr); err != nil {
		return err
	}
	inputs, err := descriptors(imports)
	if err != nil {
		return err
	}
	outputs, err := descriptors(exports)
	if err != nil {
		return err
	}
	data, err := json.Marshal(struct {
		Constants backendProtocolConstants `json:"constants"`
		Imports   map[string]string        `json:"imports"`
		Exports   map[string]string        `json:"exports"`
	}{constants, inputs, outputs}, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return err
	}
	declarations, err := contractgen.TypeScriptDeclarations(exports[backend.ToolsExport])
	if err != nil {
		return err
	}
	if err := writeProjection(filepath.Join(directory, "protocol.generated.json"), append(data, '\n')); err != nil {
		return err
	}
	return writeProjection(filepath.Join(directory, "tools.generated.ts"), declarations)
}

func writeProjection(output string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(output), filesystem.SharedDirectoryMode); err != nil {
		return err
	}
	return os.WriteFile(output, data, filesystem.SharedFileMode)
}

// Descriptors stay JSON text so TypeScript parses their numbers exactly.
func descriptors(contracts map[string]frame.Capability) (map[string]string, error) {
	values := make(map[string]string, len(contracts))
	for name, contract := range contracts {
		encoded, err := framevalue.EncodeJSON(contract.Descriptor())
		if err != nil {
			return nil, err
		}
		values[name] = encoded.String()
	}
	return values, nil
}
