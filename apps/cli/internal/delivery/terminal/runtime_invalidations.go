package terminal

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	runtimeRecoveryFirstDelay = 100 * time.Millisecond
	runtimeRecoveryMaxDelay   = 5 * time.Second
)

var runtimeRecoveryBackoff = func() retry.Backoff {
	backoff, err := retry.NewBackoff(runtimeRecoveryFirstDelay, runtimeRecoveryMaxDelay)
	if err != nil {
		panic("invalid static runtime recovery backoff: " + err.Error())
	}
	return backoff
}()

func (a *app) applyRuntimeInvalidation(event protocol.CatalogEvent) {
	a.reader.follow(event)
	if event.Affects(protocol.TopicShells) &&
		(mayReferToSession(event, a.lifecycle.state.Info.ID)) {
		a.refreshShells()
	}
	if event.Affects(protocol.TopicPolicy) {
		a.screens.approvals.refresh()
	}
	if event.Affects(protocol.TopicPlugins) && a.runtime.SupportsFeature(protocol.FeaturePlugins) {
		a.screens.plugins.loadPluginViews()
	}
	if event.Affects(protocol.TopicModels) {
		a.refreshModels()
	}
	if event.Affects(protocol.TopicSessions, protocol.TopicRuns) {
		a.sessions.advanceAgentQueues(event)
		a.sessions.refreshOpenCatalog()
	} else if a.sessions.dashboardOpen() && event.Affects(protocol.TopicRequests, protocol.TopicGoals) {
		a.sessions.refreshPreview()
	}
	if event.Affects(protocol.TopicRequests, protocol.TopicRuns) {
		a.sessions.followAway(event)
	}
	if invalidationAffectsSession(event, a.lifecycle.state.Info.ID, a.runs.session.runID()) {
		a.lifecycle.invalidateCurrentSession()
	}
}

func goalInvalidationAffectsSession(event protocol.CatalogEvent, sessionID string) bool {
	return event.Affects(protocol.TopicGoals) &&
		(mayReferToSession(event, sessionID))
}

func (l *sessionLifecycle) invalidateCurrentSession() {
	if !l.state.invalidate() || l.state.running() || l.runs.following() || l.runs.cancelPending() ||
		l.tasks.operations.Active(inputPreparationOperation) || l.tasks.operations.Active(sessionChangeOperation) {
		return
	}
	l.refreshInvalidatedSession(refreshAfterChange)
}

func invalidationAffectsSession(event protocol.CatalogEvent, sessionID, runID string) bool {
	runChanged := event.Affects(protocol.TopicRuns, protocol.TopicRequests)
	if !runChanged && !event.Affects(protocol.TopicSessions, protocol.TopicPlan, protocol.TopicGoals) {
		return false
	}
	if !mayReferToSession(event, sessionID) {
		return false
	}
	return !runChanged || event.Invalidate == nil || event.Invalidate.Ref == nil || event.Invalidate.Ref.Type != "Run" || event.Invalidate.Ref.ID == runID
}

func mayReferToSession(event protocol.CatalogEvent, id string) bool {
	data := event.Invalidate
	if data == nil {
		return true
	}
	if data.Topic.SessionID != "" {
		return data.Topic.SessionID == id
	}
	return data.Ref == nil || data.Ref.Type != "Session" || data.Ref.ID == id
}

type sessionRefresh uint8

const (
	refreshAfterChange sessionRefresh = iota
	refreshSettlingRun
)

func (r sessionRefresh) settles() bool { return r == refreshSettlingRun }

func (l *sessionLifecycle) supersedeSessionRefresh() {
	if l.tasks.operations.Cancel(sessionInvalidationOperation) {
		l.state.invalidate()
	}
}

func (l *sessionLifecycle) refreshInvalidatedSession(purpose sessionRefresh) {
	sessionID := l.state.Info.ID
	l.state.freshness = sessionObserved
	read := l.sessionReader(sessionID)
	apply := func(snapshot conversation.View, err error) {
		l.applyInvalidatedSessionRefresh(sessionID, purpose, snapshot, err)
	}
	// The next prompt depends on how a Run has ended, and on no other change. Its
	// Run brings the whole Session.
	slot, refresh := sessionInvalidationOperation, l.tasks.session[conversation.View]
	if purpose.settles() {
		slot, refresh = slot.superseding(), l.tasks.sessionFence[conversation.View]
	}
	if !refresh(slot, read, apply) {
		l.state.invalidate()
	}
}

func (l *sessionLifecycle) applyInvalidatedSessionRefresh(
	sessionID string,
	purpose sessionRefresh,
	snapshot conversation.View,
	err error,
) {
	if l.state.Info.ID != sessionID {
		return
	}
	if l.state.freshness == sessionStale {
		l.refreshInvalidatedSession(purpose)
		return
	}
	if err != nil {
		l.failInvalidatedRefresh(err)
		return
	}
	if !purpose.settles() && (l.state.running() || l.runs.following()) {
		l.state.invalidate()
		return
	}
	if err := l.installRefreshedSnapshot(snapshot); err != nil {
		l.failInvalidatedRefresh(err)
		return
	}
	if !purpose.settles() {
		l.runs.drainQueue()
	} else if !l.state.busy() {
		l.runs.settleObservedRun()
	}
}

func (l *sessionLifecycle) failInvalidatedRefresh(err error) {
	if errors.Is(err, conversation.ErrNotFound) && !l.state.busy() && !l.runs.following() {
		l.state.freshness = sessionMissing
		l.startSessionInWorkspace(l.state.Workspace.Path)
		return
	}
	l.state.invalidate()
	warnFailed(l.status, "refresh the session", err)
}

func (l *sessionLifecycle) installRefreshedSnapshot(view conversation.View) error {
	// A catalog edit leaves the local page, notices and forms in place.
	if !l.state.running() && l.state.Info.Key() == view.Info.Key() && l.state.Workspace == view.Workspace {
		if l.root.currentTranscript().readingHistory() && !l.state.busy() && view.Info.ActiveRootID == "" && l.state.Info.LastRootID == view.Info.LastRootID {
			view = view.WithEarlier(l.state.History())
		}
		if reflect.DeepEqual(l.state.Items, view.Items) && reflect.DeepEqual(l.state.Requests, view.Requests) {
			l.adopt(view)
			return nil
		}
	}
	return l.installSnapshot(view)
}

func (l *sessionLifecycle) sessionReader(sessionID string) func(context.Context) (conversation.View, error) {
	return retry.UntilReached(func(ctx context.Context) (conversation.View, error) {
		return l.runtime.GetSession(ctx, sessionID)
	})
}
