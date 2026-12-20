package main

import (
	"context"
	"errors"
	"iter"

	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type runHost struct {
	client *runtimeclient.Client
	source protocol.Source
}

func (h *runHost) Namespace(ctx context.Context) (string, error) {
	discovery, err := h.client.Discover(ctx, protocol.CallOptions{})
	if err != nil {
		return "", err
	}
	return discovery.Scope, nil
}

func (h *runHost) Watch(ctx context.Context, generation string, trigger filewatch.Trigger) (iter.Seq2[protocol.RuntimeEvent, error], error) {
	draft := trigger.Draft()
	workspace, err := h.client.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorRoot, RootID: draft.WorkspaceID}}, protocol.CallOptions{})
	if err != nil {
		return nil, err
	}
	if workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath != draft.Workspace {
		return nil, errors.New("filewatch: configure an available canonical workspace from workspaces.resolve")
	}
	if draft.TargetSessionID != "" {
		if _, err := h.checkTarget(ctx, draft.TargetSessionID, draft.WorkspaceID, draft.ProjectID); err != nil {
			return nil, err
		}
	}
	_, events, err := h.client.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{
		Topics:  []protocol.RuntimeTopic{protocol.TopicFilesChanged},
		Watches: []protocol.WatchSpec{{WatchID: generation, Workspace: protocol.WorkspaceRef{Path: draft.Workspace}, Paths: draft.Paths}},
	}, protocol.SubscriptionOptions{})
	return events, err
}

func (h *runHost) checkTarget(ctx context.Context, id, workspaceID, projectID string) (*protocol.SessionInfo, error) {
	session, err := h.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: id}, protocol.CallOptions{})
	if err != nil {
		return nil, err
	}
	if session.ID != id || session.WorkspaceID != workspaceID {
		return nil, errors.New("filewatch: the target Session must own the watched workspace")
	}
	if projectID != "" && session.ProjectID != projectID {
		return nil, errors.New("filewatch: the target Session must belong to the configured Project")
	}
	return session, nil
}

func (h *runHost) Admit(ctx context.Context, namespace string, observation filewatch.Observation) (filewatch.Destination, error) {
	capture := observation.Capture()
	trigger := capture.Trigger
	options := protocol.CommandOptions{IdempotencyKey: "filewatch:observation:" + capture.Invocation.ID, IdempotencyNamespace: namespace}
	if trigger.ProjectID != "" {
		options.RequestMeta.ClientCapabilities = &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion, protocol.InterruptApproval}}
	}
	destination, err := h.client.StartCaptured(ctx, options, func() (protocol.StartRunRequest, error) {
		var start protocol.StartRunRequest
		input, err := observation.Input()
		if err != nil {
			return start, err
		}
		start.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: input}}
		if trigger.ProjectID != "" {
			start.Trigger = &protocol.Trigger{Title: trigger.Title, TriggerRef: protocol.TriggerRef{Source: h.source, ProjectID: trigger.ProjectID, Event: "filewatch", OccurrenceID: capture.Generation, OccurrenceVersion: capture.Invocation.ID}}
		}
		if trigger.TargetSessionID != "" {
			target, err := h.checkTarget(ctx, trigger.TargetSessionID, trigger.WorkspaceID, trigger.ProjectID)
			if err != nil {
				return start, err
			}
			action := target.Current.Start
			if !action.Allowed || action.Condition == nil {
				return start, protocol.ErrSessionBusy
			}
			start.Target = protocol.StartTarget{Kind: protocol.StartExisting, SessionID: target.ID, HistoryID: target.HistoryID, Condition: action.Condition.Token}
		} else {
			start.Target = protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{Title: trigger.Title, ProjectID: trigger.ProjectID, WorkspaceID: trigger.WorkspaceID}}
			if trigger.Model != "" {
				start.Options = &protocol.RunOptions{Model: &protocol.SessionModel{Provider: trigger.Provider, Model: trigger.Model, ReasoningEffort: trigger.ReasoningEffort}}
			}
		}
		return start, nil
	})
	if err != nil {
		return filewatch.Destination{}, err
	}
	return filewatch.Destination{SessionID: destination.SessionID, RunID: destination.RunID}, nil
}

func (h *runHost) Notify(ctx context.Context, contribution string) error {
	return h.client.NotifyPluginChange(ctx, protocol.PluginChangeNotice{Contribution: contribution}, protocol.CallOptions{})
}
