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
	create := func(key, title string, workspace protocol.WorkspaceRef, projectID string) *protocol.Session {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
			Title: title, Workspace: &workspace, ProjectID: projectID,
		}, key).(*protocol.Session)
	}
	favorite := create("catalog-favorite", `Résumé 100\%_ favorite`, workspace, project.ID)
	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: favorite.ID, ExpectedRevision: favorite.Revision, Favorite: new(true),
	}, "catalog-set-favorite")
	older := create("catalog-older", `Résumé 100\%_ older`, workspace, project.ID)
	newer := create("catalog-newer", `Résumé 100\%_ newer`, workspace, project.ID)
	create("catalog-wildcard", `Résumé 100\XX wildcard`, workspace, project.ID)
	create("catalog-other-project", `Résumé 100\%_ outside project`, workspace, "")
	create("catalog-other-workspace", `Résumé 100\%_ outside workspace`, protocol.WorkspaceRef{Path: t.TempDir()}, project.ID)

	query := protocol.ListSessionsRequest{
		PageQuery: protocol.PageQuery{Limit: new(1)}, Search: `RÉSUMÉ 100\%_`,
		ProjectID: project.ID, Workspace: &favorite.Workspace.Ref,
	}
	for _, want := range []string{favorite.ID, newer.ID, older.ID} {
		page := r.must(delivery.SessionsList, query, "").(*protocol.Page[protocol.Session])
		if len(page.Data) != 1 || page.Data[0].ID != want {
			t.Fatalf("sessions.list returned %+v; want only %s", page.Data, want)
		}
		if (page.NextCursor != "") != (want != older.ID) {
			t.Fatalf("Session %s returned unexpected continuation %q", want, page.NextCursor)
		}
		query.Cursor = page.NextCursor
		if want == favorite.ID {
			r.must(delivery.SessionsDelete, protocol.DeleteSessionRequest{SessionID: want}, "catalog-remove-anchor")
		}
	}
}
