package terminal

import (
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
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
		(mayReferToSession(event, a.session.Info.ID)) {
		a.refreshShells()
	}
	if event.Affects(protocol.TopicPolicy) {
		a.screens.approvals.refresh()
	}
	if event.Affects(protocol.TopicPlugins) && a.runtime.SupportsFeature(protocol.FeaturePlugins) {
		a.screens.plugins.loadPluginViews()
	}
	if event.Affects(protocol.TopicSkills) {
		a.screens.skills.follow()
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
	if event.Affects(protocol.TopicSessions) {
		a.sessions.followAway(event)
	}
}

func goalInvalidationAffectsSession(event protocol.CatalogEvent, sessionID string) bool {
	return event.Affects(protocol.TopicGoals) &&
		(mayReferToSession(event, sessionID))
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
