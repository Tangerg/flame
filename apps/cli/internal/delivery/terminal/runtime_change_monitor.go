package terminal

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const workspaceWatchID = "flame-active-workspace"

func (a *app) followRuntimeChanges() {
	a.operations.Cancel(runtimeChangesOperation)
	a.header.SetWorkspaceChanges(nil)
	active := a.lifecycle.state.current.Workspace
	workspacePath := active.Path
	topics := a.observedRuntimeTopics(active)
	var repository WorkspaceChanges
	if a.runtime.SupportsFeature(protocol.FeatureGit) {
		repository = a.runtime
	}
	a.operations.Go(runtimeChangesOperation, func(ctx context.Context, lease *operationLease) {
		deliver := func(apply func()) error {
			return a.tasks.deliver(ctx, func() {
				if a.operations.Current(lease) && !a.closed && a.lifecycle.state.current.Workspace == active {
					apply()
				}
			})
		}
		monitor := runtimeChangeMonitor{
			workspace: workspacePath, repository: repository, source: a.runtime,
			recovery: runtimeRecoveryBackoff,

			topics: topics,
			applyFiles: func(changes []workspace.Change) error {
				return deliver(func() { a.applyWorkspaceChanges(changes) })
			},
			applyEvent: func(event protocol.CatalogEvent) error {
				return deliver(func() { a.applyRuntimeInvalidation(event) })
			},
		}
		if err := monitor.run(ctx); err != nil && context.Cause(ctx) == nil {
			_ = deliver(func() { a.message("runtime change observation stopped: " + err.Error()) })
		}
	})
}

func (a *app) applyWorkspaceChanges(changes []workspace.Change) {
	a.header.SetWorkspaceChanges(changes)
	a.screens.inspection.showChanges(changes)
}

type runtimeChangeMonitor struct {
	workspace  string
	repository WorkspaceChanges
	source     CatalogChanges
	recovery   retry.Backoff
	topics     []protocol.Topic
	applyFiles func([]workspace.Change) error
	applyEvent func(protocol.CatalogEvent) error
}

func (a *app) observedRuntimeTopics(active workspace.Workspace) []protocol.Topic {
	topics := []protocol.Topic{
		{Name: protocol.TopicSessions}, {Name: protocol.TopicRuns}, {Name: protocol.TopicShells},
		{Name: protocol.TopicRequests}, {Name: protocol.TopicMCP}, {Name: protocol.TopicModels}, {Name: protocol.TopicPolicy},
	}
	if a.runtime.SupportsFeature(protocol.FeaturePlan) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicPlan})
	}
	if a.runtime.SupportsFeature(protocol.FeatureGoals) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicGoals})
	}
	if a.runtime.SupportsFeature(protocol.FeaturePlugins) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicPlugins})
	}
	var workspaceID string
	if active.State == protocol.WorkspaceReady {
		workspaceID = active.ID
		if workspaceID != "" && a.runtime.SupportsFeature(protocol.FeatureFileWatch) {
			topics = append(topics, protocol.Topic{Name: protocol.TopicWorkspace, WorkspaceID: workspaceID, WatchID: workspaceWatchID})
		}
	}
	if a.runtime.SupportsFeature(protocol.FeatureSkills) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicSkills, WorkspaceID: workspaceID})
	}
	return append(topics, protocol.Topic{Name: protocol.TopicHooks, WorkspaceID: workspaceID})
}

func (r runtimeChangeMonitor) run(ctx context.Context) error {
	setupFailures, streamFailures := 0, 0
	for context.Cause(ctx) == nil {
		attempt, err := r.openSubscriptionAttempt(ctx)
		if err != nil {
			setupFailures++
			if retryErr := r.waitToRetry(ctx, err, setupFailures); retryErr != nil {
				return retryErr
			}
			continue
		}
		setupFailures = 0
		progressed, attemptErr := r.consumeSubscription(attempt)
		attempt.cancel()
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		if progressed {
			streamFailures = 0
		}
		streamFailures++
		if retryErr := r.waitToRetry(ctx, attemptErr, streamFailures); retryErr != nil {
			return retryErr
		}
	}
	return context.Cause(ctx)
}

type runtimeChangeAttempt struct {
	ctx    context.Context
	cancel context.CancelFunc
	stream iter.Seq2[protocol.CatalogEvent, error]
}

func (r runtimeChangeMonitor) openSubscriptionAttempt(
	ctx context.Context,

) (runtimeChangeAttempt, error) {
	attemptContext, cancelAttempt := context.WithCancel(ctx)
	attempt := runtimeChangeAttempt{ctx: attemptContext, cancel: cancelAttempt}
	stream, err := r.source.Subscribe(attemptContext, protocol.WatchRuntimeRequest{Topics: r.topics})
	if err != nil {
		cancelAttempt()
		return runtimeChangeAttempt{}, err
	}
	attempt.stream = stream

	// Register before every authoritative cold refresh so events racing the reads
	// trigger a later replacement instead of falling into a read-then-subscribe gap.
	if r.repository != nil {
		if err := r.refreshFiles(attemptContext); err != nil {
			cancelAttempt()
			return runtimeChangeAttempt{}, err
		}
	}
	if err := r.applyEvent(protocol.CatalogEvent{Resync: &protocol.CatalogResync{Topics: r.topics, Reason: protocol.ResyncGap}}); err != nil {
		cancelAttempt()
		return runtimeChangeAttempt{}, err
	}
	return attempt, nil
}

func (r runtimeChangeMonitor) consumeSubscription(attempt runtimeChangeAttempt) (bool, error) {
	progressed := false
	for event, err := range attempt.stream {
		if err != nil {
			return progressed, err
		}
		if r.repository != nil && event.Affects(protocol.TopicWorkspace) {
			if err := r.refreshFiles(attempt.ctx); err != nil {
				return progressed, err
			}
		}
		if err := r.applyEvent(event); err != nil {
			return progressed, err
		}
		progressed = true
	}
	return progressed, fmt.Errorf("%w: runtime change stream ended", conversation.ErrDisconnected)
}

func (r runtimeChangeMonitor) waitToRetry(ctx context.Context, failure error, failures int) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	if !retry.IsReconnectable(failure) {
		return failure
	}
	if err := r.recovery.Wait(ctx, failures); err != nil {
		return err
	}
	return nil
}

func (r runtimeChangeMonitor) refreshFiles(ctx context.Context) error {
	if r.repository == nil {
		return nil
	}
	changes, err := r.repository.Changes(ctx, r.workspace)
	if errors.Is(err, workspace.ErrVersionControlUnavailable) {
		changes = nil
	} else if err != nil {
		return err
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return r.applyFiles(changes)
}
