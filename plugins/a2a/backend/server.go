package main

import (
	"context"
	"errors"

	rpc "github.com/Tangerg/flame/plugins/a2a/internal/contract"
	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/tool"
)

const (
	listAgentsTool  = "list_agents"
	sendMessageTool = "send_message"
	getTaskTool     = "get_task"
	cancelTaskTool  = "cancel_task"
)

const toolSummary = "Message remote agents and track the tasks they run."

const (
	listAgentsDescription = "List the remote agents you can message.\n\n" +
		"The user configures these agents in settings. Listing does not contact them."

	sendMessageDescription = "Send a self-contained task or question to a remote agent.\n\n" +
		"Use a2a_list_agents to choose the recipient. Each call starts a new conversation. Include the goal, necessary context and expected result, and share only information the user has authorized. You cannot answer follow-up questions.\n\n" +
		"The result holds the agent's reply in value_json, or the task it started. Track a task with a2a_get_task and stop it with a2a_cancel_task, passing the returned request_id. If delivery is uncertain, avoid sending again. A second message can start duplicate work."

	getTaskDescription = "Check the status and results of a remote task started by a2a_send_message.\n\n" +
		"value_json holds the task with the agent's latest message and results. Check again later until state is TASK_STATE_COMPLETED, TASK_STATE_FAILED, TASK_STATE_CANCELED or TASK_STATE_REJECTED. TASK_STATE_INPUT_REQUIRED or TASK_STATE_AUTH_REQUIRED means the agent needs something these tools cannot send; tell the user."

	cancelTaskDescription = "Ask a remote agent to stop a task started by a2a_send_message.\n\n" +
		"The returned state shows whether the task stopped; the agent may finish or refuse instead. If the call fails, check the task with a2a_get_task before retrying."
)

const contribution = "remote-agents"

func newUnit(connector *connector) (backend.Unit, error) {
	if connector == nil {
		return backend.Unit{}, errors.New("a2a: connector is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	tools, err := connector.tools(contracts)
	if err != nil {
		return backend.Unit{}, err
	}
	methods, err := connector.implementMethods(contracts)
	if err != nil {
		return backend.Unit{}, err
	}
	send, cancel := contracts.Send.Method().Name(), contracts.Cancel.Method().Name()
	return backend.Unit{
		Name:          "a2a",
		Contributions: map[string]*plugincontract.Capability{contribution: contracts.Capability},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: methods},
				ToolSummary:   toolSummary,
				Tools:         tools,
				ToolReceipts: func(ctx context.Context, input pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
					switch input.Method {
					case sendMessageTool:
						input.Method = send
					case cancelTaskTool:
						input.Method = cancel
					default:
						return pluginsdk.ToolReceipt{}, nil
					}
					return connector.receipt(ctx, input)
				},
				Receipts: pluginstorage.Receipts(connector.db),
			}, nil
		},
	}, nil
}

func (c *connector) tools(contracts rpc.Contracts) ([]tool.Tool, error) {
	agents, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: listAgentsTool, Title: "List remote agents", Description: listAgentsDescription}, c.list)
	if err != nil {
		return nil, err
	}
	status, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: getTaskTool, Title: "Check a remote task", Description: getTaskDescription}, c.statusTool)
	if err != nil {
		return nil, err
	}
	send, err := commandTool[wire.SendRequest](pluginsdk.ToolConfig{Name: sendMessageTool, Title: "Message a remote agent", Description: sendMessageDescription}, contracts.Send.Method().Name(), c.send)
	if err != nil {
		return nil, err
	}
	cancel, err := commandTool[wire.TaskRequest](pluginsdk.ToolConfig{Name: cancelTaskTool, Title: "Cancel a remote task", Description: cancelTaskDescription}, contracts.Cancel.Method().Name(), c.cancel)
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
	if _, refused := errors.AsType[*frame.Refusal](err); refused {
		kind = tool.FailureKindRejected
	}
	return result, tool.FailureFromCause(kind, err)
}

func (c *connector) implementMethods(contracts rpc.Contracts) ([]frame.Implementation, error) {
	agents, err := contracts.Agents.ImplementQuery(c.list)
	if err != nil {
		return nil, err
	}
	status, err := contracts.Status.ImplementQuery(c.status)
	if err != nil {
		return nil, err
	}
	send, err := contracts.Send.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ wire.SendRequest) (wire.Result, error) {
		return c.send(ctx, invocation.Member(), invocation.CommandID(), invocation.Input())
	})
	if err != nil {
		return nil, err
	}
	cancel, err := contracts.Cancel.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ wire.TaskRequest) (wire.Result, error) {
		return c.cancel(ctx, invocation.Member(), invocation.CommandID(), invocation.Input())
	})
	if err != nil {
		return nil, err
	}
	return []frame.Implementation{agents, status, send, cancel}, nil
}

func commandTool[P any](config pluginsdk.ToolConfig, method string, execute func(context.Context, string, string, framevalue.JSON) (wire.Result, error)) (tool.Tool, error) {
	return pluginsdk.NewTool(config, func(ctx context.Context, _ P) (wire.Result, error) {
		id, err := pluginsdk.ToolCommandID(ctx)
		if err != nil {
			return wire.Result{}, err
		}
		input, err := pluginsdk.ToolInput(ctx)
		if err != nil {
			return wire.Result{}, err
		}
		result, err := execute(ctx, method, id, input)
		return result, pluginsdk.RefusedToolFailure(err)
	})
}

func (c *connector) receipt(ctx context.Context, input pluginsdk.ReceiptRequest) (pluginsdk.ToolReceipt, error) {
	receipt, err := pluginstorage.ReadReceipt(ctx, c.db, input)
	if err != nil || !receipt.Found {
		return pluginsdk.ToolReceipt{}, err
	}
	result, err := pluginsdk.DecodeReply[wire.Result](receipt.Reply)
	return pluginsdk.ToolReceiptFrom(result, err, pluginsdk.RefusedToolFailure)
}
