package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"sync"

	"github.com/Tangerg/flame/plugins/session-search/internal/history"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// follower brings the index to what Runtime has.
type follower struct {
	index *history.Index
	setup backend.Setup
	wake  chan struct{}

	mu sync.Mutex
	// Each change gets a number, so one that arrives while its Session is being
	// read asks for another read. A read that failed leaves its number for the
	// next round.
	changes uint64
	catalog uint64
	stale   map[string]uint64
}

func newFollower(index *history.Index, setup backend.Setup) *follower {
	return &follower{index: index, setup: setup, wake: make(chan struct{}, 1), changes: 1, catalog: 1, stale: make(map[string]uint64)}
}

// behind reports that the index lacks something Runtime has.
func (f *follower) behind() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.catalog != 0 || len(f.stale) > 0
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
	f.changes++
	if event.Invalidate != nil && event.Invalidate.Topic.SessionID != "" {
		f.stale[event.Invalidate.Topic.SessionID] = f.changes
	} else {
		f.catalog = f.changes
	}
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
	f.mu.Lock()
	catalog, stale := f.catalog, maps.Clone(f.stale)
	f.mu.Unlock()
	var failures []error
	if catalog != 0 {
		unread, err := f.readCatalog(ctx)
		if err != nil {
			return err
		}
		f.mu.Lock()
		if f.catalog == catalog {
			f.catalog = 0
		}
		for id, err := range unread {
			failures = append(failures, err)
			f.stale[id] = max(f.stale[id], catalog)
		}
		f.mu.Unlock()
	}
	for id, change := range stale {
		if err := f.refresh(ctx, id); err != nil {
			failures = append(failures, err)
			continue
		}
		f.mu.Lock()
		if f.stale[id] == change {
			delete(f.stale, id)
		}
		f.mu.Unlock()
	}
	return errors.Join(failures...)
}

// readCatalog reads every Session and returns why some could not be read.
func (f *follower) readCatalog(ctx context.Context) (unread map[string]error, err error) {
	var cards []protocol.SessionCard
	var pages pagination.Traversal
	for done := false; !done; done = pages.Cursor() == "" {
		page, err := f.setup.Runtime.ListSessions(ctx, protocol.ListSessionsRequest{PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}})
		if err != nil {
			return nil, err
		}
		cards = append(cards, page.Data...)
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, err
		}
	}
	ids := make([]string, len(cards))
	for i, card := range cards {
		ids[i] = card.ID
	}
	if err := f.index.Retain(ctx, ids); err != nil {
		return nil, err
	}
	unread = make(map[string]error)
	for _, card := range cards {
		if err := f.read(ctx, card); err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			unread[card.ID] = err
		}
	}
	return unread, nil
}

func (f *follower) refresh(ctx context.Context, id string) error {
	info, err := f.setup.Runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: id})
	if errors.Is(err, protocol.ErrNotFound) {
		return f.index.Forget(ctx, id)
	}
	if err != nil {
		return fmt.Errorf("session %s: %w", id, err)
	}
	return f.read(ctx, info.SessionCard)
}

func (f *follower) read(ctx context.Context, card protocol.SessionCard) error {
	session := history.Session{
		ID: card.ID, HistoryID: card.HistoryID, LastRoot: card.LastRootID(),
		Title: card.Title, ProjectID: card.ProjectID, WorkspaceID: card.WorkspaceID,
	}
	known, newest, err := f.index.Session(ctx, card.ID)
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
		return fmt.Errorf("session %s: %w", card.ID, err)
	}
	return nil
}

// said returns the messages after the ordinal. A message can still change until
// its Run has finished.
func (f *follower) said(ctx context.Context, key protocol.SessionKey, after int64) ([]history.Said, error) {
	var said []history.Said
	var pages pagination.Traversal
	for done := false; !done; done = pages.Cursor() == "" {
		page, err := f.setup.Runtime.ListItems(ctx, protocol.ListItemsRequest{
			SessionKey: key, PageQuery: protocol.PageQuery{Cursor: pages.Cursor()},
			Kind: []protocol.ItemKind{protocol.ItemUser, protocol.ItemAssistant}, Order: protocol.ItemOrderDesc, IncludeChildren: new(false),
		})
		if err != nil {
			return nil, err
		}
		finished := make(map[string]bool, len(page.Runs))
		for _, run := range page.Runs {
			finished[run.ID] = run.Status == protocol.RunStatusFinished
		}
		for _, item := range page.Data {
			ordinal, err := strconv.ParseInt(item.Ordinal, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("the ordinal of %s: %w", item.ID, err)
			}
			if ordinal <= after {
				return said, nil
			}
			if !finished[item.RunID] {
				continue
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
