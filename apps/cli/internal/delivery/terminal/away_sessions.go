package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// awaySessions are the ones that this terminal has left or given work, and
// whether each waits for the user. One that only another client uses does not
// belong here.
type awaySessions map[string]bool

func (s awaySessions) waiting() int {
	count := 0
	for _, waits := range s {
		if waits {
			count++
		}
	}
	return count
}

func (b *sessionBrowser) leave(id string) {
	b.away[id] = false
	b.refreshAway()
}

func (b *sessionBrowser) followAway(event protocol.CatalogEvent) {
	for id := range b.away {
		if mayReferToSession(event, id) {
			b.refreshAway()
			return
		}
	}
}

func (b *sessionBrowser) refreshAway() {
	b.tasks.application(awaySessionsOperation, b.readWaitingSessions, func(waiting []conversation.Session, err error) {
		if err != nil {
			// The next change asks again, as does the resync after a lost connection.
			return
		}
		sessions := make(map[string]conversation.Session, len(waiting))
		for _, session := range waiting {
			sessions[session.ID] = session
		}
		var asking []conversation.Session
		for id, waited := range b.away {
			session, waits := sessions[id]
			if waits && !waited {
				asking = append(asking, session)
			}
			b.away[id] = waits
		}
		b.awaited(asking)
	})
}

func (b *sessionBrowser) readWaitingSessions(ctx context.Context) ([]conversation.Session, error) {
	var waiting []conversation.Session
	query := conversation.SessionQuery{Status: protocol.SessionStatusWaiting, PageSize: conversation.MaximumPageSize()}
	for {
		page, err := b.runtime.ListSessions(ctx, query)
		if err != nil {
			return nil, err
		}
		waiting = append(waiting, page.Items...)
		if page.NextCursor == "" {
			return waiting, nil
		}
		query.Cursor = page.NextCursor
	}
}
