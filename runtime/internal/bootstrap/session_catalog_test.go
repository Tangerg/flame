package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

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
	if card.LastRootID != "" {
		target.ExpectedLatestRootID = new(card.LastRootID)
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
