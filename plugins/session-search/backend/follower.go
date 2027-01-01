package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/Tangerg/flame/plugins/session-search/internal/history"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// An empty SessionID from the subscription covers the entire catalog.
const allSessions = ""

// follower brings the index to what Runtime has.
type follower struct {
	index *history.Index
	setup backend.Setup
	wake  chan struct{}

	mu      sync.Mutex
	reading bool
	stale   map[string]bool
}

func newFollower(index *history.Index, setup backend.Setup) *follower {
	return &follower{index: index, setup: setup, wake: make(chan struct{}, 1), stale: map[string]bool{allSessions: true}}
}

// behind reports that the index lacks something Runtime has.
func (f *follower) behind() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reading || len(f.stale) > 0
}

func (f *follower) start(ctx context.Context) error {
	if f.setup.Runtime == nil {
		return errors.New("session search: the Runtime connection is required")
	}
	lifetime := f.setup.Lifetime
	calling, err := f.setup.Background(lifetime.Context())
	if err != nil {
		return err
	}
	return errors.Join(
		lifetime.Go(calling, func(ctx context.Context) {
			f.setup.Runtime.WatchRuntimeTopics(ctx, []protocol.Topic{{Name: protocol.TopicSessions}}, f.changed, func(err error) {
				slog.WarnContext(ctx, "session search: watch the sessions", "error", err)
			})
		}),
		lifetime.Go(calling, f.follow),
	)
}

func (f *follower) changed(event protocol.CatalogEvent) {
	f.mu.Lock()
	f.stale[event.SessionID()] = true
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

func (f *follower) follow(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-f.wake:
		}
		if err := f.catchUp(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "session search: read what was said", "error", err)
		}
	}
}

func (f *follower) catchUp(ctx context.Context) error {
	// Changes during this read belong to the next one, even for the same Session.
	f.mu.Lock()
	stale := f.stale
	f.stale = make(map[string]bool)
	f.reading = true
	f.mu.Unlock()

	unread := make(map[string]error)
	if stale[allSessions] {
		if err := f.readCatalog(ctx, unread); err != nil {
			unread[allSessions] = err
		}
	} else {
		for id := range stale {
			if err := f.refresh(ctx, id); err != nil {
				unread[id] = err
			}
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.reading = false
	var failures []error
	for id, err := range unread {
		f.stale[id] = true
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

func (f *follower) readCatalog(ctx context.Context, unread map[string]error) error {
	var ids []string
	var pages pagination.Traversal
	for done := false; !done; done = pages.Cursor() == "" {
		page, err := f.setup.Runtime.ListSessions(ctx, protocol.ListSessionsRequest{PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}})
		if err != nil {
			return err
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return err
		}
		for _, card := range page.Data {
			session, ok := searchable(card)
			if !ok {
				continue
			}
			ids = append(ids, session.ID)
			if err := f.read(ctx, session); err != nil {
				if ctx.Err() != nil {
					return err
				}
				unread[session.ID] = err
			}
		}
	}
	return f.index.Retain(ctx, ids)
}

func (f *follower) refresh(ctx context.Context, id string) error {
	info, err := f.setup.Runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: id})
	if errors.Is(err, protocol.ErrNotFound) {
		return f.index.Forget(ctx, id)
	}
	if err != nil {
		return fmt.Errorf("session %s: %w", id, err)
	}
	session, ok := searchable(info.SessionCard)
	if !ok {
		return f.index.Forget(ctx, id)
	}
	return f.read(ctx, session)
}

func searchable(card protocol.SessionCard) (history.Session, bool) {
	if card.LastRoot == nil {
		return history.Session{}, false
	}
	return history.Session{
		ID: card.ID, HistoryID: card.HistoryID, LastRoot: card.LastRoot.ID,
		Title: card.Title, ProjectID: card.ProjectID, WorkspaceID: card.WorkspaceID,
	}, true
}

func (f *follower) read(ctx context.Context, session history.Session) error {
	known, newest, err := f.index.Session(ctx, session.ID)
	if err != nil || known == session {
		return err
	}
	if known.HistoryID != session.HistoryID {
		newest = 0
	}
	var said []history.Said
	if known.HistoryID != session.HistoryID || known.LastRoot != session.LastRoot {
		said, err = f.said(ctx, session.Key(), newest)
	}
	if err == nil {
		err = f.index.Keep(ctx, session, said)
	}
	if err != nil {
		return fmt.Errorf("session %s: %w", session.ID, err)
	}
	return nil
}

// said returns the messages after the ordinal. A message can still change until
// its Run has finished.
func (f *follower) said(ctx context.Context, key protocol.SessionKey, after int64) ([]history.Said, error) {
	request := protocol.ListItemsRequest{
		SessionKey: key, AfterOrdinal: strconv.FormatInt(after, 10),
		Kind: []protocol.ItemKind{protocol.ItemUser, protocol.ItemAssistant}, Order: protocol.ItemOrderDesc, IncludeChildren: new(false),
	}
	var said []history.Said
	var pages pagination.Traversal
	for done := false; !done; done = pages.Cursor() == "" {
		request.Cursor = pages.Cursor()
		page, err := f.setup.Runtime.ListItems(ctx, request)
		if err != nil {
			return nil, err
		}
		finished := make(map[string]bool, len(page.Runs))
		for _, run := range page.Runs {
			finished[run.ID] = run.Status == protocol.RunStatusFinished
		}
		for _, item := range page.Data {
			if !finished[item.RunID] {
				continue
			}
			ordinal, err := strconv.ParseInt(item.Ordinal, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("the ordinal of %s: %w", item.ID, err)
			}
			message := history.Message{ItemID: item.ID, Ordinal: ordinal, Author: item.Kind, SentAt: item.CreatedAt}
			if visible := message.Visible(messageText(item)); strings.TrimSpace(visible) != "" {
				said = append(said, history.Said{Message: message, VisibleText: visible})
			}
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, err
		}
	}
	return said, nil
}

func messageText(item protocol.Item) string {
	var parts []string
	for _, block := range item.Body.Blocks {
		if block.Kind == protocol.BlockText || block.Kind == protocol.BlockExcerpt {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n")
}
