package terminal

import (
	"context"
	"errors"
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
		(mayReferToSession(event, a.lifecycle.state.current.ID)) {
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
	if invalidationAffectsSession(event, a.lifecycle.state.current.ID, a.runs.conversation().RunID()) {
		a.lifecycle.invalidateCurrentSession()
	}
}

func goalInvalidationAffectsSession(event protocol.CatalogEvent, sessionID string) bool {
	return event.Affects(protocol.TopicGoals) &&
		(mayReferToSession(event, sessionID))
}

func (l *sessionLifecycle) invalidateCurrentSession() {
	if !l.state.invalidate() || l.runs.conversation().Phase() == conversation.Running || l.runs.following() || l.runs.cancelPending() ||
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
	sessionID := l.state.current.ID
	l.state.freshness = sessionObserved
	read := l.sessionReader(sessionID)
	apply := func(snapshot conversation.SessionSnapshot, err error) {
		l.applyInvalidatedSessionRefresh(sessionID, purpose, snapshot, err)
	}
	// The next prompt depends on how a Run has ended, and on no other change. Its
	// Run brings the whole Session.
	slot, refresh := sessionInvalidationOperation, l.tasks.session[conversation.SessionSnapshot]
	if purpose.settles() {
		slot, refresh = slot.superseding(), l.tasks.sessionFence[conversation.SessionSnapshot]
	}
	if !refresh(slot, read, apply) {
		l.state.invalidate()
	}
}

func (l *sessionLifecycle) applyInvalidatedSessionRefresh(
	sessionID string,
	purpose sessionRefresh,
	snapshot conversation.SessionSnapshot,
	err error,
) {
	if l.state.current.ID != sessionID {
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
	if !purpose.settles() && (l.runs.conversation().Phase() == conversation.Running || l.runs.following()) {
		l.state.invalidate()
		return
	}
	if err := l.installRefreshedSnapshot(snapshot); err != nil {
		l.failInvalidatedRefresh(err)
		return
	}
	if !purpose.settles() {
		l.runs.drainQueue()
	} else if l.runs.conversation().Phase() == conversation.Idle {
		l.runs.settleObservedRun()
	}
}

func (l *sessionLifecycle) failInvalidatedRefresh(err error) {
	if errors.Is(err, conversation.ErrNotFound) && l.runs.conversation().Phase() == conversation.Idle && !l.runs.following() {
		l.state.freshness = sessionMissing
		l.startSessionInWorkspace(l.state.current.Workspace.Path)
		return
	}
	l.state.invalidate()
	l.root.message("refresh session after runtime change failed: " + err.Error())
}

func (l *sessionLifecycle) installRefreshedSnapshot(snapshot conversation.SessionSnapshot) error {
	if l.runs.conversation().Phase() == conversation.Running && !l.runs.following() {
		return l.installSnapshot(snapshot)
	}
	if l.state.current.Workspace == snapshot.Session.Workspace && l.runs.conversation().MatchesSnapshot(snapshot) {
		l.header.SetGoal(snapshot.Goal)
		if !l.state.current.Equal(snapshot.Session) {
			l.setActiveSession(snapshot.Session)
		}
		return nil
	}
	return l.installSnapshot(snapshot)
}

func (l *sessionLifecycle) sessionReader(sessionID string) func(context.Context) (conversation.SessionSnapshot, error) {
	return retry.UntilReached(func(ctx context.Context) (conversation.SessionSnapshot, error) {
		return l.runtime.GetSession(ctx, sessionID)
	})
}
