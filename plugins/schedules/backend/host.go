package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

type remoteRuns struct {
	client *runtimeclient.Client
	scope  string
	source protocol.Source
}

// connectRunHost binds the private database to the Runtime store that ctx's
// invocation reaches; dispatch runs under that same invocation.
func connectRunHost(ctx context.Context, db framesqlite.Database, runtime *runtimeclient.Client, source protocol.Source) (remoteRuns, error) {
	if runtime == nil {
		return remoteRuns{}, errors.New("schedules: an isolated package cannot start Runs")
	}
	discovery, err := runtime.Discover(ctx)
	if err != nil {
		return remoteRuns{}, err
	}
	if err := pluginstorage.BindRuntimeTarget(ctx, db, discovery.Store); err != nil {
		return remoteRuns{}, err
	}
	return remoteRuns{client: runtime, scope: discovery.Scope, source: source}, nil
}

func (h remoteRuns) ResolveWorkspace(ctx context.Context, path string) (string, string, error) {
	if h.client == nil {
		return "", "", errors.New("schedules: workspace selection requires a connected runtime")
	}
	workspace, err := h.client.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorHostPath, Path: path}})
	if err != nil {
		return "", "", err
	}
	if workspace.State != protocol.WorkspaceReady || workspace.Root.HostPath == "" {
		return "", "", errors.New("schedules: host workspace is unavailable")
	}
	return workspace.ID, workspace.Root.HostPath, nil
}

func (h remoteRuns) admit(ctx context.Context, request schedule.RunRequest) (schedule.RunReference, error) {
	if request.Scope() != h.scope {
		return schedule.RunReference{}, protocol.ErrScopeMismatch
	}
	execution := request.Execution()
	key := identity.DigestStrings("schedules", request.Invocation().Target.Reference, request.ScheduleID(), request.EventVersion()).String()
	options := protocol.CommandOptions{IdempotencyKey: key, IdempotencyNamespace: request.Scope()}
	destination, err := h.client.StartCaptured(ctx, options, func() (protocol.StartRunRequest, error) {
		start := protocol.StartRunRequest{
			Target: protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{ProjectID: execution.ProjectID(), Title: execution.Title(), WorkspaceID: execution.WorkspaceID()}}},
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

// hostRefusal is the host's answer that it started no Run. A problem that sends
// the caller to look up an earlier command leaves that open.
func hostRefusal(err error) (protocol.FailureData, bool) {
	failure, answered := errors.AsType[protocol.Failure](err)
	if !answered {
		return protocol.FailureData{}, false
	}
	problem := failure.Problem()
	return problem, problem.Recovery != protocol.RecoverLookup
}

// admitsLater holds for a host that is busy, and for a Project that is paused or
// has reached a limit of its background work.
func admitsLater(problem protocol.FailureData) bool {
	return problem.Recovery == protocol.RecoverWait || problem.Code == protocol.ErrTriggerBlocked.Code()
}

func (h remoteRuns) Notify(ctx context.Context, contribution string) error {
	return h.client.InvalidateContribution(ctx, protocol.InvalidateContributionRequest{Source: h.source}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
}
