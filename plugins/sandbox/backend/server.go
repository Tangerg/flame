package main

import (
	"context"

	rpc "github.com/Tangerg/flame/plugins/sandbox/internal/contract"
	"github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/frame/sdk/go/sqlite"

	"github.com/Tangerg/scope/core/tool"
)

const (
	contribution    = "sandbox-operations"
	executeToolName = "execute"
)

const toolSummary = "Run throwaway shell scripts in an isolated directory without network access."

const executeDescription = "Run a shell script in a fresh, empty sandbox directory without network access.\n\n" +
	"Use this for short, self-contained experiments. Use shell for commands that need the workspace.\n\n" +
	"Each call starts in a new temporary directory. Writes stay there and the directory is removed afterwards. The user's home is hidden, but the script may read other local files. Only PATH and LANG are inherited.\n\n" +
	"The result has status, exit_code, stdout and stderr. status is timed_out when the script reaches timeout_millis. Long output is truncated, and output that is not UTF-8 is returned as base64."

func newUnit(db sqlite.Database, scratch string) (backend.Unit, error) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	execute := contracts.Execute.Method().Name()
	return backend.Unit{
		Name:          "sandbox",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			runner, err := newRunner(db, scratch, coreHome(setup.Runtime))
			if err != nil {
				return backend.Prepared{}, err
			}
			executeTool, err := pluginsdk.NewCommandTool(pluginsdk.ToolConfig{Name: executeToolName, Title: "Run a sandboxed script", Description: executeDescription}, pluginsdk.ToolCommand[wire.ExecuteInput, sandbox.Result]{
				Method: execute, DecodeReply: readOutcome,
				Execute: runner.execute,
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			executeCommand, err := contracts.Execute.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input wire.ExecuteInput) (sandbox.Result, error) {
				result, err := runner.execute(ctx, invocation, input)
				return result, pluginsdk.Refuse(err, classify)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			limits, err := contracts.Limits.ImplementQuery(func(context.Context, struct{}) (wire.Limits, error) {
				return runner.limits(), nil
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {executeCommand, limits}},
				ToolSummary:   toolSummary,
				Tools:         []tool.Tool{executeTool},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}
