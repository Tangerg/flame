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
	"Use it for experiments or untrusted code that must not touch the user's files or the network. Use shell to work in the workspace.\n\n" +
	"The directory is deleted after each call, so nothing carries over. The script runs with /bin/sh, can write only inside the directory and cannot see the user's home. HOME and TMPDIR point to the directory; only PATH and LANG are inherited.\n\n" +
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
			executeTool, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: executeToolName, Title: "Run a sandboxed script", Description: executeDescription}, func(ctx context.Context, _ wire.ExecuteInput) (sandbox.Result, error) {
				id, err := pluginsdk.ToolCommandID(ctx)
				if err != nil {
					return sandbox.Result{}, err
				}
				original, err := pluginsdk.ToolInput(ctx)
				if err != nil {
					return sandbox.Result{}, err
				}
				result, err := runner.execute(ctx, execute, id, original)
				return result, pluginsdk.RefusedToolFailure(err)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			executeCommand, err := contracts.Execute.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ wire.ExecuteInput) (sandbox.Result, error) {
				result, err := runner.execute(ctx, execute, invocation.CommandID(), invocation.Input())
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
				ToolReceipts: func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
					if request.Method != executeToolName {
						return pluginsdk.ToolReceipt{}, nil
					}
					request.Method = execute
					receipt, err := pluginstorage.ReadReceipt(ctx, db, request)
					if err != nil || !receipt.Found {
						return pluginsdk.ToolReceipt{}, err
					}
					result, err := readOutcome(receipt.Reply)
					return pluginsdk.ToolReceiptFrom(result, err, pluginsdk.RefusedToolFailure)
				},
				Receipts: pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}
