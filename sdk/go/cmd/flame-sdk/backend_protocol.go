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
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/frame/sdk/go/contractgen"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type backendProtocolConstants struct {
	ContractProtocol string `json:"contractProtocol"`
	PortableProtocol string `json:"portableProtocol"`
	NodeTarget       string `json:"nodeTarget"`
	UnitPrefix       string `json:"unitPrefix"`
	RuntimeImport    string `json:"runtimeImport"`
	HostImport       string `json:"hostImport"`
	ReceiptsExport   string `json:"receiptsExport"`
	ToolsExport      string `json:"toolsExport"`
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
		UnitPrefix:       string(backend.UnitID("")),
		RuntimeImport:    backend.RuntimeImport,
		HostImport:       backend.HostImport,
		ReceiptsExport:   backend.ReceiptsExport,
		ToolsExport:      backend.ToolsExport,
	}
	runtime, runtimeErr := protocol.RuntimeCapability()
	host, hostErr := backend.HostCapability()
	receipts, receiptsErr := pluginsdk.ReceiptsCapability()
	tools, toolsErr := pluginsdk.ToolsCapability()
	if err := errors.Join(runtimeErr, hostErr, receiptsErr, toolsErr); err != nil {
		return err
	}
	// Descriptors stay JSON text so TypeScript parses their numbers exactly.
	capabilities := map[string]string{}
	for name, capability := range map[string]frame.Capability{"runtime": runtime, "host": host, "receipts": receipts, "tools": tools} {
		encoded, err := framevalue.EncodeJSON(capability.Descriptor())
		if err != nil {
			return err
		}
		capabilities[name] = encoded.String()
	}
	data, err := json.Marshal(struct {
		Constants    backendProtocolConstants `json:"constants"`
		Capabilities map[string]string        `json:"capabilities"`
	}{constants, capabilities}, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return err
	}
	declarations, err := contractgen.TypeScriptDeclarations(tools)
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
