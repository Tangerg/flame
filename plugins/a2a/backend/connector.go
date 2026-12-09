package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/a2aproject/a2a-go/v2/a2a"
)

type connector struct {
	db     sqlite.Database
	agents map[string]agent
}

type taskBinding struct {
	Agent     string             `json:"agent"`
	Authority framevalue.Digest  `json:"authority"`
	Endpoint  a2a.AgentInterface `json:"endpoint"`
	TaskID    a2a.TaskID         `json:"taskId"`
	ContextID string             `json:"contextId"`
}

const (
	refusalAgentChanged      = "agent_changed"
	refusalAgentUnconfigured = "agent_unconfigured"
	refusalDiscoveryFailed   = "discovery_failed"
	refusalEndpointRejected  = "endpoint_rejected"
	refusalTaskUnavailable   = "task_unavailable"
)

func openConnector(ctx context.Context, path string, specs []agentSpec) (*connector, error) {
	agents, err := configureAgents(specs)
	if err != nil {
		return nil, err
	}
	db, err := sqlite.OpenSchema(ctx, path, []string{
		pluginstorage.CommandsSchema,
		`CREATE TABLE IF NOT EXISTS bindings (request_id TEXT PRIMARY KEY REFERENCES commands(id), binding TEXT NOT NULL CHECK(json_valid(binding)))`,
	})
	if err != nil {
		return nil, err
	}
	return &connector{db: db, agents: agents}, nil
}

func (c *connector) list(context.Context, struct{}) (wire.Agents, error) {
	result := wire.Agents{Agents: make([]wire.Agent, 0, len(c.agents))}
	for _, name := range slices.Sorted(maps.Keys(c.agents)) {
		result.Agents = append(result.Agents, c.agents[name].info)
	}
	return result, nil
}

func (c *connector) send(ctx context.Context, method, id string, input framevalue.JSON) (_ wire.Result, err error) {
	previous, retained, reply, err := pluginstorage.ResumeCommand(ctx, c.db, method, id)
	if err == nil {
		if retained.String() != input.String() {
			return wire.Result{}, framecall.ErrConflict
		}
		if previous != nil {
			return wire.Result{}, pluginstorage.ErrCommandUnconfirmed
		}
		return pluginmcp.DecodeReply[wire.Result](reply)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return wire.Result{}, err
	}
	request, selected, err := c.admitSend(input)
	if err != nil {
		return c.refuseSend(ctx, method, id, input, err)
	}
	client, endpoint, err := selected.discover(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return wire.Result{}, errors.Join(err, frame.ContextError(ctx))
		}
		return c.refuseSend(ctx, method, id, input, &framecall.Refusal{Code: refusalDiscoveryFailed, Message: "a2a: agent discovery or endpoint admission failed"})
	}
	defer func() { err = errors.Join(err, client.Destroy()) }()
	message := &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(request.Message)),
		Config:  &a2a.SendMessageConfig{ReturnImmediately: true},
	}
	prepared, reply, err := pluginstorage.AdmitCommand(ctx, c.db, method, id, input, nil)
	if err != nil {
		return wire.Result{}, err
	}
	if prepared == nil {
		return pluginmcp.DecodeReply[wire.Result](reply)
	}
	if !prepared.NewlyAdmitted() {
		return wire.Result{}, pluginstorage.ErrCommandUnconfirmed
	}
	remote, err := client.SendMessage(ctx, message)
	if err != nil {
		return wire.Result{}, &remoteError{operation: "send", cause: err}
	}
	result, err := project(id, request.Agent, remote)
	if err != nil {
		return wire.Result{}, err
	}
	encoded, err := pluginmcp.EncodeReply(result, nil, nil)
	if err != nil {
		return wire.Result{}, err
	}
	err = prepared.SettleExternal(ctx, encoded.Bytes(), func(ctx context.Context) error {
		if result.TaskID == "" {
			return nil
		}
		binding := taskBinding{Agent: request.Agent, Authority: selected.authority, Endpoint: endpoint, TaskID: a2a.TaskID(result.TaskID), ContextID: result.ContextID}
		data, err := json.Marshal(binding)
		if err != nil {
			return err
		}
		_, err = c.db.Executor(ctx).ExecContext(ctx, `INSERT INTO bindings(request_id,binding) VALUES(?,?)`, id, string(data))
		return err
	})
	return result, err
}

func (c *connector) refuseSend(ctx context.Context, method, id string, input framevalue.JSON, cause error) (wire.Result, error) {
	return pluginstorage.Command(ctx, c.db, method, id, input, nil, func(context.Context, wire.SendRequest) (pluginstorage.CommandPlan[wire.Result], error) {
		return pluginstorage.CommandPlan[wire.Result]{}, cause
	})
}

const maxMessageBytes = 64 << 10

func (c *connector) admitSend(input framevalue.JSON) (wire.SendRequest, agent, error) {
	request, err := pluginsdk.DecodeInput[wire.SendRequest](input)
	if err != nil {
		return wire.SendRequest{}, agent{}, invalidRequest()
	}
	if len(request.Message) > maxMessageBytes || strings.TrimSpace(request.Message) == "" {
		return wire.SendRequest{}, agent{}, invalidRequest()
	}
	selected, found := c.agents[request.Agent]
	if !found {
		return wire.SendRequest{}, agent{}, &framecall.Refusal{Code: refusalAgentUnconfigured, Message: "a2a: agent is not configured"}
	}
	return request, selected, nil
}

func (c *connector) status(ctx context.Context, request wire.TaskRequest) (_ wire.Result, err error) {
	binding, selected, err := c.binding(ctx, request.RequestID)
	if err != nil {
		return wire.Result{}, err
	}
	client, err := selected.connect(ctx, binding.Endpoint)
	if err != nil {
		return wire.Result{}, err
	}
	defer func() { err = errors.Join(err, client.Destroy()) }()
	task, err := client.GetTask(ctx, &a2a.GetTaskRequest{ID: binding.TaskID, HistoryLength: new(0)})
	if err != nil {
		return wire.Result{}, &remoteError{operation: "status", cause: err}
	}
	return binding.project(request.RequestID, task)
}

func (c *connector) cancel(ctx context.Context, method, id string, input framevalue.JSON) (_ wire.Result, err error) {
	prepared, reply, err := pluginstorage.AdmitCommand(ctx, c.db, method, id, input, nil)
	if err != nil {
		return wire.Result{}, err
	}
	if prepared == nil {
		return pluginmcp.DecodeReply[wire.Result](reply)
	}
	if !prepared.NewlyAdmitted() {
		return wire.Result{}, pluginstorage.ErrCommandUnconfirmed
	}
	request, err := pluginsdk.DecodeInput[wire.TaskRequest](input)
	if err != nil {
		return complete(ctx, prepared, wire.Result{}, invalidRequest())
	}
	binding, selected, err := c.binding(ctx, request.RequestID)
	if err != nil {
		return complete(ctx, prepared, wire.Result{}, err)
	}
	client, err := selected.connect(ctx, binding.Endpoint)
	if err != nil {
		return complete(ctx, prepared, wire.Result{}, &framecall.Refusal{Code: refusalEndpointRejected, Message: "a2a: original endpoint cannot be admitted"})
	}
	defer func() { err = errors.Join(err, client.Destroy()) }()
	task, err := client.CancelTask(ctx, &a2a.CancelTaskRequest{ID: binding.TaskID})
	if err != nil {
		return wire.Result{}, &remoteError{operation: "cancel", cause: err}
	}
	result, err := binding.project(request.RequestID, task)
	if err != nil {
		return wire.Result{}, err
	}
	return complete(ctx, prepared, result, nil)
}

func (c *connector) binding(ctx context.Context, id string) (taskBinding, agent, error) {
	if pluginmcp.CommandID(id).Validate() != nil {
		return taskBinding{}, agent{}, invalidRequest()
	}
	var raw string
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT binding FROM bindings WHERE request_id=?`, id).Scan(&raw)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return taskBinding{}, agent{}, &framecall.Refusal{Code: refusalTaskUnavailable, Message: "a2a: original request has no confirmed remote task binding"}
	}
	if err != nil {
		return taskBinding{}, agent{}, err
	}
	var binding taskBinding
	if err := json.Unmarshal([]byte(raw), &binding, json.RejectUnknownMembers(true)); err != nil {
		return taskBinding{}, agent{}, err
	}
	if binding.TaskID == "" || binding.ContextID == "" || binding.Authority.Validate() != nil {
		return taskBinding{}, agent{}, errors.New("a2a: invalid stored task binding")
	}
	selected, found := c.agents[binding.Agent]
	if !found || selected.authority != binding.Authority {
		return taskBinding{}, agent{}, &framecall.Refusal{Code: refusalAgentChanged, Message: "a2a: original agent authority is no longer configured"}
	}
	return binding, selected, nil
}

func (b taskBinding) project(id string, task *a2a.Task) (wire.Result, error) {
	if task == nil || task.ID != b.TaskID || task.ContextID != b.ContextID {
		return wire.Result{}, errors.New("a2a: response differs from the original task identity")
	}
	return project(id, b.Agent, task)
}

func project(id, agent string, remote a2a.SendMessageResult) (wire.Result, error) {
	result := wire.Result{RequestID: id, Agent: agent}
	switch value := remote.(type) {
	case *a2a.Task:
		if value == nil || value.ID == "" || value.ContextID == "" {
			return wire.Result{}, errors.New("a2a: response has no remote task identity")
		}
		result.Kind, result.TaskID, result.ContextID, result.State = "task", string(value.ID), value.ContextID, value.Status.State.String()
	case *a2a.Message:
		if value == nil || value.ID == "" {
			return wire.Result{}, errors.New("a2a: response has no remote message identity")
		}
		result.Kind, result.TaskID, result.ContextID = "message", string(value.TaskID), value.ContextID
		if result.TaskID != "" && result.ContextID == "" {
			return wire.Result{}, errors.New("a2a: message has no task context identity")
		}
	default:
		return wire.Result{}, errors.New("a2a: response is neither a task nor a message")
	}
	data, err := json.Marshal(remote)
	if err != nil {
		return wire.Result{}, err
	}
	if len(data) > maxResponseBytes {
		return wire.Result{}, errResponseLimit
	}
	result.ValueJSON = string(data)
	return result, nil
}

func complete(ctx context.Context, prepared *pluginstorage.PreparedCommand, result wire.Result, operationErr error) (wire.Result, error) {
	encoded, err := pluginmcp.EncodeReply(result, operationErr, nil)
	if err != nil {
		return wire.Result{}, err
	}
	if err := prepared.SettleExternal(ctx, encoded.Bytes(), nil); err != nil {
		return wire.Result{}, err
	}
	return pluginmcp.DecodeReply[wire.Result](encoded.Bytes())
}

func invalidRequest() error {
	return &framecall.Refusal{Code: pluginmcp.InvalidInputCode, Message: "a2a: invalid request"}
}

