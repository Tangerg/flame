package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

const workspaceWatchID = "flame-active-workspace"

func (a *app) followRuntimeChanges() {
	a.operations.Cancel(runtimeChangesOperation)
	a.header.SetWorkspaceChanges(0)
	workspacePath := a.lifecycle.state.current.Workspace.Path
	var repository WorkspaceChanges
	if a.runtime.SupportsFeature(protocol.FeatureGit) {
		repository = a.runtime
	}
	a.operations.Go(runtimeChangesOperation, func(ctx context.Context, lease *operationLease) {
		deliver := func(apply func()) error {
			return a.tasks.deliver(ctx, func() {
				if a.operations.Current(lease) && !a.closed && a.lifecycle.state.current.Workspace.Path == workspacePath {
					apply()
				}
			})
		}
		monitor := runtimeChangeMonitor{
			workspace: workspacePath, repository: repository, source: a.runtime,
			recovery:           runtimeRecoveryBackoff,
			subscriptionLimits: a.runtimeChangeSubscriptionLimits(),
			watchFiles:         a.runtime.SupportsFeature(protocol.FeatureFileWatch),
			topics:             a.observedRuntimeTopics(),
			applyFiles: func(changes []workspace.Change) error {
				return deliver(func() { a.applyWorkspaceChanges(changes) })
			},
			applyEvent: func(event changefeed.Event) error {
				return deliver(func() { a.applyRuntimeInvalidation(event) })
			},
			applyResync: func(topics []protocol.RuntimeTopic) error {
				return deliver(func() { a.applyRuntimeResync(topics) })
			},
		}
		if err := monitor.run(ctx); err != nil && context.Cause(ctx) == nil {
			_ = deliver(func() { a.message("runtime change observation stopped: " + err.Error()) })
		}
	})
}

func (a *app) applyWorkspaceChanges(changes []workspace.Change) {
	a.header.SetWorkspaceChanges(len(changes))
	a.screens.inspection.showChanges(changes)
}

type runtimeChangeMonitor struct {
	workspace          string
	repository         WorkspaceChanges
	source             changefeed.Source
	recovery           retry.Backoff
	watchFiles         bool
	topics             []protocol.RuntimeTopic
	applyFiles         func([]workspace.Change) error
	applyEvent         func(changefeed.Event) error
	applyResync        func([]protocol.RuntimeTopic) error
	subscriptionLimits changefeed.SubscriptionLimits
}

func (a *app) observedRuntimeTopics() []protocol.RuntimeTopic {
	topics := []protocol.RuntimeTopic{protocol.TopicSessionsChanged, protocol.TopicRunsChanged}
	if a.runtime.SupportsFeature(protocol.FeaturePlan) {
		topics = append(topics, protocol.TopicPlanChanged)
	}
	topics = append(topics, protocol.TopicInterruptsChanged)
	if a.runtime.SupportsFeature(protocol.FeatureGoals) {
		topics = append(topics, protocol.TopicGoalsChanged)
	}
	if a.runtime.SupportsFeature(protocol.FeatureSkills) {
		topics = append(topics, protocol.TopicSkillsChanged)
	}
	topics = append(topics, protocol.TopicMCPChanged)
	if a.runtime.SupportsFeature(protocol.FeaturePlugins) {
		topics = append(topics, protocol.TopicPluginsChanged, protocol.TopicPluginDataChanged)
	}
	return append(topics, protocol.TopicHooksChanged, protocol.TopicModelsChanged, protocol.TopicApprovalsChanged)
}

func (r runtimeChangeMonitor) observesWorkspace() bool {
	return r.watchFiles && (r.repository != nil || slices.Contains(r.topics, protocol.TopicHooksChanged))
}

func (r runtimeChangeMonitor) run(ctx context.Context) error {
	topics := r.supportedTopics()
	if len(topics) == 0 {
		return r.runWithoutWatch(ctx)
	}
	requested := changefeed.Subscription{Topics: topics}
	if r.observesWorkspace() && slices.Contains(topics, protocol.TopicFilesChanged) {
		requested.Watches = []changefeed.Watch{{ID: workspaceWatchID, Workspace: r.workspace}}
	}
	subscriptions, err := r.subscriptionLimits.Partition(requested)
	if err != nil {
		return fmt.Errorf("plan runtime change subscriptions: %w", err)
	}
	if len(subscriptions) == 1 {
		return r.runSubscription(ctx, subscriptions[0], r.repository != nil)
	}
	return r.runSubscriptions(ctx, subscriptions)
}

func (a *app) runtimeChangeSubscriptionLimits() changefeed.SubscriptionLimits {
	limits := a.runtime.Discovery().Capabilities.Limits.RuntimeSubscription
	return changefeed.SubscriptionLimits{MaxTopics: limits.MaxTopics, MaxWatches: limits.MaxWatches}
}

func (r runtimeChangeMonitor) runSubscriptions(ctx context.Context, subscriptions []changefeed.Subscription) error {
	groupContext, cancelGroup := context.WithCancelCause(ctx)
	defer cancelGroup(nil)

	fileOwner := 0
	for index, subscription := range subscriptions {
		if slices.Contains(subscription.Topics, protocol.TopicFilesChanged) {
			fileOwner = index
			break
		}
	}
	results := make(chan error, len(subscriptions))
	for index, subscription := range subscriptions {
		ownsFileProjection := r.repository != nil && index == fileOwner
		go func(subscription changefeed.Subscription, ownsFileProjection bool) {
			results <- r.runSubscription(groupContext, subscription, ownsFileProjection)
		}(subscription, ownsFileProjection)
	}

	first := <-results
	cancelGroup(first)
	for range len(subscriptions) - 1 {
		<-results
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return first
}

func (r runtimeChangeMonitor) runSubscription(
	ctx context.Context,
	subscription changefeed.Subscription,
	ownsFileProjection bool,
) error {
	setupFailures, streamFailures := 0, 0
	for context.Cause(ctx) == nil {
		attempt, err := r.openSubscriptionAttempt(ctx, subscription, ownsFileProjection)
		if err != nil {
			setupFailures++
			if retryErr := r.waitToRetry(ctx, err, setupFailures); retryErr != nil {
				return retryErr
			}
			continue
		}
		setupFailures = 0
		progressed, attemptErr := r.consumeSubscription(attempt, subscription.Topics, ownsFileProjection)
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
	stream changefeed.EventStream
}

func (r runtimeChangeMonitor) openSubscriptionAttempt(
	ctx context.Context,
	subscription changefeed.Subscription,
	ownsFileProjection bool,
) (runtimeChangeAttempt, error) {
	attemptContext, cancelAttempt := context.WithCancel(ctx)
	attempt := runtimeChangeAttempt{ctx: attemptContext, cancel: cancelAttempt}
	stream, err := r.source.Subscribe(attemptContext, subscription)
	if err != nil {
		cancelAttempt()
		return runtimeChangeAttempt{}, err
	}
	attempt.stream = stream

	// Register before every authoritative cold refresh so events racing the reads
	// trigger a later replacement instead of falling into a read-then-subscribe gap.
	if ownsFileProjection {
		if err := r.refreshFiles(attemptContext); err != nil {
			cancelAttempt()
			return runtimeChangeAttempt{}, err
		}
	}
	if err := r.applyResync(subscription.Topics); err != nil {
		cancelAttempt()
		return runtimeChangeAttempt{}, err
	}
	return attempt, nil
}

func (r runtimeChangeMonitor) consumeSubscription(
	attempt runtimeChangeAttempt,
	topics []protocol.RuntimeTopic,
	ownsFileProjection bool,
) (bool, error) {
	sequences := changefeed.NewSequenceTracker()
	progressed := false
	for event, streamErr := range attempt.stream {
		if streamErr != nil {
			return progressed, streamErr
		}
		applied, err := r.consumeChangeEvent(attempt.ctx, topics, ownsFileProjection, sequences, event)
		if err != nil {
			return progressed, err
		}
		progressed = progressed || applied
	}
	return progressed, fmt.Errorf("%w: runtime change stream ended", conversation.ErrDisconnected)
}

func (r runtimeChangeMonitor) consumeChangeEvent(
	ctx context.Context,
	topics []protocol.RuntimeTopic,
	ownsFileProjection bool,
	sequences *changefeed.SequenceTracker,
	event changefeed.Event,
) (bool, error) {
	disposition, err := sequences.Observe(event.Sequence)
	if err != nil {
		return false, err
	}
	if disposition == changefeed.SequenceStale {
		return false, nil
	}
	if disposition == changefeed.SequenceGap {
		if ownsFileProjection && slices.Contains(topics, protocol.TopicFilesChanged) {
			if err := r.refreshFiles(ctx); err != nil {
				return false, err
			}
		}
		if err := r.applyResync(topics); err != nil {
			return false, err
		}
		// The reads started after this frame was observed, so they include both
		// the missing changes and this frame. Reapplying it can starve convergence
		// on a persistently gappy stream.
		return true, nil
	}
	if ownsFileProjection && r.invalidatesFiles(event) {
		if err := r.refreshFiles(ctx); err != nil {
			return false, err
		}
	}
	if event.Type != protocol.RuntimeFilesChanged {
		if err := r.applyEvent(event); err != nil {
			return false, err
		}
	}
	return true, nil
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

func (r runtimeChangeMonitor) runWithoutWatch(ctx context.Context) error {
	if r.repository == nil {
		return nil
	}
	failures := 0
	for context.Cause(ctx) == nil {
		if err := r.refreshFiles(ctx); err == nil {
			return nil
		} else if !retry.IsReconnectable(err) {
			return err
		}
		failures++
		if err := r.recovery.Wait(ctx, failures); err != nil {
			return err
		}
	}
	return context.Cause(ctx)
}

func (r runtimeChangeMonitor) supportedTopics() []protocol.RuntimeTopic {
	candidates := slices.Clone(r.topics)
	if r.observesWorkspace() {
		candidates = append([]protocol.RuntimeTopic{protocol.TopicFilesChanged}, candidates...)
	}
	topics := make([]protocol.RuntimeTopic, 0, len(candidates))
	for _, topic := range candidates {
		if r.source.SupportsTopic(topic) {
			topics = append(topics, topic)
		}
	}
	return topics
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

func (r runtimeChangeMonitor) invalidatesFiles(event changefeed.Event) bool {
	switch event.Type {
	case protocol.RuntimeFilesChanged:
		if event.WatchID != "" {
			return event.WatchID == workspaceWatchID &&
				(event.Workspace == "" || event.Workspace == r.workspace)
		}
		return event.Workspace == "" || event.Workspace == r.workspace
	case protocol.RuntimeResync:
		return slices.Contains(event.Topics, protocol.TopicFilesChanged) || slices.Contains(event.WatchIDs, workspaceWatchID)
	default:
		return false
	}
}
