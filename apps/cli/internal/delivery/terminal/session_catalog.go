package terminal

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
)

type sessionCatalog struct {
	items     []conversation.Session
	traversal pagination.Traversal
}

func (c *sessionCatalog) appendPage(page conversation.SessionPage) error {
	seen := make(map[string]struct{}, len(c.items)+len(page.Items))
	for _, item := range c.items {
		seen[item.ID] = struct{}{}
	}
	for _, item := range page.Items {
		if _, duplicate := seen[item.ID]; duplicate {
			return fmt.Errorf("session page repeats previously loaded id %q", item.ID)
		}
		seen[item.ID] = struct{}{}
	}
	if err := c.traversal.Advance(page.NextCursor); err != nil {
		return fmt.Errorf("session catalog: %w", err)
	}
	c.items = append(c.items, page.Items...)
	return nil
}

type sessionCatalogIntent uint8

const (
	openSessionCatalog sessionCatalogIntent = iota
	extendSessionCatalog
	refreshSessionCatalog
)

func (b *sessionBrowser) ShowSessions() {
	if b.observing() {
		b.notify("finish or cancel the current run before switching sessions")
		return
	}
	if !b.dialog.Open() {
		b.loadSessionCatalog(openSessionCatalog)
	}
}

func (b *sessionBrowser) loadMoreSessions() {
	if b.pane.catalog.traversal.Cursor() == "" {
		b.notify("all sessions are already loaded")
		return
	}
	b.loadSessionCatalog(extendSessionCatalog)
}

func (b *sessionBrowser) refreshOpenCatalog() {
	if b.dialog.Open() || b.tasks.operations.Active(sessionCatalogOperation) {
		b.loadSessionCatalog(refreshSessionCatalog)
	}
}

func (b *sessionBrowser) dismissCatalog() {
	b.tasks.operations.Cancel(sessionCatalogOperation)
	b.catalogRefreshPending = false
	b.dialog.Dismiss()
}

func (b *sessionBrowser) loadSessionCatalog(intent sessionCatalogIntent) {
	active := b.tasks.operations.Active(sessionCatalogOperation)
	replacingRefresh := active && intent == extendSessionCatalog && b.catalogIntent == refreshSessionCatalog
	if active && !replacingRefresh {
		if intent == refreshSessionCatalog {
			b.catalogRefreshPending = true
		} else {
			b.notify(sessionCatalogOperation.busy().Error())
		}
		return
	}
	var base sessionCatalog
	pages := 1
	switch intent {
	case openSessionCatalog:
		b.pane.Reset()
	case extendSessionCatalog:
		pages = b.pane.catalog.traversal.Pages() + 1
		if !replacingRefresh {
			base = b.pane.catalog
		}
	case refreshSessionCatalog:
		pages = b.pane.catalog.traversal.Pages()
	}
	if intent != refreshSessionCatalog {
		b.notify("loading sessions")
	}
	slot := sessionCatalogOperation
	if replacingRefresh {
		slot = slot.superseding()
	}
	b.startCatalogRead(slot, intent, base, pages)
}

func (b *sessionBrowser) startCatalogRead(slot operationSlot, intent sessionCatalogIntent, base sessionCatalog, pages int) {
	b.catalogRefreshPending = false
	b.catalogIntent = intent
	b.tasks.application(slot,
		func(ctx context.Context) (sessionCatalog, error) {
			return b.readSessionCatalog(ctx, base, pages)
		},
		func(catalog sessionCatalog, err error) {
			// An edit can move a Session from an unread page into one already
			// read. Only the fresh prefix can establish that a selection disappeared.
			if b.catalogRefreshPending {
				b.startCatalogRead(sessionCatalogOperation, intent, sessionCatalog{}, pages)
				return
			}
			if err != nil {
				b.notify("could not load sessions: " + err.Error())
				return
			}
			b.pane.SetCatalog(catalog)
			if intent == openSessionCatalog {
				b.dialog.Show()
			}
			if intent != refreshSessionCatalog {
				b.status.note("choose a session")
			}
		},
	)
}

func (b *sessionBrowser) readSessionCatalog(ctx context.Context, catalog sessionCatalog, pages int) (sessionCatalog, error) {
	catalog.items = slices.Clone(catalog.items)
	catalog.traversal = catalog.traversal.Clone()
	for catalog.traversal.Pages() < pages {
		page, err := b.runtime.ListSessions(ctx, conversation.SessionQuery{
			Cursor: catalog.traversal.Cursor(),
		})
		if err != nil {
			return sessionCatalog{}, err
		}
		if err := catalog.appendPage(page); err != nil {
			return sessionCatalog{}, err
		}
		if catalog.traversal.Cursor() == "" {
			break
		}
	}
	return catalog, nil
}
