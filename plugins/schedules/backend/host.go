package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"

	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
)

type remoteRuns struct {
	client    *runtimeclient.Client
	namespace string
}

// connectRunHost binds the private database to the Runtime store that ctx's
// invocation reaches; dispatch runs under that same invocation.
func connectRunHost(ctx context.Context, db framesqlite.Database, runtime *runtimeclient.Client) (remoteRuns, error) {
	if runtime == nil {
		return remoteRuns{}, errors.New("schedules: an isolated package cannot start Runs")
	}
	discovery, err := runtime.Discover(ctx, protocol.CallOptions{})
	if err != nil {
		return remoteRuns{}, err
	}
	namespace := discovery.Capabilities.Limits.Idempotency.Namespace
	if err := pluginstorage.BindRuntimeTarget(ctx, db, namespace); err != nil {
		return remoteRuns{}, err
	}
	return remoteRuns{client: runtime, namespace: namespace}, nil
}

func (h remoteRuns) Admit(ctx context.Context, request schedule.RunRequest) error {
	execution := request.Execution()
	selection := execution.ModelSelection()
	start := protocol.StartRunRequest{
		NewSession: &protocol.RunSessionOpening{SessionID: request.SessionID().String(), RunID: request.RunID().String(), Title: execution.Title()},
		Input:      []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: execution.Instructions()}},
		Provider:   selection.Provider(), Model: selection.Model(), ReasoningEffort: selection.ReasoningEffort(),
	}
	if execution.ProjectID() != "" {
		start.NewSession.ProjectID = execution.ProjectID()
		title := execution.Title()
		if title == "" {
			title = request.ScheduleID()
		}
		start.Background = &protocol.BackgroundTrigger{BackgroundEvent: protocol.BackgroundEvent{
			ProjectID: execution.ProjectID(), Name: "schedule", ID: request.ScheduleID(),
			Version: request.EventVersion(), Title: title,
		}}
	}
	if execution.CWD() != "" {
		start.NewSession.Workspace = &protocol.WorkspaceRef{Path: execution.CWD()}
	}
	key := "schedules:run:" + request.RunID().String()
	options := protocol.CommandOptions{IdempotencyKey: key}
	if start.Background != nil {
		options.RequestMeta.ClientCapabilities = &protocol.ClientCapabilities{
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion, protocol.InterruptApproval},
		}
	}
	acceptance, err := h.client.GetRunAcceptance(ctx, protocol.GetRunAcceptanceRequest{Namespace: h.namespace, Key: key, Operation: protocol.RunCommandStart, Request: &start}, protocol.CallOptions{RequestMeta: options.RequestMeta})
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
