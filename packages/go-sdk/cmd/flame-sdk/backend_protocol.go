package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"

	"github.com/Tangerg/frame/sdk/go/process"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type backendProtocolConstants struct {
	MaximumFrameBytes   int    `json:"maximumFrameBytes"`
	DeclarationPattern  string `json:"declarationPattern"`
	InstallationPattern string `json:"installationPattern"`
	NodeTarget          string `json:"nodeTarget"`
	ToolCommandPrefix   string `json:"toolCommandPrefix"`
}

func runBackendProtocol(args []string) error {
	flags := flag.NewFlagSet("flame-sdk backend-protocol", flag.ContinueOnError)
	nodeRelease := flags.String("node-release", "", "managed Node release manifest")
	out := flags.String("out", "", "protocol JSON output file")
	mcpOut := flags.String("mcp-out", "", "MCP backend protocol JSON output file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *nodeRelease == "" || *out == "" || *mcpOut == "" {
		return fmt.Errorf("node-release, out and mcp-out are required")
	}
	if err := generateBackendProtocol(*nodeRelease, *out); err != nil {
		return err
	}
	mcpProtocol, err := pluginmcp.ProtocolJSON()
	if err != nil {
		return err
	}
	return writeProjection(*mcpOut, mcpProtocol)
}

func generateBackendProtocol(nodeReleasePath, output string) error {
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
		MaximumFrameBytes:   process.MaxFrameBytes(),
		DeclarationPattern:  identity.DeclarationIDPattern,
		InstallationPattern: identity.InstallationIDPattern(),
		NodeTarget:          "node" + strings.Split(node.Version, ".")[0],
		ToolCommandPrefix:   pluginsdk.ToolCommandPrefix,
	}
	toolReceipt, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return err
	}
	toolReceiptJSON, err := framevalue.EncodeJSON(toolReceipt.Descriptor())
	if err != nil {
		return err
	}
	data, err := json.Marshal(struct {
		Constants   backendProtocolConstants `json:"constants"`
		ToolReceipt string                   `json:"toolReceipt"`
	}{constants, toolReceiptJSON.String()}, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return err
	}
	return writeProjection(output, append(data, '\n'))
}

func writeProjection(output string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(output), filesystem.SharedDirectoryMode); err != nil {
		return err
	}
	return os.WriteFile(output, data, filesystem.SharedFileMode)
}
