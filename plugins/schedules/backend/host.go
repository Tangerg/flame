package main

import (
	"cmp"
	"context"
	"errors"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"

	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

type remoteRuns struct {
	client    *runtimeclient.Client
	namespace string
	source    protocol.Source
}

// connectRunHost binds the private database to the Runtime store that ctx's
// invocation reaches; dispatch runs under that same invocation.
func connectRunHost(ctx context.Context, db framesqlite.Database, runtime *runtimeclient.Client, source protocol.Source) (remoteRuns, error) {
	if runtime == nil {
		return remoteRuns{}, errors.New("schedules: an isolated package cannot start Runs")
	}
	discovery, err := runtime.Discover(ctx, protocol.CallOptions{})
	if err != nil {
		return remoteRuns{}, err
	}
	namespace := discovery.Scope
	if err := pluginstorage.BindRuntimeTarget(ctx, db, namespace); err != nil {
		return remoteRuns{}, err
	}
	return remoteRuns{client: runtime, namespace: namespace, source: source}, nil
}

func (h remoteRuns) ResolveWorkspace(ctx context.Context, path string) (string, string, error) {
	if h.client == nil {
		return "", "", errors.New("schedules: workspace selection requires a connected runtime")
	}
	workspace, err := h.client.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: path}}, protocol.CallOptions{})
	if err != nil {
		return "", "", err
	}
	if workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath == "" {
		return "", "", errors.New("schedules: host workspace is unavailable")
	}
	return workspace.ID, workspace.Root.HostPath, nil
}

func (h remoteRuns) admit(ctx context.Context, request schedule.RunRequest) (schedule.RunReference, error) {
	execution := request.Execution()
	key := "schedules:" + identity.DigestStrings(request.Invocation().Target.Reference, request.ScheduleID(), request.EventVersion()).String()
	options := protocol.CommandOptions{IdempotencyKey: key, IdempotencyNamespace: h.namespace}
	if execution.ProjectID() != "" {
		options.RequestMeta.ClientCapabilities = &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion, protocol.InterruptApproval}}
	}
	destination, err := h.client.StartCaptured(ctx, options, func() (protocol.StartRunRequest, error) {
		start := protocol.StartRunRequest{
			Target: protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{ProjectID: execution.ProjectID(), Title: execution.Title(), WorkspaceID: execution.WorkspaceID()}},
			Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: execution.Instructions()}},
		}
		if choice := execution.ModelSelection(); choice.Model() != "" {
			start.Options = &protocol.RunOptions{Model: &protocol.SessionModel{Provider: choice.Provider(), Model: choice.Model(), ReasoningEffort: choice.ReasoningEffort()}}
		}
		if execution.ProjectID() != "" {
			start.Trigger = &protocol.Trigger{Title: cmp.Or(execution.Title(), request.ScheduleID()), TriggerRef: protocol.TriggerRef{
				ProjectID: execution.ProjectID(), Source: h.source, Event: "schedule", OccurrenceID: request.ScheduleID(), OccurrenceVersion: request.EventVersion(),
			}}
		}
		return start, nil
	})
	if err != nil {
		return schedule.RunReference{}, err
	}
	return schedule.RunReference{SessionID: destination.SessionID.String(), RunID: destination.RunID.String()}, nil
}

func (h remoteRuns) Notify(ctx context.Context, contribution string) error {
	return h.client.NotifyPluginChange(ctx, protocol.PluginChangeNotice{Contribution: contribution}, protocol.CallOptions{})
}
