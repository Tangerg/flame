package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/sandbox/internal/contract"
	"github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"

	"github.com/Tangerg/scope/core/tool"
)

const executeTool = "execute"

const serverInstructions = "Run throwaway shell scripts in an isolated directory without network access."

const executeDescription = "Run a shell script in a new, empty sandbox directory without network access.\n\n" +
	"Use it to try out commands or code that should not touch the user's files or reach the network, such as an untrusted snippet or a quick experiment. To work in the user's workspace, use shell instead.\n\n" +
	"Each call starts in a fresh empty directory that is deleted when the script ends, so nothing carries over between calls; create any files the script needs within it. The script runs with /bin/sh, can write only inside that directory and can run system programs, but the user's home directory is hidden. Only PATH and LANG are kept from the user's environment, and HOME and TMPDIR point to the sandbox directory.\n\n" +
	"The result has the exit code, stdout and stderr, and status timed_out if the script was stopped at timeoutMillis. Long output is truncated, and output that is not valid UTF-8 is returned as base64."

func newServer(runner *runner) (*sdk.Server, error) {
	if runner == nil {
		return nil, errors.New("sandbox: execution owner is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.sandbox", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	execute, err := tool.NewFunc(tool.FuncConfig{Name: executeTool, Description: executeDescription}, func(ctx context.Context, _ wire.ExecuteInput) (sandbox.Result, error) {
		id, err := pluginsdk.ToolCommandID(ctx)
		if err != nil {
			return sandbox.Result{}, err
		}
		original, err := pluginmcp.RequestInput(ctx)
		if err != nil {
			return sandbox.Result{}, err
		}
		result, err := runner.execute(ctx, contracts.Execute.Name(), id, original)
		return result, pluginsdk.RefusedToolFailure(err)
	})
	if err != nil {
		return nil, err
	}
	if err := pluginsdk.RegisterTools(server, execute); err != nil {
		return nil, err
	}
	toolReceipts, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return nil, err
	}
	if err := errors.Join(
		pluginstorage.RegisterReceipts(backend, runner.db),
		contracts.Execute.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ExecuteInput]) (sandbox.Result, error) {
			original, err := command.RequestInput()
			if err != nil {
				return sandbox.Result{}, err
			}
			return runner.execute(ctx, contracts.Execute.Name(), string(command.ID), original)
		}),
		contracts.Limits.RegisterServer(backend, classify, func(context.Context, *sdk.ServerSession, pluginmcp.Command[struct{}]) (wire.Limits, error) {
			return runner.limits(), nil
		}),
		toolReceipts.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginsdk.ToolReceipt, error) {
			input := command.Input
			if input.Method != executeTool {
				return pluginsdk.ToolReceipt{}, nil
			}
			input.Method = contracts.Execute.Name()
			receipt, err := pluginstorage.ReadReceipt(ctx, runner.db, input)
			if err != nil || !receipt.Found {
				return pluginsdk.ToolReceipt{}, err
			}
			result, err := readOutcome(receipt.Reply)
			return pluginsdk.ToolReceiptFrom(result, err, pluginsdk.RefusedToolFailure)
		}),
		backend.BindCapability("sandbox", contracts.Capability),
	); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return server, nil
}
