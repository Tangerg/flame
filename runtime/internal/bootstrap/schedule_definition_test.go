package bootstrap

import (
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestInvalidScheduleDefinitionsReturnReplayableRefusals(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	draft := testsupport.SchedulesCreateV2Input{Instructions: "Inspect progress", Cron: "0 9 * * *", TimeZone: "UTC"}
	saved := readScheduleCreate(r, scheduleCreateRequest(r, draft), "save")
	draft.Cron = ""
	for _, tc := range []struct {
		code    string
		request protocol.CallPluginRequest
	}{
		{"invalid_cron", scheduleCreateRequest(r, draft)},
		{"invalid_project", scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{
			Id: saved.Id, ExpectedRevision: saved.Revision, ProjectId: new("two words"),
		})},
	} {
		t.Run(tc.code, func(t *testing.T) {
			requireReplayablePluginRefusal(t, r, tc.request, tc.code)
		})
	}
	page := readSchedulePage(r, protocol.PageQuery{})
	if len(page.Data) != 1 || page.Data[0].Id != saved.Id || page.Data[0].Revision != saved.Revision {
		t.Fatalf("refused commands changed the schedule catalog: %+v", page)
	}
}
