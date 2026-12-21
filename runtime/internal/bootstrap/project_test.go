package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProjectKeepsItsSessionsAcrossRestartWithoutCascading(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	research := r.must("projects.create", protocol.CreateProjectRequest{Name: "Payments API"}, fixtureCommandKey("research")).(*protocol.Project)
	review := r.must("projects.create", protocol.CreateProjectRequest{Name: "Compliance review"}, fixtureCommandKey("review")).(*protocol.Project)
	matches := r.must("projects.list", protocol.ListProjectsRequest{Search: "PAYments"}, "").(*protocol.Page[protocol.Project])
	if len(matches.Data) != 1 || matches.Data[0].ID != research.ID {
		t.Fatalf("wrong project search: %+v", matches)
	}
	member := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Compare vendors", ProjectID: research.ID}}, fixtureCommandKey("member")).(*protocol.SessionInfo)
	draft := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Draft checklist"}}, fixtureCommandKey("draft")).(*protocol.SessionInfo)
	joined := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: draft.ID, Version: draft.Version,
		ProjectID: protocol.Set(review.ID),
	}, fixtureCommandKey("join")).(*protocol.Session)
	r.mustFail(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{ProjectID: "prj_missing"}}, fixtureCommandKey("orphan"), protocol.ErrBindingInvalid)
	r.must("projects.update", protocol.UpdateProjectRequest{
		ProjectID: research.ID, Version: research.Version, Archived: new(true),
	}, fixtureCommandKey("archive"))

	r = reopenPluginRuntime(t, r, &cfg)
	members := func(id string) []protocol.SessionCard {
		t.Helper()
		return r.must(delivery.SessionsList, protocol.ListSessionsRequest{ProjectID: id}, "").(*protocol.Page[protocol.SessionCard]).Data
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
		SessionID: draft.ID, Version: joined.Version, ProjectID: protocol.Clear[string](),
	}, fixtureCommandKey("leave")).(*protocol.Session)
	if left.ProjectID != "" || len(members(review.ID)) != 0 {
		t.Fatal("leaving retained the Session's Project membership")
	}
	r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: draft.ID}, "")
	r.must("projects.get", protocol.GetProjectRequest{ProjectID: review.ID}, "")
}
