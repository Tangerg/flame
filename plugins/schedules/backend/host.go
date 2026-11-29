package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/background"
	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
)

type remoteRuns struct{ client *runtimeclient.Client }

func connectRunHost(ctx context.Context, ref pluginmcp.CallbackRef) (remoteRuns, func() error, error) {
	client, err := runtimeclient.ConnectCallback(ctx, ref)
	if err != nil {
		return remoteRuns{}, nil, err
	}
	return remoteRuns{client: client}, client.Close, nil
}

func (h remoteRuns) Namespace(ctx context.Context) (string, error) {
	discovery, err := h.client.Discover(ctx, protocol.CallOptions{})
	if err != nil {
		return "", err
	}
	return discovery.Capabilities.Limits.Idempotency.Namespace, nil
}

func (h remoteRuns) Admit(ctx context.Context, request schedule.RunRequest) error {
	execution := request.Execution()
	selection := execution.ModelSelection()
	start := protocol.StartRunRequest{
		NewSession: &protocol.RunSessionOpening{SessionID: request.SessionID().String(), RunID: request.RunID().String(), Title: execution.Title()},
		Input:      []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: execution.Instructions()}},
		Provider:   selection.Provider(), Model: selection.Model(), ReasoningEffort: selection.ReasoningEffort(),
	}
	if execution.ProjectID() != "" {
		start.NewSession.ProjectID = execution.ProjectID()
		title := execution.Title()
		if title == "" {
			title = request.ScheduleID()
		}
		start.Background = &protocol.BackgroundSource{
			ProjectID: execution.ProjectID(), Kind: background.Schedule, ID: request.ScheduleID(),
			Version: request.EventVersion(), Title: title,
		}
	}
	if execution.CWD() != "" {
		start.NewSession.Workspace = &protocol.WorkspaceRef{Path: execution.CWD()}
	}
	key := "schedules:run:" + request.RunID().String()
	namespace, err := h.Namespace(ctx)
	if err != nil {
		return err
	}
	options := protocol.RunCommandOptions{IdempotencyKey: key, IdempotencyNamespace: namespace}
	if start.Background != nil {
		options.RequestMeta.ClientCapabilities = &protocol.ClientCapabilities{
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion, protocol.InterruptApproval},
		}
	}
	acceptance, err := h.client.GetRunAcceptance(ctx, protocol.GetRunAcceptanceRequest{Namespace: namespace, Key: key, Operation: protocol.RunCommandStart, Request: &start}, protocol.CallOptions{RequestMeta: options.RequestMeta})
	if err != nil {
		return err
	}
	switch acceptance.Type {
	case protocol.RunAcceptanceAccepted, protocol.RunAcceptanceRetired:
		if acceptance.SessionID != request.SessionID().String() || acceptance.RunID != request.RunID().String() {
			return errors.New("schedules: Runtime acceptance differs from captured dispatch")
		}
		return nil
	case protocol.RunAcceptanceNotRecorded:
	default:
		return protocol.ErrInvalidResponse
	}
	observation, cancel := context.WithCancel(ctx)
	defer cancel()
	ack, _, err := h.client.StartRun(observation, start, options)
	if err != nil {
		return err
	}
	if ack.RunID != request.RunID().String() {
		return protocol.ErrInvalidResponse
	}
	return nil
}

func (h remoteRuns) Notify(ctx context.Context, contribution string) error {
	return h.client.NotifyPluginChange(ctx, protocol.PluginChangeNotice{Contribution: contribution}, protocol.CallOptions{})
}
