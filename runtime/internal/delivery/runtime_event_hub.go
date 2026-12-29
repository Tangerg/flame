package delivery

import (
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const runtimeSubscriptionQueueCapacity = 64

type catalogChange struct {
	previous       invalidation.SessionScope
	name           protocol.TopicName
	session        string
	project        string
	root           string
	source         extension.ContributionSource
	changedSources []extension.ContributionSource
	ref            protocol.Ref
	paths          []string
}

type catalogInterest struct {
	topic protocol.Topic
	root  string
}

func (i catalogInterest) accepts(change catalogChange) bool {
	topic := i.topic
	// A side that names no session or project means all of them.
	differs := func(changed, wanted string) bool { return changed != "" && wanted != "" && changed != wanted }
	if topic.Name != change.name || differs(change.session, topic.SessionID) || differs(change.project, topic.ProjectID) {
		return false
	}
	if change.root != "" && change.root != i.root {
		return false
	}
	if source := topic.Source; source != nil {
		origin := change.source
		sameRelease := origin.InstallationID == source.InstallationID && origin.Release == source.Release
		return sameRelease && (origin.Contribution == "" || origin.Contribution == source.ContributionID)
	}
	return true
}

func (i catalogInterest) sourceChanged(sources []extension.ContributionSource) bool {
	source := i.topic.Source
	return source != nil && slices.Contains(sources, extension.ContributionSource{
		InstallationID: source.InstallationID, Release: source.Release, Contribution: source.ContributionID,
	})
}

func (i catalogInterest) paths(changed []string) ([]string, bool) {
	if len(changed) == 0 {
		return nil, true
	}
	var paths []string
	for _, path := range changed {
		if !fs.ValidPath(path) || strings.ContainsAny(path, "\\\x00") {
			return nil, true
		}
		if len(i.topic.Paths) > 0 && !slices.ContainsFunc(i.topic.Paths, func(parent string) bool {
			return parent == "." || path == parent || strings.HasPrefix(path, parent+"/")
		}) {
			if slices.ContainsFunc(i.topic.Paths, func(child string) bool { return path == "." || strings.HasPrefix(child, path+"/") }) {
				return nil, true
			}
			continue
		}
		if !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	return paths, len(paths) > 0
}

type runtimeEventHub struct {
	mu            sync.Mutex
	subscriptions map[*runtimeSubscription]struct{}
}

func newRuntimeEventHub() *runtimeEventHub {
	return &runtimeEventHub{subscriptions: make(map[*runtimeSubscription]struct{})}
}

type catalogUpdate struct {
	event    protocol.CatalogEvent
	session  string
	previous invalidation.SessionScope
}

type runtimeSubscription struct {
	interests      []catalogInterest
	componentGuard bool
	events         chan catalogUpdate
	recheck        chan struct{}
	// Each bit refers to one immutable, authorized Topic, including its scope.
	// A full queue can never broaden a file watch or a provider subscription.
	stalled []bool
}

func (h *runtimeEventHub) register(interests []catalogInterest, componentGuard bool) (*runtimeSubscription, func()) {
	subscription := &runtimeSubscription{events: make(chan catalogUpdate, runtimeSubscriptionQueueCapacity), interests: interests, componentGuard: componentGuard}
	if componentGuard || slices.ContainsFunc(interests, func(i catalogInterest) bool { return i.topic.Source != nil }) {
		subscription.recheck = make(chan struct{}, 1)
	}
	h.mu.Lock()
	h.subscriptions[subscription] = struct{}{}
	h.mu.Unlock()
	return subscription, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subscriptions, subscription)
		close(subscription.events)
	}
}

func (h *runtimeEventHub) publish(change catalogChange) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subscriptions {
		if sub.componentGuard && change.name == protocol.TopicComponents {
			sub.checkAccess()
		}
		for index, interest := range sub.interests {
			if interest.sourceChanged(change.changedSources) {
				sub.checkAccess()
			}
			if interest.accepts(change) {
				sub.invalidateLocked(index, change)
			}
		}
	}
}

func (h *runtimeEventHub) publishTo(sub *runtimeSubscription, index int, paths []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, live := h.subscriptions[sub]; live {
		sub.invalidateLocked(index, catalogChange{paths: paths})
	}
}

func (h *runtimeEventHub) resync() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subscriptions {
		sub.checkAccess()
		sub.requestResyncLocked(protocol.ResyncGap, nil)
	}
}

// Drain a pending resync even if no producer ever publishes again.
func (h *runtimeEventHub) drained(sub *runtimeSubscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, live := h.subscriptions[sub]; live && sub.stalled != nil {
		sub.requestResyncLocked(protocol.ResyncOverload, sub.stalled)
	}
}

func (s *runtimeSubscription) invalidateLocked(index int, change catalogChange) {
	interest := s.interests[index]
	paths, matched := interest.paths(change.paths)
	if !matched {
		return
	}
	if s.stalled == nil {
		data := &protocol.Invalidation{Topic: interest.topic.Clone(), ChangedPaths: paths, At: time.Now().UTC()}
		if change.ref.ID != "" {
			data.Ref = new(change.ref)
		} else if change.session != "" {
			data.Ref = &protocol.Ref{Type: "Session", ID: change.session}
		}
		select {
		case s.events <- catalogUpdate{event: protocol.CatalogEvent{Invalidate: data}, session: change.session, previous: change.previous}:
			return
		default:
			s.stalled = make([]bool, len(s.interests))
		}
	}
	s.stalled[index] = true
}

func (s *runtimeSubscription) requestResyncLocked(reason protocol.ResyncReason, filter []bool) {
	topics := make([]protocol.Topic, 0, len(s.interests))
	for i, interest := range s.interests {
		if filter == nil || filter[i] {
			topics = append(topics, interest.topic.Clone())
		}
	}
	select {
	case s.events <- catalogUpdate{event: protocol.CatalogEvent{Resync: &protocol.CatalogResync{Reason: reason, Topics: topics}}}:
		s.stalled = nil
	default:
		if filter == nil {
			s.stalled = make([]bool, len(s.interests))
			for i := range s.stalled {
				s.stalled[i] = true
			}
		}
	}
}

// Access checks read the current installation and Frame grants outside the
// hub lock. They must still run when the notification queue is already full.
func (s *runtimeSubscription) checkAccess() {
	select {
	case s.recheck <- struct{}{}:
	default:
	}
}
