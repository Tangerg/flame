package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/a2a/internal/contract"
	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/tool"
)

const (
	listAgentsTool  = "list_agents"
	sendMessageTool = "send_message"
	getTaskTool     = "get_task"
	cancelTaskTool  = "cancel_task"
)

const serverInstructions = "Send messages to configured remote agents and track the tasks they run."

const (
	listAgentsDescription = "List the remote agents you can message, with their descriptions.\n\n" +
		"Use it to find the agent name for a2a_send_message. The user sets up these agents in the plugin's settings, and listing them does not contact them."

	sendMessageDescription = "Send a text message to a remote agent and return its reply or the task it starts.\n\n" +
		"The agent cannot see this conversation, and each call starts a new conversation with it, so put everything it needs in one message. You cannot answer a follow-up question on an earlier task.\n\n" +
		"The agent usually returns a task before the work is done. When the result has a taskId, follow it with a2a_get_task and stop it with a2a_cancel_task, passing the returned requestId. The agent's full response is in valueJson.\n\n" +
		"If the call fails, the agent may still have received the message; sending it again can start a duplicate task."

	getTaskDescription = "Get the current state and results of a task started with a2a_send_message.\n\n" +
		"Pass the requestId that a2a_send_message returned; this works only when that result had a taskId. The state field shows progress, and valueJson holds the task with the agent's latest status message and any results. Check again later until state is TASK_STATE_COMPLETED, TASK_STATE_FAILED, TASK_STATE_CANCELED or TASK_STATE_REJECTED.\n\n" +
		"TASK_STATE_INPUT_REQUIRED and TASK_STATE_AUTH_REQUIRED mean the agent is waiting for something these tools cannot send; tell the user. This only reads the task and never sends the message again."

	cancelTaskDescription = "Ask a remote agent to stop a task started with a2a_send_message.\n\n" +
		"Pass the requestId that a2a_send_message returned. The returned state shows whether the task was canceled; the agent may finish or refuse instead. If the call fails, check the task with a2a_get_task before trying again."
)

const capabilityExport = "remote-agents"

func newServer(connector *connector) (*sdk.Server, error) {
	if connector == nil {
		return nil, errors.New("a2a: connector is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.a2a", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	tools, err := connector.tools(contracts)
	if err != nil {
		return nil, err
	}
	if err := pluginsdk.RegisterTools(server, tools...); err != nil {
		return nil, err
	}
	if err := connector.registerMethods(backend, contracts); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return server, nil
}

func (c *connector) tools(contracts rpc.Contracts) ([]tool.Tool, error) {
	agents, err := tool.NewFunc(tool.FuncConfig{Name: listAgentsTool, Description: listAgentsDescription}, c.list)
	if err != nil {
		return nil, err
	}
	status, err := tool.NewFunc(tool.FuncConfig{Name: getTaskTool, Description: getTaskDescription}, c.statusTool)
	if err != nil {
		return nil, err
	}
	send, err := commandTool[wire.SendRequest](sendMessageTool, sendMessageDescription, contracts.Send.Name(), c.send)
	if err != nil {
		return nil, err
	}
	cancel, err := commandTool[wire.TaskRequest](cancelTaskTool, cancelTaskDescription, contracts.Cancel.Name(), c.cancel)
	if err != nil {
		return nil, err
	}
	return []tool.Tool{agents, send, status, cancel}, nil
}

func (c *connector) statusTool(ctx context.Context, input wire.TaskRequest) (wire.Result, error) {
	result, err := c.status(ctx, input)
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		return result, errors.Join(err, frame.ContextError(ctx))
	}
	kind := tool.FailureKindFailed
	if _, refused := errors.AsType[*framecall.Refusal](err); refused {
		kind = tool.FailureKindRejected
	}
	return result, tool.FailureFromCause(kind, err)
}

func (c *connector) registerMethods(backend *pluginmcp.Backend, contracts rpc.Contracts) error {
	receipts, err := pluginsdk.ToolReceiptQuery()
	if err != nil {
		return err
	}
	return errors.Join(
		pluginstorage.RegisterReceipts(backend, c.db),
		contracts.Agents.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[struct{}]) (wire.Agents, error) {
			return c.list(ctx, command.Input)
		}),
		contracts.Send.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.SendRequest]) (wire.Result, error) {
			input, err := command.RequestInput()
			if err != nil {
				return wire.Result{}, err
			}
			return c.send(ctx, contracts.Send.Name(), string(command.ID), input)
		}),
		contracts.Status.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.TaskRequest]) (wire.Result, error) {
			return c.status(ctx, command.Input)
		}),
		contracts.Cancel.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.TaskRequest]) (wire.Result, error) {
			input, err := command.RequestInput()
			if err != nil {
				return wire.Result{}, err
			}
			return c.cancel(ctx, contracts.Cancel.Name(), string(command.ID), input)
		}),
		receipts.RegisterServer(backend, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginsdk.ToolReceipt, error) {
			input := command.Input
			switch input.Method {
			case sendMessageTool:
				input.Method = contracts.Send.Name()
			case cancelTaskTool:
				input.Method = contracts.Cancel.Name()
			default:
				return pluginsdk.ToolReceipt{}, nil
			}
			return c.receipt(ctx, input)
		}),
		backend.BindCapability(capabilityExport, contracts.Capability),
	)
}

func commandTool[P any](name, description, method string, execute func(context.Context, string, string, framevalue.JSON) (wire.Result, error)) (tool.Tool, error) {
	return tool.NewFunc(tool.FuncConfig{Name: name, Description: description}, func(ctx context.Context, _ P) (wire.Result, error) {
		id, err := pluginsdk.ToolCommandID(ctx)
		if err != nil {
			return wire.Result{}, err
		}
		input, err := pluginmcp.RequestInput(ctx)
		if err != nil {
			return wire.Result{}, err
		}
		result, err := execute(ctx, method, id, input)
		return result, pluginsdk.RefusedToolFailure(err)
	})
}

func (c *connector) receipt(ctx context.Context, input pluginmcp.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	receipt, err := pluginstorage.ReadReceipt(ctx, c.db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	result, err := pluginmcp.DecodeReply[wire.Result](receipt.Reply)
	return pluginsdk.ToolReceiptFrom(result, err, pluginsdk.RefusedToolFailure)
}
