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
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/httpguard"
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
	refusalAgentUnreachable  = "agent_unreachable"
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

// request sends one request to an agent. The receipt promises an outcome from
// here on, so the caller can no longer interrupt it.
func (c *connector) request(ctx context.Context, command frame.Invocation, operation string, send func(context.Context) (pluginstorage.CommandPlan[wire.Result], error)) (wire.Result, error) {
	return pluginstorage.Perform(ctx, c.db, command, nil, pluginstorage.External[wire.Result]{
		Run: func(ctx context.Context) (pluginstorage.CommandPlan[wire.Result], error) {
			calling, sent := httpguard.WithSendTrace(context.WithoutCancel(ctx))
			plan, err := send(calling)
			if err != nil {
				return plan, callFailure(operation, sent(), err)
			}
			return plan, nil
		},
	})
}

func (c *connector) send(ctx context.Context, command frame.Invocation, request wire.SendRequest) (wire.Result, error) {
	return pluginstorage.Once(ctx, c.db, command, func(ctx context.Context) (_ wire.Result, err error) {
		selected, err := c.admitSend(request)
		if err != nil {
			return wire.Result{}, err
		}
		client, endpoint, err := selected.discover(ctx)
		if ctx.Err() != nil {
			return wire.Result{}, errors.Join(err, frame.ContextError(ctx))
		}
		if err != nil {
			return wire.Result{}, &frame.Refusal{Code: refusalDiscoveryFailed, Message: "a2a: agent discovery or endpoint admission failed"}
		}
		defer func() { err = errors.Join(err, client.Destroy()) }()
		return c.request(ctx, command, "send", func(ctx context.Context) (pluginstorage.CommandPlan[wire.Result], error) {
			remote, err := client.SendMessage(ctx, &a2a.SendMessageRequest{
				Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(request.Message)),
				Config:  &a2a.SendMessageConfig{ReturnImmediately: true},
			})
			if err != nil {
				return pluginstorage.CommandPlan[wire.Result]{}, err
			}
			result, err := project(command.CommandID(), request.Agent, remote)
			if err != nil {
				return pluginstorage.CommandPlan[wire.Result]{}, unusableAnswer("message", err)
			}
			return pluginstorage.NewCommandPlan(result, func(ctx context.Context) error {
				if result.TaskID == "" {
					return nil
				}
				return c.bind(ctx, command.CommandID(), taskBinding{Agent: request.Agent, Authority: selected.authority, Endpoint: endpoint, TaskID: a2a.TaskID(result.TaskID), ContextID: result.ContextID})
			})
		})
	})
}

const maxMessageBytes = 64 << 10

func (c *connector) admitSend(request wire.SendRequest) (agent, error) {
	if len(request.Message) > maxMessageBytes || strings.TrimSpace(request.Message) == "" {
		return agent{}, invalidRequest()
	}
	selected, found := c.agents[request.Agent]
	if !found {
		return agent{}, &frame.Refusal{Code: refusalAgentUnconfigured, Message: "a2a: agent is not configured"}
	}
	return selected, nil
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

func (c *connector) cancel(ctx context.Context, command frame.Invocation, request wire.TaskRequest) (wire.Result, error) {
	return pluginstorage.Once(ctx, c.db, command, func(ctx context.Context) (_ wire.Result, err error) {
		binding, selected, err := c.binding(ctx, request.RequestID)
		if err != nil {
			return wire.Result{}, err
		}
		client, err := selected.connect(ctx, binding.Endpoint)
		if err != nil {
			return wire.Result{}, &frame.Refusal{Code: refusalEndpointRejected, Message: "a2a: original endpoint cannot be admitted"}
		}
		defer func() { err = errors.Join(err, client.Destroy()) }()
		return c.request(ctx, command, "cancel", func(ctx context.Context) (pluginstorage.CommandPlan[wire.Result], error) {
			task, err := client.CancelTask(ctx, &a2a.CancelTaskRequest{ID: binding.TaskID})
			if err != nil {
				return pluginstorage.CommandPlan[wire.Result]{}, err
			}
			result, err := binding.project(request.RequestID, task)
			if err != nil {
				return pluginstorage.CommandPlan[wire.Result]{}, unusableAnswer("cancellation", err)
			}
			return pluginstorage.NewCommandPlan(result, nil)
		})
	})
}

func (c *connector) bind(ctx context.Context, id string, binding taskBinding) error {
	data, err := json.Marshal(binding)
	if err != nil {
		return err
	}
	_, err = c.db.Executor(ctx).ExecContext(ctx, `INSERT INTO bindings(request_id,binding) VALUES(?,?)`, id, string(data))
	return err
}

func (c *connector) binding(ctx context.Context, id string) (taskBinding, agent, error) {
	if pluginsdk.CommandID(id).Validate() != nil {
		return taskBinding{}, agent{}, invalidRequest()
	}
	var raw string
	err := c.db.Read(ctx, func(reader sqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT binding FROM bindings WHERE request_id=?`, id).Scan(&raw)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return taskBinding{}, agent{}, &frame.Refusal{Code: refusalTaskUnavailable, Message: "a2a: original request has no confirmed remote task binding"}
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
		return taskBinding{}, agent{}, &frame.Refusal{Code: refusalAgentChanged, Message: "a2a: original agent authority is no longer configured"}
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

// callFailure tells apart what became of a request: the agent never received
// it, answered it with something of no use, or left it unanswered and may still
// act on it.
func callFailure(operation string, sent bool, cause error) error {
	if !sent {
		return &frame.Refusal{Code: refusalAgentUnreachable, Message: "a2a: the agent could not be reached and received nothing"}
	}
	if _, stated := errors.AsType[*pluginsdk.Unconfirmed](cause); stated {
		return cause
	}
	if answer, answered := errors.AsType[*a2a.Error](cause); answered {
		return &pluginsdk.Unconfirmed{Message: "a2a: the agent answered the " + operation + " request with an error: " + answer.Message}
	}
	return &pluginsdk.Unconfirmed{Message: "a2a: the agent received the " + operation + " request but did not answer; it may still act on it"}
}

func unusableAnswer(received string, cause error) error {
	return &pluginsdk.Unconfirmed{Message: "a2a: the agent received the " + received + ", but its answer is unusable: " + cause.Error()}
}

func invalidRequest() error {
	return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "a2a: invalid request"}
}
