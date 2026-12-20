package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) WatchRuntime(ctx context.Context, request protocol.WatchRuntimeRequest) (*protocol.CatalogStart, iter.Seq2[protocol.CatalogEvent, error], error) {
	interests, err := s.catalogInterests(ctx, request.Topics)
	if err != nil {
		return nil, nil, err
	}
	_, component := operation.ComponentFrom(ctx)
	restricted := component || slices.ContainsFunc(interests, func(i catalogInterest) bool { return i.topic.Source != nil })
	subscription, unregister := s.runtimeEvents.register(interests, restricted)
	if restricted {
		if err := s.checkCatalogAccess(ctx, interests); err != nil {
			unregister()
			return nil, nil, err
		}
	}
	failures := make(chan error, 1)
	fail := func(err error) {
		select {
		case failures <- err:
		default:
		}
	}
	watchers, err := s.catalogWatchers(ctx, subscription, fail)
	if err != nil {
		unregister()
		if closeErr := closeWatchers(watchers); closeErr != nil {
			return nil, nil, errors.Join(err, closeErr)
		}
		if errors.Is(err, workspaceapp.ErrWatchLimit) || errors.Is(err, workspaceapp.ErrPathOutsideRoot) || errors.Is(err, workspaceapp.ErrCWDUnavailable) || errors.Is(err, fs.ErrNotExist) {
			return nil, nil, protocol.ErrTopicInvalid
		}
		return nil, nil, wireWorkspaceError(err)
	}

	release := sync.OnceValue(func() error {
		unregister()
		err := closeWatchers(watchers)
		if err != nil {
			slog.ErrorContext(ctx, "catalog cleanup failed", telemetry.Error(err))
		}
		return err
	})
	stop := context.AfterFunc(ctx, func() { _ = release() })
	sequence := func(yield func(protocol.CatalogEvent, error) bool) {
		defer stop()
		defer release()
		if err := s.consumeCatalog(ctx, subscription, failures, yield); err != nil && ctx.Err() == nil {
			yield(protocol.CatalogEvent{}, wireWorkspaceError(fmt.Errorf("catalog observation ended: %w", errors.Join(err, release()))))
		}
	}
	return &protocol.CatalogStart{Topics: request.Topics, ReadyAt: time.Now().UTC()}, sequence, nil
}

func closeWatchers(watchers []io.Closer) error {
	var err error
	for _, w := range watchers {
		if w != nil {
			err = errors.Join(err, w.Close())
		}
	}
	return err
}

func (s *Handler) catalogInterests(ctx context.Context, topics []protocol.Topic) ([]catalogInterest, error) {
	if len(topics) == 0 || len(topics) > protocol.MaxSubscriptionTopics {
		return nil, protocol.ErrTopicInvalid
	}
	interests := make([]catalogInterest, len(topics))
	ids := make(map[string]bool)
	for i, topic := range topics {
		if !slices.Contains(protocol.TopicNames(), topic.Name) || slices.ContainsFunc(topics[:i], topic.Equal) {
			return nil, protocol.ErrTopicInvalid
		}
		if topic.WatchID != "" {
			if ids[topic.WatchID] || identity.ValidateResource("watch", topic.WatchID, protocol.MaximumResourceIdentityCharacters) != nil {
				return nil, protocol.ErrTopicInvalid
			}
			ids[topic.WatchID] = true
		}
		if topic.Name == protocol.TopicWorkspace {
			if topic.WorkspaceID == "" {
				return nil, protocol.ErrTopicInvalid
			}
			for _, path := range topic.Paths {
				if !fs.ValidPath(path) || strings.ContainsAny(path, "\\\x00") {
					return nil, protocol.ErrTopicInvalid
				}
			}
		} else if topic.WatchID != "" || len(topic.Paths) > 0 {
			return nil, protocol.ErrTopicInvalid
		}
		if (topic.Name == protocol.TopicContribution) != (topic.Source != nil) {
			return nil, protocol.ErrTopicInvalid
		}
		if topic.WorkspaceID != "" {
			root, err := s.workspaceDiscovery.Require(ctx, topic.WorkspaceID)
			if err != nil {
				return nil, protocol.ErrTopicInvalid
			}
			interests[i].root = root.Path()
		}
		if topic.ProjectID != "" {
			if _, err := identity.ParseProject(topic.ProjectID); err != nil {
				return nil, protocol.ErrTopicInvalid
			}
		}
		if topic.SessionID != "" {
			match, err := s.inCatalogSession(ctx, topic, topic.SessionID)
			if errors.Is(err, session.ErrNotFound) || err == nil && !match {
				return nil, protocol.ErrTopicInvalid
			}
			if err != nil {
				return nil, err
			}
		}
		interests[i].topic = topic.Clone()
	}
	return interests, nil
}

func (s *Handler) checkCatalogSource(ctx context.Context, source protocol.Source) error {
	if b, ok := operation.ComponentFrom(ctx); ok && b.Contribution != "" && (source.InstallationID != b.Installation.String() || source.Release != b.Digest.String() || source.ContributionID != b.Contribution.String()) {
		return protocol.ErrTopicInvalid
	}
	parsed, err := parseContributionSource(source)
	if err != nil {
		return protocol.ErrTopicInvalid
	}
	err = s.plugins.CheckActive(ctx, parsed)
	if errors.Is(err, plugin.ErrNotFound) || errors.Is(err, plugin.ErrStale) || errors.Is(err, plugin.ErrDisabled) {
		return protocol.ErrTopicInvalid
	}
	return err
}

func (s *Handler) inCatalogSession(ctx context.Context, topic protocol.Topic, sessionID string) (bool, error) {
	id, err := identity.ParseSession(sessionID)
	if err != nil {
		return false, protocol.ErrTopicInvalid
	}
	info, err := s.sessions.Info(ctx, id)
	if err != nil {
		return false, err
	}
	return (topic.WorkspaceID == "" || topic.WorkspaceID == info.Session.Workspace().ID()) && (topic.ProjectID == "" || topic.ProjectID == info.Session.Project().String()), nil
}

func (s *Handler) catalogWatchers(ctx context.Context, subscription *runtimeSubscription, fail func(error)) ([]io.Closer, error) {
	var scopes []workspaceapp.WatchScope
	positions := make(map[string]int)
	var watchers []io.Closer
	for i, interest := range subscription.interests {
		switch interest.topic.Name {
		case protocol.TopicWorkspace:
			key := strconv.Itoa(i)
			positions[key] = i
			paths := interest.topic.Paths
			if len(paths) == 0 {
				paths = []string{"."}
			}
			scopes = append(scopes, workspaceapp.WatchScope{Key: key, Root: interest.root, Paths: paths})
		case protocol.TopicHooks, protocol.TopicSkills:
			var roots []string
			if interest.root != "" {
				roots = []string{interest.root}
			}
			resource := workspaceapp.AuthoredSkills
			if interest.topic.Name == protocol.TopicHooks {
				resource = workspaceapp.AuthoredHooks
			}
			watcher, err := s.workspaceAuthoredWatch.Watch(roots, []workspaceapp.AuthoredResource{resource}, func(workspaceapp.AuthoredResource) {
				s.runtimeEvents.publishTo(subscription, i, nil)
			}, fail)
			if err != nil {
				return watchers, err
			}
			watchers = append(watchers, watcher)
		}
	}
	if len(scopes) > 0 {
		watcher, err := s.workspaceWatch.Watch(scopes, func(change workspaceapp.ObservationChange) {
			if i, ok := positions[change.Key]; ok {
				s.runtimeEvents.publishTo(subscription, i, change.Paths)
			}
		}, fail)
		if err != nil {
			return watchers, err
		}
		watchers = append(watchers, watcher)
	}
	// A directory can change between authorizing its ID and pinning the watch.
	// Never acknowledge an observation of the replacement.
	for _, interest := range subscription.interests {
		if interest.root != "" {
			if _, err := s.workspaceDiscovery.Require(ctx, interest.topic.WorkspaceID); err != nil {
				return watchers, err
			}
		}
	}
	return watchers, nil
}

func (s *Handler) consumeCatalog(ctx context.Context, subscription *runtimeSubscription, failures <-chan error, yield func(protocol.CatalogEvent, error) bool) error {
	var dayBoundary <-chan time.Time
	var timer *time.Timer
	if slices.ContainsFunc(subscription.interests, func(i catalogInterest) bool { return i.topic.Name == protocol.TopicBackground }) {
		_, next := project.DailyWindow(time.Now())
		timer = time.NewTimer(time.Until(next))
		defer timer.Stop()
		dayBoundary = timer.C
	}
	for {
		select {
		case <-dayBoundary:
			for i, interest := range subscription.interests {
				if interest.topic.Name == protocol.TopicBackground {
					s.runtimeEvents.publishTo(subscription, i, nil)
				}
			}
			_, next := project.DailyWindow(time.Now())
			timer.Reset(time.Until(next))
		case <-ctx.Done():
			return nil
		case <-subscription.recheck:
			if err := s.checkCatalogAccess(ctx, subscription.interests); err != nil {
				if errors.Is(err, protocol.ErrTopicInvalid) {
					return protocol.NewFailure(protocol.ErrForbidden, "the subscription is no longer authorized", err)
				}
				return err
			}
		case err := <-failures:
			return err
		case update, open := <-subscription.events:
			if !open || ctx.Err() != nil {
				return nil
			}
			s.runtimeEvents.drained(subscription)
			if data := update.event.Invalidate; data != nil && update.session != "" && (data.Topic.ProjectID != "" || data.Topic.WorkspaceID != "") {
				matched, err := s.inCatalogSession(ctx, data.Topic, update.session)
				if errors.Is(err, session.ErrNotFound) {
					// A deleted session can no longer prove membership. Refresh the
					// original scope without disclosing a possibly unrelated ID.
					data.Ref = nil
				} else if err != nil {
					return err
				} else if !matched {
					continue
				}
			}
			if !yield(update.event, nil) {
				return nil
			}
		}
	}
}

func (s *Handler) checkCatalogAccess(ctx context.Context, interests []catalogInterest) error {
	if _, ok := operation.ComponentFrom(ctx); ok {
		if _, err := s.pluginBrowser.Use(ctx, pluginbrowser.FromContext(ctx).Use); err != nil {
			if errors.Is(err, plugin.ErrStale) || errors.Is(err, pluginbrowser.ErrRealm) {
				return protocol.NewFailure(protocol.ErrForbidden, "the component is no longer authorized", err)
			}
			return err
		}
	}
	for _, i := range interests {
		if source := i.topic.Source; source != nil {
			if err := s.checkCatalogSource(ctx, *source); err != nil {
				return err
			}
		}
	}
	return nil
}
