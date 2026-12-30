package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestSessionCreationReplayAfterReusingTheRequestBuffer(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	buffer := []byte(`{"title":"First","isolated":false}`)
	var request protocol.CreateSessionRequest
	members, err := protocol.DecodeRequest(buffer, &request)
	if err != nil {
		t.Fatal(err)
	}
	key := fixtureCommandKey("create")
	created := r.must(delivery.SessionsCreate, request, key).(*protocol.SessionInfo)
	copy(buffer, `{"title":"Other","isolated":false}`)
	original, err := members.CanonicalDocument()
	if err != nil {
		t.Fatal(err)
	}
	result := r.Endpoint().InvokeWire(t.Context(), delivery.SessionsCreate, original.Bytes(), protocol.CommandOptions{IdempotencyKey: key})
	replayed, err := result.Response[*protocol.SessionInfo](string(delivery.SessionsCreate))
	if err != nil || replayed.ID != created.ID || replayed.Title != "First" {
		t.Fatalf("replay after buffer reuse: %+v, %v", replayed, err)
	}
}

func TestSessionCatalogContinuesAfterFavoriteWithLiteralSearch(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Session catalog"}, fixtureCommandKey("catalog-project")).(*protocol.Project)
	workspace := t.TempDir()
	create := func(key, title string, workspace string, projectID string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			Title: title, WorkspaceID: testWorkspaceID(t, r.api, workspace), ProjectID: projectID,
		}}, key).(*protocol.SessionInfo)
	}
	favorite := create(fixtureCommandKey("catalog-favorite"), `Résumé 100\%_ favorite`, workspace, project.ID)
	pin := protocol.SetFavoriteRequest{SessionID: favorite.ID, Preferences: protocol.Preferences{Version: favorite.Preferences.Version, Favorite: true}}
	saved := r.must(delivery.SessionsSetFavorite, pin, fixtureCommandKey("catalog-set-favorite")).(*protocol.Preferences)
	r.mustFail(delivery.SessionsSetFavorite, pin, fixtureCommandKey("stale-pin"), protocol.ErrVersionConflict)
	if replay := r.must(delivery.SessionsSetFavorite, pin, fixtureCommandKey("catalog-set-favorite")).(*protocol.Preferences); *replay != *saved {
		t.Fatalf("pin replay advanced the version: %+v, originally %+v", replay, saved)
	}
	current := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: favorite.ID}, "").(*protocol.SessionInfo)
	if !saved.Favorite || saved.Version == favorite.Preferences.Version || current.Preferences != *saved ||
		current.Version != favorite.Version || !current.UpdatedAt.Equal(favorite.UpdatedAt) || !current.LastActivityAt.Equal(favorite.LastActivityAt) {
		t.Fatalf("pin changed session metadata or lost the preference: before=%+v after=%+v", favorite, current)
	}
	renamed := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: favorite.ID, Version: favorite.Version, Title: new(favorite.Title + " changed")}, fixtureCommandKey("catalog-rename")).(*protocol.Session)
	afterRename := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: favorite.ID}, "").(*protocol.SessionInfo)
	if afterRename.Preferences != *saved || *renamed != afterRename.Session || !renamed.LastActivityAt.Equal(favorite.LastActivityAt) {
		t.Fatalf("rename changed preferences or activity: %+v", renamed)
	}
	older := create(fixtureCommandKey("catalog-older"), `Résumé 100\%_ older`, workspace, project.ID)
	newer := create(fixtureCommandKey("catalog-newer"), `Résumé 100\%_ newer`, workspace, project.ID)
	create(fixtureCommandKey("catalog-wildcard"), `Résumé 100\XX wildcard`, workspace, project.ID)
	create(fixtureCommandKey("catalog-other-project"), `Résumé 100\%_ outside project`, workspace, "")
	create("catalog-other-workspace", `Résumé 100\%_ outside workspace`, t.TempDir(), project.ID)

	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: older.ID, Version: older.Version, Title: new(older.Title + " renamed")}, fixtureCommandKey("catalog-rename-old"))
	query := protocol.ListSessionsRequest{
		PageQuery: protocol.PageQuery{Limit: new(1)}, Search: `RÉSUMÉ 100\%_`,
		ProjectID: project.ID, WorkspaceID: favorite.WorkspaceID,
	}
	unpinned := query
	unpinned.Favorite = new(false)
	unpinned.Activity = protocol.SessionStatusIdle
	unpinned.HasFailedChild = new(false)
	page := r.must(delivery.SessionsList, unpinned, "").(*protocol.Page[protocol.SessionCard])
	if len(page.Data) != 1 || page.Data[0].ID != newer.ID || page.NextCursor == "" {
		t.Fatalf("the filtered catalog did not start with the newest unpinned conversation: %+v", page)
	}
	continuation := unpinned
	continuation.Cursor = page.NextCursor
	continuation.Limit = new(5)
	poMCPOpen(t, testRuntimeConfig(t)).mustFail(delivery.SessionsList, continuation, "", protocol.ErrCursorInvalid)
	next := r.must(delivery.SessionsList, continuation, "").(*protocol.Page[protocol.SessionCard])
	if len(next.Data) != 1 || next.Data[0].ID != older.ID || next.NextCursor != "" {
		t.Fatalf("resized page lost the original position: %+v", next)
	}
	changedFilter := query
	changedFilter.Cursor = page.NextCursor
	r.mustFail(delivery.SessionsList, changedFilter, "", protocol.ErrCursorInvalid)
	for _, want := range []string{favorite.ID, newer.ID, older.ID} {
		page := r.must(delivery.SessionsList, query, "").(*protocol.Page[protocol.SessionCard])
		if len(page.Data) != 1 || page.Data[0].ID != want {
			t.Fatalf("sessions.list returned %+v; want only %s", page.Data, want)
		}
		if (page.NextCursor != "") != (want != older.ID) {
			t.Fatalf("Session %s returned unexpected continuation %q", want, page.NextCursor)
		}
		query.Cursor = page.NextCursor
		if want == favorite.ID {
			r.must(delivery.SessionsDelete, deletionRequest(t, r.api, want), fixtureCommandKey("catalog-remove-anchor"))
		}
	}
	// A later page cannot repeat a pin that moved down or include a
	// conversation opened after the favorite boundary.
	pin = protocol.SetFavoriteRequest{SessionID: older.ID, Preferences: protocol.Preferences{Version: older.Preferences.Version, Favorite: true}}
	pinned := r.must(delivery.SessionsSetFavorite, pin, fixtureCommandKey("pin-older-conversation")).(*protocol.Preferences)
	query.Cursor = ""
	head := r.must(delivery.SessionsList, query, "").(*protocol.Page[protocol.SessionCard])
	if len(head.Data) != 1 || head.Data[0].ID != older.ID || head.Data[0].Preferences != *pinned || head.NextCursor == "" {
		t.Fatalf("missing pin or wrong preference version: %+v", head)
	}
	pin.Version, pin.Favorite = head.Data[0].Preferences.Version, false
	r.must(delivery.SessionsSetFavorite, pin, fixtureCommandKey("move-pin-to-recent"))
	create(fixtureCommandKey("catalog-later-unpinned"), `Résumé 100\%_ opened later`, workspace, project.ID)
	query.PageQuery = protocol.PageQuery{Cursor: head.NextCursor}
	tail := r.must(delivery.SessionsList, query, "").(*protocol.Page[protocol.SessionCard])
	if len(tail.Data) != 1 || tail.Data[0].ID != newer.ID || tail.NextCursor != "" {
		t.Fatalf("changed catalog crossed the first read: %+v", tail)
	}
}

func deletionRequest(t *testing.T, api *protocolFixture, id string) protocol.DeleteSessionRequest {
	t.Helper()
	current, err := api.query[*protocol.SessionInfo](t.Context(), "sessions.get", protocol.GetSessionRequest{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return deletionFrom(current.SessionCard)
}

func deletionFrom(card protocol.SessionCard) protocol.DeleteSessionRequest {
	target := protocol.DeleteSessionRequest{SessionKey: protocol.SessionKey{SessionID: card.ID, HistoryID: card.HistoryID}, Version: card.Version}
	if card.LastRoot != nil {
		target.ExpectedLatestRootID = new(card.LastRoot.ID)
	}
	return target
}

func TestDeletionProtectsTheReviewedHistory(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	opened := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Reviewed history"}}, "review-session-to-delete").(*protocol.SessionInfo)
	original := deletionFrom(opened.SessionCard)
	foreign := original
	foreign.HistoryID = "another-history"
	r.mustFail(delivery.SessionsDelete, foreign, "delete-another-history", protocol.ErrHistoryChanged)
	changed := original
	changed.ExpectedLatestRootID = new("another-root")
	r.mustFail(delivery.SessionsDelete, changed, fixtureCommandKey("delete-another-root"), protocol.ErrVersionConflict)
	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: opened.ID, Version: opened.Version, Title: new("renamed after review")}, "rename-before-deletion")
	r.mustFail(delivery.SessionsDelete, original, fixtureCommandKey("delete-before-rename"), protocol.ErrVersionConflict)
	target := deletionRequest(t, r.api, opened.ID)
	removed := r.must(delivery.SessionsDelete, target, "delete-reviewed-history").(*protocol.Removed)
	replay := r.must(delivery.SessionsDelete, target, "delete-reviewed-history").(*protocol.Removed)
	if removed.ID != opened.ID || removed.RemovedAt.IsZero() || *replay != *removed {
		t.Fatalf("deletion receipts = %+v, %+v", removed, replay)
	}
	r.mustFail(delivery.SessionsDelete, target, fixtureCommandKey("delete-absent-session"), protocol.ErrNotFound)
}

func TestSessionCatalogDoesNotRepeatARolledBackConversation(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	create := func(title string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
			SessionDestination: protocol.SessionDestination{Title: title},
		}, fixtureCommandKey(title)).(*protocol.SessionInfo)
	}
	older := create("Older")
	newer := create("Newer")
	r.runText(older.ID, "A turn to discard.", fixtureCommandKey("catalog-turn"))

	page := func(cursor string, limit int) *protocol.Page[protocol.SessionCard] {
		t.Helper()
		return r.must(delivery.SessionsList, protocol.ListSessionsRequest{
			PageQuery: protocol.PageQuery{Limit: new(limit), Cursor: cursor},
		}, "").(*protocol.Page[protocol.SessionCard])
	}
	first := page("", 1)
	if len(first.Data) != 1 || first.Data[0].ID != older.ID || first.NextCursor == "" {
		t.Fatalf("first page: %+v", first)
	}
	rollback := reviewRollback(t, r.Endpoint(), older.ID, "", protocol.RollbackHistory)
	if _, err := callSessionRollback(t.Context(), r.Endpoint(), rollback, fixtureCommandKey("discard-catalog-turn")); err != nil {
		t.Fatal(err)
	}
	next := page(first.NextCursor, 3)
	if len(next.Data) != 1 || next.Data[0].ID != newer.ID || next.NextCursor != "" {
		t.Fatalf("continued page repeated the conversation whose last turn was removed: %+v", next)
	}
	refreshed := page("", 3)
	if len(refreshed.Data) != 2 || refreshed.Data[0].ID != newer.ID || refreshed.Data[1].ID != older.ID {
		t.Fatalf("refreshed order: %+v", refreshed)
	}
	changed := refreshed.Data[1]
	if changed.HistoryID == older.HistoryID || changed.LastRoot != nil ||
		changed.Preferences.Version == older.Preferences.Version || changed.Preferences.Favorite != older.Preferences.Favorite {
		t.Fatalf("rolled-back card: %+v", changed)
	}
}

func TestSessionCatalogRestoresTheArchivedFavoriteWithTheHistory(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	opened := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Original"}}, fixtureCommandKey("catalog-original")).(*protocol.SessionInfo)
	pin := protocol.SetFavoriteRequest{SessionID: opened.ID, Preferences: protocol.Preferences{Version: opened.Preferences.Version, Favorite: true}}
	favorite := r.must(delivery.SessionsSetFavorite, pin, fixtureCommandKey("catalog-pin")).(*protocol.Preferences)
	archive, err := r.api.exportArchive(t.Context(), opened.ID)
	if err != nil {
		t.Fatal(err)
	}
	unpin := protocol.SetFavoriteRequest{SessionID: opened.ID, Preferences: protocol.Preferences{Version: favorite.Version, Favorite: false}}
	current := r.must(delivery.SessionsSetFavorite, unpin, fixtureCommandKey("catalog-unpin")).(*protocol.Preferences)
	restore := func() *protocol.SessionInfo {
		t.Helper()
		restored, err := restoreArchive(t.Context(), r.Endpoint(), *archive)
		if err != nil {
			t.Fatal(err)
		}
		info := r.sessionInfo(opened.ID)
		if info.HistoryID != restored.Session.HistoryID || !info.Preferences.Favorite {
			t.Fatalf("restored card: %+v", info.SessionCard)
		}
		return info
	}
	replaced := restore()
	unpin.Version = current.Version
	r.mustFail(delivery.SessionsSetFavorite, unpin, fixtureCommandKey("catalog-stale"), protocol.ErrVersionConflict)
	r.must(delivery.SessionsDelete, deletionFrom(replaced.SessionCard), fixtureCommandKey("catalog-delete"))
	created := restore()
	restarted := reopenPluginRuntime(t, r, &cfg)
	if latest := restarted.sessionInfo(opened.ID); latest.Preferences != created.Preferences || latest.HistoryID != created.HistoryID {
		t.Fatalf("reopened card: %+v, want %+v", latest.SessionCard, created.SessionCard)
	}
}

func TestForkInheritsResultsWithoutAdvancingActivity(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, _ := openProtocolRuntime(t, newReplyStub("done"))
	endpoint, ctx := host.Endpoint(), t.Context()
	parent, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, t.TempDir())}})
	if err != nil {
		t.Fatal(err)
	}
	start := func(id string) string {
		t.Helper()
		opening, events, err := api.startObserved(ctx, id, []protocol.InputBlock{{Kind: protocol.InputText, Text: "answer here"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, "completed turn")
		return opening.RunID
	}
	from := start(parent.ID)
	archive, err := api.exportArchive(ctx, parent.ID)
	if err != nil || len(archive.Runs) != 1 {
		t.Fatalf("export original turn: %v", err)
	}
	// The source computer's clock is ahead of the one doing the fork.
	archive.Runs[0].EndedAt = archive.Runs[0].EndedAt.AddDate(1, 0, 0)
	if _, err := restoreArchive(ctx, endpoint, *archive); err != nil {
		t.Fatal(err)
	}
	preview := reviewFork(t, endpoint, parent.ID, from, "copy", false)
	fork, err := endpoint.Call[protocol.Confirmation, *protocol.Forked](ctx, "history.fork", protocol.Confirmation{Preview: preview.Preview}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("inherit-work")})
	if err != nil {
		t.Fatal(err)
	}
	read := func() *protocol.SessionInfo {
		t.Helper()
		info, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: fork.Session.ID})
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	inherited := read()
	if inherited.LastRoot == nil || !inherited.LastRoot.Inherited || !inherited.LastActivityAt.Equal(inherited.CreatedAt) {
		t.Fatalf("copied root %q, activity %v, want fork creation %v", inherited.LastRootID(), inherited.LastActivityAt, inherited.CreatedAt)
	}
	local := start(inherited.ID)
	current := read()
	if current.LastRootID() != local || current.LastRoot.Inherited || !current.LastActivityAt.Before(archive.Runs[0].EndedAt) {
		t.Errorf("local root %q at %v, want %q before imported time", current.LastRootID(), current.LastActivityAt, local)
	}
	saved, err := api.exportArchive(ctx, inherited.ID)
	if err != nil || saved.Session.InheritedThrough != inherited.LastRootID() {
		t.Fatalf("export lost inherited work: %v", err)
	}
	if _, err := restoreArchive(ctx, endpoint, *saved); err != nil {
		t.Fatal(err)
	}
	restored := read()
	if restored.LastRootID() != local || restored.LastRoot.Inherited || !restored.LastActivityAt.Equal(current.LastActivityAt) {
		t.Fatalf("restore changed which turn belongs to the fork: %+v", restored.Session)
	}
	proposal := reviewRollback(t, endpoint, inherited.ID, inherited.LastRootID(), protocol.RollbackHistory)
	if _, err := callSessionRollback(ctx, endpoint, proposal, fixtureCommandKey("rollback-to-inherited")); err != nil {
		t.Fatal(err)
	}
	rolled := read()
	if rolled.LastRootID() != inherited.LastRootID() || !rolled.LastRoot.Inherited || !rolled.LastActivityAt.Equal(rolled.CreatedAt) {
		t.Fatalf("rollback resurfaced inherited activity: %+v", rolled.Session)
	}
	saved.Session.InheritedThrough = "missing-root"
	if _, err := previewArchive(ctx, endpoint, *saved, ""); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("unknown inherited boundary: %v", err)
	}
}
