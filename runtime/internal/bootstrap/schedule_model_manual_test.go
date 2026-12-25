package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

const (
	scheduledRunTitle   = "Scheduled Workspace Check"
	scheduledTitleInput = 17
)

func TestScheduleModelManualRunUsesOriginalInstalledCallerAndRunAdmission(t *testing.T) {
	for _, lost := range []bool{false, true} {
		name := "accepted"
		if lost {
			name = "lost opening acknowledgement"
		}
		t.Run(name, func(t *testing.T) { scheduleModelManualRun(t, lost) })
	}
}

func scheduleModelManualRun(t *testing.T, lost bool) {
	t.Helper()
	script := &manualRunScript{t: t}
	script.receipt.Store("")
	model := delegateRestartModel{chat.ModelFunc(script.Call)}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders, cfg.approvalMode = testChatResolver(client), approval.ModeYolo
	var r *poMCPRuntime
	var opening <-chan protocol.Started
	if lost {
		r, opening = schedulesWithLostOpening(t, cfg)
	} else {
		r = poMCPOpen(t, cfg)
	}
	activateSessionTitles(r)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := new(installedServerKey(installed.ID, "schedules"))
	tools := r.poMCPTools(server, scheduleToolsReady)
	for _, tool := range tools {
		if tool.Name == "run" {
			script.modelName = tool.ModelName
		}
	}
	if script.modelName == "" {
		t.Fatal("manual schedule tool was not published")
	}
	definition := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Instructions: "Run the captured fixture once", Cron: "0 * * * *", TimeZone: "UTC", Enabled: false}), fixtureCommandKey("manual-definition"))
	script.scheduleID = definition.Id
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Manual schedule caller"}}, fixtureCommandKey("manual-session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Run this schedule once now.", fixtureCommandKey("manual-from-model"))
	var accepted testsupport.SchedulesRunNowV2Output
	if lost {
		select {
		case committed := <-opening:
			child := r.must(delivery.RunsGet, getRunRequest(t, r.api, committed.RunID), "").(*protocol.RunDetail).Run
			accepted.RunId, accepted.SessionId = child.ID, child.SessionID
		default:
			t.Fatal("unknown Tool did not retain the committed Runtime opening")
		}
		original := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail)
		if len(original.Effects) != 1 {
			t.Fatalf("the lost schedule opening is not recorded as unknown: %+v", original)
		}
		if _, err := r.api.command[*protocol.Removed](t.Context(), "sessions.delete", deletionRequest(t, r.api, session.ID)); !errors.Is(err, protocol.ErrEffectUnresolved) {
			t.Fatalf("deleting evidence for an unresolved tool call: %v", err)
		}
		r = reopenPluginRuntime(t, r, &cfg)
		r.poMCPTools(server, scheduleToolsReady)
		ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		awaitRuntimeState(t, ctx, r.api, protocol.Topic{Name: protocol.TopicContribution, Source: new(installed.source("schedules-provider"))}, "recovered manual schedule", func(context.Context) (*testsupport.SchedulesListV2Output, error) {
			return readSchedulePage(r), nil
		}, func(page *testsupport.SchedulesListV2Output) bool {
			return len(page.Rows) == 1 && page.Rows[0].LatestRun != nil
		})
	} else {
		var received struct {
			RunID     string `json:"run_id"`
			SessionID string `json:"session_id"`
		}
		err := json.Unmarshal([]byte(script.receipt.Load().(string)), &received, json.RejectUnknownMembers(true))
		accepted.RunId, accepted.SessionId = received.RunID, received.SessionID
		if err != nil || accepted.RunId == "" || accepted.SessionId == "" {
			root := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
			encoded, _ := json.Marshal(root)
			t.Fatalf("model did not receive original Run acceptance: %+v, %v; issued=%t exchanges=%d run=%s", accepted, err, script.issued.Load(), script.exchanges.Load(), encoded)
		}
	}
	child := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunId), "").(*protocol.RunDetail).Run
	if child.SessionID != accepted.SessionId || child.SessionID == session.ID {
		t.Fatalf("manual tool did not enter the existing new-Session owner: %+v", child)
	}
	createdSession := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: accepted.SessionId}, "").(*protocol.SessionInfo)
	if createdSession.WorkspaceID != session.WorkspaceID {
		t.Fatalf("omitted schedule workspace did not use Runtime's default: %+v", createdSession)
	}
	if !lost {
		verifyScheduledRunTitle(r, createdSession.ID, session.ID)
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Id != definition.Id || page.Rows[0].LatestRun == nil {
		t.Fatalf("manual acceptance failed to settle its private definition: %+v", page)
	}
}

func verifyScheduledRunTitle(r *poMCPRuntime, scheduledID, initiatingSessionID string) {
	t := r.t
	t.Helper()
	scheduled := awaitRuntimeState(t, t.Context(), r.api, protocol.Topic{Name: protocol.TopicSessions}, "title for "+scheduledID, func(ctx context.Context) (*protocol.SessionInfo, error) {
		return r.api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: scheduledID})
	}, func(session *protocol.SessionInfo) bool { return session.Title != "" })
	if scheduled.Title != scheduledRunTitle {
		t.Fatalf("scheduled Session title = %q, want generated title %q", scheduled.Title, scheduledRunTitle)
	}
	for _, usage := range []struct {
		sessionID string
		wantInput string
	}{
		{scheduled.ID, "17"},
		{initiatingSessionID, ""},
	} {
		got := r.must(delivery.UsageReport, protocol.UsageReportRequest{SessionID: usage.sessionID}, "").(*protocol.UsageReport)
		var input string
		if tokens := got.Totals.Tokens; tokens != nil {
			input = tokens.Input
		}
		if input != usage.wantInput {
			t.Errorf("Session %q input tokens = %q, want %q", usage.sessionID, input, usage.wantInput)
		}
	}
}

// manualRunScript discovers the installed schedules_run tool, calls it once for
// the captured schedule and keeps the model-visible receipt it returned.
type manualRunScript struct {
	t                     *testing.T
	modelName, scheduleID string
	issued                atomic.Bool
	exchanges             atomic.Int32
	receipt               atomic.Value
}

func (s *manualRunScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	s.exchanges.Add(1)
	if result := toolResultNamed(request, s.modelName); result != nil {
		if result.IsError {
			s.t.Errorf("installed manual Run was refused: %+v", result.Output)
		}
		text, ok := result.Output.Text()
		if !ok {
			s.t.Error("manual Run result lost its model-visible JSON output")
		}
		s.receipt.Store(text)
		return completedTextResponse("manual work accepted"), nil
	}
	if len(request.Tools) == 0 {
		response := completedTextResponse(scheduledRunTitle)
		response.Metadata = &chat.ResponseMetadata{Usage: &chat.Usage{InputTokens: scheduledTitleInput}}
		return response, nil
	}
	if s.issued.Load() {
		return completedTextResponse("scheduled work finished"), nil
	}
	call := deferredToolCall(request, "discover-manual", chat.ToolCall{ID: "manual-schedule-call", Name: s.modelName, Arguments: `{"id":"` + s.scheduleID + `"}`})
	if call.Name == s.modelName {
		s.issued.Store(true)
	}
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
}
