package bootstrap

import (
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func TestInvalidScheduleDefinitionsReturnReplayableRefusals(t *testing.T) {
	r := poMCPOpen(t, poMCPConfig(t))
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	draft := testsupport.SchedulesDraft{Instructions: "Inspect progress", Cron: "0 9 * * *", TimeZone: "UTC"}
	saved := readScheduleCreate(r, scheduleCreateRequest(r, draft), "save")
	draft.Cron = ""
	for _, tc := range []struct {
		code    string
		request protocol.CallPluginRequest
	}{
		{"invalid_cron", scheduleCreateRequest(r, draft)},
		{"invalid_project", scheduleUpdateRequest(r, testsupport.SchedulesUpdateInput{
			Id: saved.Id, ExpectedRevision: saved.Revision, ProjectId: new("two words"),
		})},
	} {
		t.Run(tc.code, func(t *testing.T) {
			for range 2 {
				result := r.endpoint.Invoke(t.Context(), delivery.PluginsCall, tc.request, protocol.CallMetadata{IdempotencyKey: tc.code})
				if result.Failure != nil {
					t.Fatalf("command outcome: %v", result.Failure)
				}
				reply := result.Value.(*protocol.CallPluginResponse)
				if reply.Failure == nil || reply.Failure.Code != tc.code {
					t.Fatalf("expected %s refusal, got %+v", tc.code, reply)
				}
			}
		})
	}
	page := readSchedulePage(r, protocol.PageQuery{})
	if len(page.Data) != 1 || page.Data[0].Id != saved.Id || page.Data[0].Revision != saved.Revision {
		t.Fatalf("refused commands changed the schedule catalog: %+v", page)
	}
}
