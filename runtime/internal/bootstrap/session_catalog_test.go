package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestSessionCatalogContinuesAfterFavoriteWithLiteralSearch(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Session catalog"}, "catalog-project").(*protocol.Project)
	workspace := protocol.WorkspaceRef{Path: t.TempDir()}
	create := func(key, title string, workspace protocol.WorkspaceRef, projectID string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
			Title: title, WorkspaceID: testWorkspaceID(t, r.api, workspace.Path), ProjectID: projectID,
		}, key).(*protocol.SessionInfo)
	}
	favorite := create("catalog-favorite", `Résumé 100\%_ favorite`, workspace, project.ID)
	pin := protocol.SetFavoriteRequest{SessionID: favorite.ID, Preferences: protocol.Preferences{Version: favorite.Preferences.Version, Favorite: true}}
	saved := r.must(delivery.SessionsSetFavorite, pin, "catalog-set-favorite").(*protocol.Preferences)
	r.mustFail(delivery.SessionsSetFavorite, pin, "stale-pin", protocol.ErrRevisionConflict)
	if replay := r.must(delivery.SessionsSetFavorite, pin, "catalog-set-favorite").(*protocol.Preferences); *replay != *saved {
		t.Fatalf("pin replay advanced the version: %+v, originally %+v", replay, saved)
	}
	current := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: favorite.ID}, "").(*protocol.SessionInfo)
	if !saved.Favorite || saved.Version == favorite.Preferences.Version || current.Preferences != *saved ||
		current.Version != favorite.Version || !current.UpdatedAt.Equal(favorite.UpdatedAt) || !current.LastActivityAt.Equal(favorite.LastActivityAt) {
		t.Fatalf("pin changed session metadata or lost the preference: before=%+v after=%+v", favorite, current)
	}
	renamed := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: favorite.ID, Version: favorite.Version, Title: new(favorite.Title + " changed")}, "catalog-rename").(*protocol.Session)
	afterRename := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: favorite.ID}, "").(*protocol.SessionInfo)
	if afterRename.Preferences != *saved || *renamed != afterRename.Session || !renamed.LastActivityAt.Equal(favorite.LastActivityAt) {
		t.Fatalf("rename changed preferences or activity: %+v", renamed)
	}
	older := create("catalog-older", `Résumé 100\%_ older`, workspace, project.ID)
	newer := create("catalog-newer", `Résumé 100\%_ newer`, workspace, project.ID)
	create("catalog-wildcard", `Résumé 100\XX wildcard`, workspace, project.ID)
	create("catalog-other-project", `Résumé 100\%_ outside project`, workspace, "")
	create("catalog-other-workspace", `Résumé 100\%_ outside workspace`, protocol.WorkspaceRef{Path: t.TempDir()}, project.ID)

	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: older.ID, Version: older.Version, Title: new(older.Title + " renamed")}, "catalog-rename-old")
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
	changedFilter := query
	changedFilter.Cursor = page.NextCursor
	r.mustFail(delivery.SessionsList, changedFilter, "", protocol.ErrInvalidParams)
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
			r.must(delivery.SessionsDelete, deletionRequest(t, r.api, want), "catalog-remove-anchor")
		}
	}
}

func deletionRequest(t *testing.T, api *protocolFixture, id string) protocol.DeleteSessionRequest {
	t.Helper()
	current, err := api.GetSession(t.Context(), id)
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
	opened := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Reviewed history"}, "review-session-to-delete").(*protocol.SessionInfo)
	original := deletionFrom(opened.SessionCard)
	foreign := original
	foreign.HistoryID = "another-history"
	r.mustFail(delivery.SessionsDelete, foreign, "delete-another-history", protocol.ErrHistoryChanged)
	changed := original
	changed.ExpectedLatestRootID = new("another-root")
	r.mustFail(delivery.SessionsDelete, changed, "delete-another-root", protocol.ErrRevisionConflict)
	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: opened.ID, Version: opened.Version, Title: new("renamed after review")}, "rename-before-deletion")
	r.mustFail(delivery.SessionsDelete, original, "delete-before-rename", protocol.ErrRevisionConflict)
	target := deletionRequest(t, r.api, opened.ID)
	removed := r.must(delivery.SessionsDelete, target, "delete-reviewed-history").(*protocol.Removed)
	replay := r.must(delivery.SessionsDelete, target, "delete-reviewed-history").(*protocol.Removed)
	if removed.ID != opened.ID || removed.RemovedAt.IsZero() || *replay != *removed {
		t.Fatalf("deletion receipts = %+v, %+v", removed, replay)
	}
	r.mustFail(delivery.SessionsDelete, target, "delete-absent-session", protocol.ErrSessionNotFound)
}
