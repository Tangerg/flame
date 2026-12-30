package main

import (
	"context"
	"path/filepath"

	rpc "github.com/Tangerg/flame/plugins/sandbox/internal/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	contribution    = "sandbox-operations"
	executeToolName = "sandbox_execute"
)

const toolSummary = "Run throwaway shell scripts in an isolated directory without network access."

const executeDescription = "Run a shell script in a fresh, empty sandbox directory without network access.\n\n" +
	"Use this for short, self-contained experiments. Use shell for commands that need the workspace.\n\n" +
	"Each call starts in a new temporary directory. Writes stay there and the directory is removed afterwards. The script can read only that directory and system files.\n\n" +
	"The result has status, exit_code, stdout and stderr. status is timed_out when the script reaches timeout_millis. Long output is truncated, and output that is not UTF-8 is returned as base64."

func newUnit(data string) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	scripts := runner{scratch: filepath.Join(data, "scratch")}
	execute, err := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: executeToolName, Title: "Run a sandboxed script", Description: executeDescription}, scripts.execute)
	if err != nil {
		return backend.Unit{}, err
	}
	limits, err := contracts.Limits.ImplementQuery(scripts.limits)
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {limits}},
				ToolSummary:   toolSummary,
				Tools:         []pluginsdk.Tool{execute},
			}, nil
		},
	}, nil
}
