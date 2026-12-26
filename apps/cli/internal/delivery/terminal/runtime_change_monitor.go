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

const (
	workspaceWatchID = "flame-active-workspace"
	// runtimeCatalog needs nothing but the Host, so it alone tells whether the
	// Runtime can be reached.
	runtimeCatalog = "runtime"
)

func (a *app) followRuntimeChanges() {
	a.operations.Cancel(gitReadOperation)
	a.header.SetWorkspaceChanges(nil)
	active := a.lifecycle.state.current.Workspace
	a.followCatalog(runtimeCatalog, a.observedRuntimeTopics(), active)
	var workspaceID string
	if active.State == protocol.WorkspaceReady {
		workspaceID = active.ID
	}
	authored := []protocol.Topic{{Name: protocol.TopicHooks, WorkspaceID: workspaceID}}
	if a.runtime.SupportsFeature(protocol.FeatureSkills) {
		authored = append(authored, protocol.Topic{Name: protocol.TopicSkills, WorkspaceID: workspaceID})
	}
	a.followCatalog("authoring", authored, active)
	if workspaceID != "" && a.runtime.SupportsFeature(protocol.FeatureFileWatch) {
		a.followCatalog("file", []protocol.Topic{{Name: protocol.TopicWorkspace, WorkspaceID: workspaceID, WatchID: workspaceWatchID}}, active)
	} else {
		a.operations.Cancel(runtimeChangesOperation.forTarget("file"))
		a.refreshWorkspaceChanges(active)
	}
}

// Watchers pinned to a local directory can fail independently of the Host.
func (a *app) followCatalog(name string, topics []protocol.Topic, active workspace.Workspace) {
	a.operations.Go(runtimeChangesOperation.forTarget(name), func(ctx context.Context, lease *operationLease) {
		deliver := func(apply func()) error {
			return a.tasks.deliver(ctx, func() {
				if a.operations.Current(lease) && !a.closed && a.lifecycle.state.current.Workspace == active {
					apply()
				}
			})
		}
		monitor := runtimeChangeMonitor{
			source: a.runtime, topics: topics, recovery: runtimeRecoveryBackoff,
			applyEvent: func(event protocol.CatalogEvent) error {
				return deliver(func() {
					if name == runtimeCatalog {
						a.status.reached()
					}
					a.applyRuntimeInvalidation(event)
					if event.Affects(protocol.TopicWorkspace) {
						a.refreshWorkspaceChanges(active)
					}
				})
			},
		}
		if name == runtimeCatalog {
			monitor.unreachable = func() error { return deliver(a.status.unreachable) }
		}
		if err := monitor.run(ctx); err != nil && context.Cause(ctx) == nil {
			_ = deliver(func() {
				if name == "file" {
					a.operations.Cancel(gitReadOperation)
					a.header.SetWorkspaceChanges(nil)
				}
				warnFailed(a.status, "go on following the "+name+" changes", err)
			})
		}
	})
}

func (a *app) refreshWorkspaceChanges(active workspace.Workspace) {
	if !a.runtime.SupportsFeature(protocol.FeatureGit) || active.State != protocol.WorkspaceReady {
		return
	}
	a.tasks.application(gitReadOperation,
		retry.UntilReached(func(ctx context.Context) ([]workspace.Change, error) { return a.runtime.Changes(ctx, active.Path) }),
		func(changes []workspace.Change, err error) {
			if a.closed || a.lifecycle.state.current.Workspace != active {
				return
			}
			if err != nil {
				a.header.SetWorkspaceChanges(nil)
				if !errors.Is(err, workspace.ErrVersionControlUnavailable) {
					warnFailed(a.status, readWorkspaceChanges, err)
				}
				return
			}
			files := changedFiles(changes)
			a.header.SetWorkspaceChanges(files)
			a.screens.inspection.followChanges(files)
		})
}

type runtimeChangeMonitor struct {
	source     CatalogChanges
	recovery   retry.Backoff
	topics     []protocol.Topic
	applyEvent func(protocol.CatalogEvent) error
	// unreachable hears of each attempt that did not reach the Runtime.
	unreachable func() error
}

func (a *app) observedRuntimeTopics() []protocol.Topic {
	topics := []protocol.Topic{
		{Name: protocol.TopicSessions}, {Name: protocol.TopicRuns}, {Name: protocol.TopicShells},
		{Name: protocol.TopicRequests}, {Name: protocol.TopicTools}, {Name: protocol.TopicMCP}, {Name: protocol.TopicModels}, {Name: protocol.TopicPolicy},
	}
	if a.runtime.SupportsFeature(protocol.FeaturePlan) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicPlan})
	}
	if a.runtime.SupportsFeature(protocol.FeatureGoals) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicGoals})
	}
	if a.runtime.SupportsFeature(protocol.FeaturePlugins) {
		topics = append(topics, protocol.Topic{Name: protocol.TopicPlugins}, protocol.Topic{Name: protocol.TopicBackends})
	}
	return topics
}

func (r runtimeChangeMonitor) run(ctx context.Context) error {
	setupFailures, streamFailures := 0, 0
	for context.Cause(ctx) == nil {
		attempt, err := r.openSubscriptionAttempt(ctx)
		if err != nil {
			setupFailures++
			if errors.Is(err, conversation.ErrDisconnected) && r.unreachable != nil {
				if err := r.unreachable(); err != nil {
					return err
				}
			}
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
	cancel context.CancelFunc
	stream iter.Seq2[protocol.CatalogEvent, error]
}

func (r runtimeChangeMonitor) openSubscriptionAttempt(
	ctx context.Context,
) (runtimeChangeAttempt, error) {
	attemptContext, cancelAttempt := context.WithCancel(ctx)
	attempt := runtimeChangeAttempt{cancel: cancelAttempt}
	stream, err := r.source.Subscribe(attemptContext, protocol.WatchRuntimeRequest{Topics: r.topics})
	if err != nil {
		cancelAttempt()
		return runtimeChangeAttempt{}, err
	}
	attempt.stream = stream

	// Register before every authoritative cold refresh so events racing the reads
	// trigger a later replacement instead of falling into a read-then-subscribe gap.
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
