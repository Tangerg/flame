package terminal

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Only sessions that this terminal left or gave work belong here.
type awaySessions map[string]protocol.SessionStatus

// waitingBehind counts the away sessions that need the user.
func (b *sessionBrowser) waitingBehind() int {
	count := 0
	for id, activity := range b.away {
		if b.needsInput(id, activity) {
			count++
		}
	}
	return count
}

// A paused queue may belong to a session that another client has since started.
func (b *sessionBrowser) needsInput(id string, activity protocol.SessionStatus) bool {
	return activity == protocol.SessionStatusWaiting ||
		activity == protocol.SessionStatusIdle && b.deliveries[id] == nil && b.workbench.Queue().WaitingCount(id) > 0
}

func (b *sessionBrowser) leave(id string) {
	b.away[id] = ""
	b.refreshAway(id)
}

func (b *sessionBrowser) forgetAway(id string) {
	b.tasks.operations.Cancel(awaySessionOperation.forTarget(id))
	if _, tracked := b.away[id]; tracked {
		delete(b.away, id)
		b.awaited(nil)
	}
}

func (b *sessionBrowser) followAway(event protocol.CatalogEvent) {
	for id := range b.away {
		if mayReferToSession(event, id) {
			b.refreshAway(id)
		}
	}
}

// A slow status read must not hold up a different session's request.
func (b *sessionBrowser) refreshAway(id string) {
	b.tasks.application(awaySessionOperation.forTarget(id), func(ctx context.Context) (protocol.SessionCard, error) {
		return b.runtime.ReadSessionCard(ctx, id)
	}, func(session protocol.SessionCard, err error) {
		// A failed read leaves the last status until the next notification or reconnect.
		switch {
		case errors.Is(err, conversation.ErrNotFound):
			b.forgetAway(id)
		case err == nil:
			b.showAway(session, false)
		}
	})
}

func (b *sessionBrowser) showAway(session protocol.SessionCard, queuePaused bool) {
	// Dispatch already has the idle view when it hands the queue back.
	if queuePaused {
		b.tasks.operations.Cancel(awaySessionOperation.forTarget(session.ID))
	}
	previous := b.away[session.ID]
	b.away[session.ID] = session.Activity
	if b.needsInput(session.ID, session.Activity) && (queuePaused || !b.needsInput(session.ID, previous)) {
		b.awaited(&session)
		return
	}
	b.awaited(nil)
}
