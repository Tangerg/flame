package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProjectKeepsItsSessionsAcrossRestartWithoutCascading(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	research := r.must("projects.create", protocol.CreateProjectRequest{Name: "Payments API"}, "research").(*protocol.Project)
	review := r.must("projects.create", protocol.CreateProjectRequest{Name: "Compliance review"}, "review").(*protocol.Project)
	member := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Compare vendors", ProjectID: research.ID}, "member").(*protocol.Session)
	draft := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Draft checklist"}, "draft").(*protocol.Session)
	joined := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: draft.ID, ExpectedRevision: draft.Revision,
		Project: &protocol.SessionProjectChange{Type: protocol.SessionProjectSet, ProjectID: review.ID},
	}, "join").(*protocol.Session)
	r.mustFail(delivery.SessionsCreate, protocol.CreateSessionRequest{ProjectID: "prj_missing"}, "orphan", protocol.ErrProjectNotFound)
	r.must("projects.update", protocol.UpdateProjectRequest{
		ProjectID: research.ID, ExpectedRevision: research.Revision, Archived: new(true),
	}, "archive")

	r = reopenPluginRuntime(t, r, &cfg)
	members := func(id string) []protocol.Session {
		t.Helper()
		return r.must(delivery.SessionsList, protocol.ListSessionsRequest{ProjectID: id}, "").(*protocol.Page[protocol.Session]).Data
	}
	if got := r.must("projects.get", protocol.GetProjectRequest{ProjectID: research.ID}, "").(*protocol.Project); !got.Archived {
		t.Fatal("restart restored an archived Project to the active catalog")
	}
	if got := members(research.ID); len(got) != 1 || got[0].ID != member.ID {
		t.Fatalf("archiving changed membership: %+v", got)
	}
	if got := members(review.ID); len(got) != 1 || got[0].ID != draft.ID {
		t.Fatalf("restart lost the assigned Session: %+v", got)
	}
	left := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: draft.ID, ExpectedRevision: joined.Revision, Project: &protocol.SessionProjectChange{Type: protocol.SessionProjectClear},
	}, "leave").(*protocol.Session)
	if left.ProjectID != "" || len(members(review.ID)) != 0 {
		t.Fatal("leaving retained the Session's Project membership")
	}
	r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: draft.ID}, "")
	r.must("projects.get", protocol.GetProjectRequest{ProjectID: review.ID}, "")
}
