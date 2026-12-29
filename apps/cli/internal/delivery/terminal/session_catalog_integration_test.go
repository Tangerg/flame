package terminal

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

type heldSessionPreview struct {
	*runtimebinding.Connection
	destinationID string
	read          heldSessionRead
}

func (p *heldSessionPreview) GetSession(ctx context.Context, id string) (conversation.View, error) {
	snapshot, err := p.Connection.GetSession(ctx, id)
	if err == nil && id == p.destinationID {
		err = p.read.wait(ctx)
	}
	return snapshot, err
}

func TestSessionCatalogKeepsThePreviewWhenAnotherSessionChanges(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	target, err := connection.CreateSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	title := "Selected session"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: target.ID, Version: target.Version, Title: &title,
	}); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	host := openSessionNavigationTerminal(t, &heldSessionPreview{
		Connection: connection, destinationID: target.ID, read: heldSessionRead{release: release},
	}, source)
	invokeTerminalAction(t, host, "/sessions")
	host.Shows(t, "search sessions")
	if !host.Type("a:" + title) {
		t.Fatal("terminal refused to filter sessions")
	}
	host.Shows(t, "❯ ○ "+title)
	select {
	case release <- struct{}{}:
	case <-ctx.Done():
		t.Fatal("terminal did not request the selected preview")
	}
	host.Shows(t, "No runs yet")
	created, err := connection.CreateSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	similar := title + " two"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: created.ID, Version: created.Version, Title: &similar,
	}); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, similar)
	host.Shows(t, "❯ ○ "+title+" ")
	host.Shows(t, "No runs yet")
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused to open the selected session")
	}
	close(release)
	host.Shows(t, "Flame  "+title)
}

func TestSessionCatalogRefreshKeepsItsSearchAndSelectedSession(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	create := func(title string) protocol.Session {
		t.Helper()
		created, err := connection.CreateSession(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if title == "" {
			return created
		}
		updated, err := connection.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: created.ID, Version: created.Version, Title: &title,
		})
		if err != nil {
			t.Fatal(err)
		}
		return updated
	}
	older := create("Navigation candidate A")
	newer := create("Navigation candidate B")
	for range conversation.MaximumPageRows {
		create("")
	}
	const incoming = "Navigation candidate C"
	captured := make(chan context.Context, 1)
	release := make(chan struct{})
	favorited := make(chan string, 1)
	backend := &heldSessionCatalog{
		Connection: connection, title: incoming, captured: captured, release: release, favorited: favorited,
	}
	host := openSessionNavigationTerminal(t, backend, source)
	if !host.Send(input.Key{Code: input.Character, Rune: 'r', Mods: input.Ctrl}) {
		t.Fatal("terminal refused to open Sessions")
	}
	host.Shows(t, "alt+l more")
	if !host.Send(input.Key{Code: input.Character, Rune: 'l', Mods: input.Alt}) {
		t.Fatal("terminal refused to load the next Session page")
	}
	host.Hides(t, "alt+l more")
	const search = "navigation candidate"
	if !host.Type(search) {
		t.Fatal("terminal refused to search loaded Sessions")
	}
	host.Shows(t, "❯ ○ "+newer.Title)
	if !host.Press(input.Down) {
		t.Fatal("terminal refused to choose the older Session")
	}
	host.Shows(t, "❯ ○ "+older.Title)
	create(incoming)
	awaitSessionRead(t, ctx, captured, "updated Session catalog")
	host.Shows(t, search)
	host.Shows(t, "❯ ○ "+older.Title)
	if !host.Send(input.Key{Code: input.Character, Rune: 'f', Mods: input.Alt}) {
		t.Fatal("terminal refused to favorite the selected Session")
	}
	select {
	case id := <-favorited:
		if id != older.ID {
			t.Fatalf("favorited %s, want %s", id, older.ID)
		}
	case <-ctx.Done():
		t.Fatal("the favorite did not commit during the catalog read")
	}
	close(release)
	host.Shows(t, incoming)
	host.Shows(t, search)
	host.Shows(t, "❯ ○ * "+older.Title)
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused to open the selected Session")
	}
	host.Shows(t, "Flame  "+older.Title)
}

func TestFavoriteUsesTheVersionShownInTheCatalog(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	created, err := connection.CreateSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	const title = "Displayed session"
	target, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: created.ID, Version: created.Version, Title: new(title),
	})
	if err != nil {
		t.Fatal(err)
	}
	captured := make(chan context.Context, 1)
	release := make(chan struct{})
	defer close(release)
	const incoming = "Renamed elsewhere"
	host := openSessionNavigationTerminal(t, &heldSessionCatalog{
		Connection: connection, title: incoming, captured: captured, release: release, favorited: make(chan string, 1),
	}, source)
	invokeTerminalAction(t, host, "/sessions")
	host.Shows(t, "search sessions")
	if !host.Type("a:" + title) {
		t.Fatal("terminal refused to filter sessions")
	}
	host.Shows(t, "❯ ○ "+title)

	// Hold catalog refreshes while a second client pins and unpins the same row.
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
		SessionID: target.ID, Version: target.Version, Title: new(incoming),
	}); err != nil {
		t.Fatal(err)
	}
	awaitSessionRead(t, ctx, captured, "renamed Session")
	info, err := connection.ReadSessionInfo(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	current := info.Preferences
	for _, pin := range []bool{true, false} {
		current, err = connection.SetFavorite(ctx, protocol.SetFavoriteRequest{
			SessionID: target.ID, Preferences: protocol.Preferences{Version: current.Version, Favorite: pin},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	host.Shows(t, "❯ ○ "+title)
	if !host.Send(input.Key{Code: input.Character, Rune: 'f', Mods: input.Alt}) {
		t.Fatal("terminal refused to favorite the selected Session")
	}
	host.Shows(t, "could not change the favorite")
	saved, err := connection.ReadSessionInfo(ctx, target.ID)
	if err != nil || saved.Preferences != current {
		t.Fatalf("superseded favorite changed preferences: %+v, want %+v, err %v", saved.Preferences, current, err)
	}
}

type heldSessionCatalog struct {
	*runtimebinding.Connection
	title     string
	captured  chan<- context.Context
	release   <-chan struct{}
	favorited chan<- string
}

func (c *heldSessionCatalog) SetFavorite(ctx context.Context, request protocol.SetFavoriteRequest) (protocol.Preferences, error) {
	saved, err := c.Connection.SetFavorite(ctx, request)
	if err == nil && saved.Favorite {
		c.favorited <- request.SessionID
	}
	return saved, err
}

func (c *heldSessionCatalog) ListSessions(ctx context.Context, query conversation.SessionQuery) (conversation.SessionPage, error) {
	page, err := c.Connection.ListSessions(ctx, query)
	if err != nil || !slices.ContainsFunc(page.Items, func(entry conversation.Card) bool { return entry.Title == c.title }) {
		return page, err
	}
	select {
	case c.captured <- ctx:
	default:
	}
	select {
	case <-c.release:
		return page, nil
	case <-ctx.Done():
		return conversation.SessionPage{}, context.Cause(ctx)
	}
}

func TestSessionCatalogFindsTheModelBeforeAnyRun(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	ctx := t.Context()
	session, err := connection.CreateSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	title := "Design notes"
	if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{SessionID: session.ID, Version: session.Version, Title: &title}); err != nil {
		t.Fatal(err)
	}
	info, err := connection.ReadSessionInfo(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	model := protocol.SessionModel{Provider: "deepseek", Model: "deepseek-v4-pro"}
	if _, err := connection.SetSessionDefaults(ctx, protocol.SetSessionDefaultsRequest{
		SessionID: session.ID, Version: info.Defaults.Version, Model: protocol.Set(model),
	}); err != nil {
		t.Fatal(err)
	}
	host := openSessionNavigationTerminal(t, connection, source)
	invokeTerminalAction(t, host, "/sessions")
	host.Shows(t, title)
	if !host.Type("m:" + model.Provider + "/" + model.Model) {
		t.Fatal("terminal refused to search by model")
	}
	host.Shows(t, "❯ ○ "+title)
	host.Shows(t, "No runs yet")
}
