package terminal

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

// The live window may have retired finished blocks that the view still holds.
// Reveal those before asking the Runtime for another page.
func (a *app) loadEarlier() {
	state := &a.lifecycle.state
	if state.cleared || a.transcript.echoed {
		return
	}
	if a.transcript.trimmed {
		a.showEarlier(state.View)
		return
	}
	key, cursor := state.Info.Key(), state.Items.NextCursor
	if cursor == "" {
		return
	}
	a.tasks.session(earlierMessagesOperation, func(ctx context.Context) (conversation.HistoryPage, error) {
		return a.runtime.ReadEarlier(ctx, key, cursor)
	}, func(page conversation.HistoryPage, err error) {
		if state.cleared || a.transcript.echoed || key != state.Info.Key() || cursor != state.Items.NextCursor {
			return
		}
		if err != nil {
			warnFailed(a.status, "load earlier messages", err)
			return
		}
		a.showEarlier(state.WithEarlier(page))
	})
}

// Prepending history keeps the same watch, live previews and draft.
func (a *app) showEarlier(view conversation.View) {
	transcript, err := a.lifecycle.renderWithPreviews(view, a.transcript, "", true)
	if err != nil {
		warnFailed(a.status, "show earlier messages", err)
		return
	}
	a.reader.restoreSource(transcript.restoreReading(a.transcript, a.reader.source))
	a.lifecycle.adopt(view)
	a.replaceTranscript(transcript).Close()
	if a.steering.follow() {
		a.steering.goOn()
	}
	if view.Items.NextCursor == "" {
		a.flashPrompt("start of conversation loaded")
	} else {
		a.flashPrompt(fmt.Sprintf("earlier messages loaded · %d items", len(view.Items.Data)))
	}
}
