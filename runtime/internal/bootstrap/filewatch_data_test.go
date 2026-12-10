package bootstrap

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestFilewatchResumesTheSamePartialDataMethodWithPinnedInputs(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	model := &filewatchDataModel{}
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(model.call)})
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	fault := &repeatedFilewatchEvents{t: t}
	r := poMCPOpenWithCallbackRPC(t, cfg, fault.wrap)
	watch := poMCPActivate(r, filepath.Join(firstPartyPackages, "filewatch"))
	skills := r.installAndInspect(filepath.Join(firstPartyPackages, "skills"), "install-skills")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: skills.ID, Enabled: true}, "enable-skills")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: skilllearning.Reference, InstallationID: skills.ID, Contribution: "skill-learning"}, "select-skills")
	trajectory := r.installAndInspect(filepath.Join(firstPartyPackages, "trajectory"), "install-trajectory")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: trajectory.ID, Enabled: true}, "enable-trajectory")
	artifact := r.installAndInspect(filepath.Join(firstPartyPackages, "deliverables"), "install-data-chart")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: artifact.ID, Enabled: true}, "enable-data-chart")
	artifact = r.pluginInstallation(artifact.ID)
	waitCallContributorState(t, r, watch.ID, protocol.MCPServerConnected)
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: artifact.ID}, Name: "deliverables"}
	for _, tool := range r.poMCPTools(server, func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "edit" })
	}) {
		switch tool.Name {
		case "create":
			model.create = tool.ModelName
		case "edit":
			model.edit = tool.ModelName
		case "read_slides":
			model.slides = tool.ModelName
		}
	}
	if model.create == "" || model.edit == "" || model.slides == "" {
		t.Fatalf("deliverables lacks a tool the data model calls: %+v", *model)
	}
	call := func(installation *protocol.PluginInstallation, contribution, method string, input any, key string, output any) {
		t.Helper()
		index := slices.IndexFunc(installation.Selected.Contributions, func(value protocol.PluginContribution) bool { return value.ID == contribution })
		if index < 0 {
			t.Fatalf("missing %s contribution: %+v", contribution, installation.Selected.Diagnostics)
		}
		contract, err := plugincontract.ParseCapability([]byte(installation.Selected.Contributions[index].Contract))
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		result := r.must(delivery.PluginsCall, protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installation.ID, Digest: installation.Selected.Digest, Contribution: contribution,
				Contract: contract.Identity().String(), Method: method,
				Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.ID},
			},
			Input: encoded.String(),
		}, key).(*protocol.CallPluginResponse)
		if result.Failure != nil {
			t.Fatalf("%s: %+v", method, result.Failure)
		}
		if output != nil {
			if err := json.Unmarshal([]byte(result.Output), output); err != nil {
				t.Fatalf("%s output: %s: %v", method, result.Output, err)
			}
		}
	}
	watchCall := func(method string, input any, key string, output any) {
		t.Helper()
		call(watch, "filewatch-operations", method, input, key, output)
	}
	artifactCall := func(method string, input, output any) {
		t.Helper()
		call(artifact, "deliverables", "flame.deliverables/"+method+".v1", input, "", output)
	}
	wait := func(label string, check func() bool) {
		t.Helper()
		deadline := time.NewTimer(10 * time.Second)
		defer deadline.Stop()
		probe := time.NewTicker(25 * time.Millisecond)
		defer probe.Stop()
		for !check() {
			select {
			case <-deadline.C:
				t.Fatalf("timed out waiting for %s", label)
			case <-probe.C:
			}
		}
	}
	watchPhase := func(phase testsupport.FilewatchStatusV1OutputPhase, revision string) bool {
		var result testsupport.FilewatchStatusV1Output
		watchCall(testsupport.FilewatchStatusV1Method, struct{}{}, "", &result)
		if result.Phase == testsupport.FilewatchStatusV1OutputPhaseFailed {
			t.Fatalf("file watch failed: %+v", result)
		}
		return result.Phase == phase && result.Revision.String() == revision
	}
	events := func() testsupport.FilewatchEventsV1Output {
		var result testsupport.FilewatchEventsV1Output
		watchCall(testsupport.FilewatchEventsV1Method, struct{}{}, "", &result)
		return result
	}
	read := func(id string) testsupport.FilewatchEventV1Output {
		var result testsupport.FilewatchEventV1Output
		watchCall(testsupport.FilewatchEventV1Method, testsupport.FilewatchEventV1Input{Id: id}, "", &result)
		return result
	}
	root := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Ref: &protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}}, "").(*protocol.WorkspaceInfo)
	discovered := r.must(delivery.SkillsDiscoveredList, protocol.WorkspaceQuery{Workspace: root.Ref}, "").(*protocol.SkillDiscovery)
	if !slices.ContainsFunc(discovered.Skills, func(value protocol.Skill) bool { return value.Name == "inspect-history" }) {
		t.Fatalf("default trajectory Skill unavailable: %+v", discovered)
	}
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "File analysis"}, "create-analysis-project").(*protocol.Project)
	projectActivity := func() *protocol.ProjectBackgroundActivity {
		t.Helper()
		return r.must(delivery.ProjectsGetBackground, protocol.GetProjectRequest{ProjectID: project.ID}, "").(*protocol.ProjectBackgroundActivity)
	}
	projectPolicy := projectActivity().Policy
	projectPolicy.MaxActive = 1
	r.must(delivery.ProjectsSetBackground, protocol.SetProjectBackgroundPolicyRequest{ProjectID: project.ID, Policy: projectPolicy}, "one-background-run")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "P1 analysis", Workspace: &root.Ref, ProjectID: project.ID}, "data-session").(*protocol.Session)
	east := filepath.Join(root.Ref.Path, "east.csv")
	west := filepath.Join(root.Ref.Path, "west.csv")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(east, "P1,0\nP2,80")
	write(west, "P1,6\nP2,90")
	const instructions = "M1. Filter P1 and maintain the original editable chart. Include exact source hashes and the read/required denominator. Ask before proceeding with partial data."
	meta := protocol.RequestMeta{ProtocolVersion: new(protocol.Version), ClientCapabilities: &protocol.ClientCapabilities{
		InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion, protocol.InterruptApproval},
	}}
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	watchCall(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{
		ExpectedRevision: generatedNumber(t, "1"), Trigger: &testsupport.FilewatchConfigureV1InputDraft{
			Title: "M1", ProjectId: &project.ID, Workspace: root.Ref.Path, Paths: []string{"east.csv", "west.csv"}, Instructions: instructions, TargetSessionId: &session.ID, CapturePartitions: new(true),
		},
	}, "follow-data", nil)
	wait("active method", func() bool { return watchPhase(testsupport.FilewatchStatusV1OutputPhaseWatching, "2") })
	write(east, "P1,2\nP2,80")
	wait("admission of D1", func() bool {
		values := events()
		if len(values) == 1 && values[0].Accepted {
			return true
		}
		var status testsupport.FilewatchStatusV1Output
		watchCall(testsupport.FilewatchStatusV1Method, struct{}{}, "", &status)
		if status.DispatchError != nil {
			t.Fatalf("initial D1 dispatch failed: %s", *status.DispatchError)
		}
		return false
	})
	d1 := events()[0]
	started := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: d1.RunId}, "").(*protocol.RunRef)
	if started.Status == protocol.RunStatusRunning {
		_, stream, err := r.api.SubscribeRun(ctx, protocol.SubscribeRunRequest{RunID: d1.RunId, SegmentID: started.ActiveSegmentID, Snapshot: &protocol.ItemReadWindow{}})
		if err != nil && !errors.Is(err, protocol.ErrRunFinished) {
			t.Fatal(err)
		}
		if err == nil {
			for _, err := range stream {
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: d1.RunId}, "").(*protocol.RunRef); run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
		t.Fatalf("D1 did not create its chart: status %s, outcome %+v", run.Status, run.Outcome)
	}
	if err := os.Remove(west); err != nil {
		t.Fatal(err)
	}
	wait("admission and repeated reads for D2", func() bool {
		values := events()
		return len(values) >= 2 && values[0].Accepted && fault.reads.Load() >= 6
	})
	d2 := events()[0]
	if d2.RunId == d1.RunId || d1.SessionId != session.ID || d2.SessionId != session.ID || len(events()) != 2 {
		t.Fatalf("follow changed Session or repeated an opening: %+v", events())
	}
	if d2.Kind != "resync" {
		t.Fatalf("observation gap did not trigger a full resync: %+v", d2)
	}
	wait("original D2 Run awaiting input", func() bool {
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: d2.RunId}, "").(*protocol.RunRef)
		if run.Outcome != nil {
			t.Fatalf("partial Run ended before the question: %+v", run.Outcome)
		}
		return run.Status == protocol.RunStatusWaiting
	})
	if background := projectActivity(); background.Active != 1 || background.Admitted != 2 ||
		len(background.Recent) != 2 || background.Recent[0].RunID != d2.RunId ||
		background.Recent[0].Status != "waiting" || background.Recent[0].Source.Version == background.Recent[1].Source.Version {
		t.Fatalf("Project did not project the original open interruption and distinct source versions: %+v", background)
	}
	schedules := r.installAndInspect(filepath.Join(firstPartyPackages, "schedules"), "install-data-schedules")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: schedules.ID, Enabled: true}, "enable-data-schedules")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: "schedules", InstallationID: schedules.ID, Contribution: "schedules-provider"}, "select-data-schedules")
	schedule := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		ProjectId: &project.ID, Enabled: true, Title: "Check data", Instructions: "Check the captured data",
		Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath,
	}), "create-project-schedule")
	dispatch := scheduleRunRequest(r, schedule.Id)
	atCapacity := r.Endpoint().Invoke(ctx, delivery.PluginsCall, dispatch, protocol.CallMetadata{
		IdempotencyKey: "schedule-during-file-approval", RequestMeta: meta,
	})
	if atCapacity.Failure == nil && atCapacity.Value.(*protocol.CallPluginResponse).Failure == nil {
		t.Fatal("schedule admitted while the filewatch Run occupied the one available slot")
	}
	first, second := read(d1.Id), read(d2.Id)
	if first.Capture.Partitions == nil || second.Capture.Partitions == nil {
		t.Fatal("observations lost their partition evidence")
	}
	selected := *second.Capture.Partitions
	previous := *first.Capture.Partitions
	if len(selected) != 2 || len(previous) != 2 || selected[0].State != "read" || selected[0].Sha256 == nil || previous[0].Sha256 == nil ||
		*selected[0].Sha256 != *previous[0].Sha256 || selected[1].State != "missing" || previous[1].State != "read" ||
		second.Capture.Revision.String() != "2" || second.Capture.Trigger.Instructions != instructions {
		t.Fatalf("D2 lost its pinned inputs or used the D1 denominator: D1=%+v D2=%+v", first.Capture, second.Capture)
	}
	watchCall(testsupport.FilewatchConfigureV1Method, testsupport.FilewatchConfigureV1Input{ExpectedRevision: generatedNumber(t, "2")}, "stop-future-data", nil)
	wait("disabled rule", func() bool { return watchPhase(testsupport.FilewatchStatusV1OutputPhaseDisabled, "3") })
	// The reopened Run must still use the capture from before the subscriber stopped.
	write(east, "P1,99\nP2,80")
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, watch.ID, protocol.MCPServerConnected)
	waitCallContributorState(t, r, artifact.ID, protocol.MCPServerConnected)
	pending, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: d2.RunId})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("original partial Run lost the question: %+v, %v", pending, err)
	}
	question := pending.Data[0].Interrupts[0]
	resumed := r.Endpoint().Invoke(ctx, delivery.RunsResume, protocol.ResumeRunRequest{RunID: d2.RunId, Responses: []protocol.InterruptResponse{{
		ItemID: question.ItemID, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Use available partitions"}}},
	}}}, protocol.CallMetadata{IdempotencyKey: "resume-d2", RequestMeta: meta})
	if resumed.Failure != nil {
		t.Fatal(resumed.Failure)
	}
	for _, err := range resumed.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	if run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: d2.RunId}, "").(*protocol.RunRef); run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
		outcome, _ := json.Marshal(run.Outcome)
		t.Fatalf("retained D2 Run did not complete: %s", outcome)
	}
	if state := projectActivity(); state.Active != 0 {
		t.Fatalf("resuming the original interrupt did not free the Project slot: %+v", state)
	}
	if _, err := r.api.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeBalanced}); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: schedules.ID, Enabled: false}, "pause-schedule-recovery")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: schedules.ID, Enabled: true}, "restart-schedule-recovery")
	wait("recovery of captured schedule event", func() bool { return projectActivity().Admitted == 3 })
	backgroundSchedule := readScheduleRun(r, dispatch, "schedule-during-file-approval")
	if state := projectActivity(); len(state.Recent) != 3 || state.Recent[0].RunID != backgroundSchedule.RunId ||
		state.Recent[0].Source.Name != "schedule" || state.Recent[1].RunID != d2.RunId || state.Admitted != 3 {
		t.Fatalf("retry did not admit the captured schedule event once: %+v", state)
	}
	wait("schedule approval", func() bool {
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: backgroundSchedule.RunId}, "").(*protocol.RunRef)
		if run.Outcome != nil {
			t.Fatalf("schedule ended before the human approval: %+v", run.Outcome)
		}
		return run.Status == protocol.RunStatusWaiting
	})
	readApproval := func() string {
		t.Helper()
		pending, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: backgroundSchedule.RunId})
		if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 ||
			pending.Data[0].Interrupts[0].Type != protocol.InterruptApproval {
			t.Fatalf("missing scheduled Run approval: %+v, %v", pending, err)
		}
		return pending.Data[0].Interrupts[0].ItemID
	}
	originalApproval := readApproval()
	r = reopenPluginRuntime(t, r, &cfg)
	if readApproval() != originalApproval || projectActivity().Active != 1 {
		t.Fatal("restart did not preserve the original approval and its occupied Project slot")
	}
	answered := r.Endpoint().Invoke(ctx, delivery.RunsResume, protocol.ResumeRunRequest{
		RunID: backgroundSchedule.RunId,
		Responses: []protocol.InterruptResponse{{ItemID: originalApproval, Response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalDeny,
		}}},
	}, protocol.CallMetadata{IdempotencyKey: "settle-scheduled-approval", RequestMeta: meta})
	if answered.Failure != nil {
		t.Fatal(answered.Failure)
	}
	for _, err := range answered.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	if result := projectActivity(); result.Active != 0 || result.Recent[0].RunID != backgroundSchedule.RunId {
		t.Fatalf("settled approval did not free the original slot: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(root.Ref.Path, "schedule-approval.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the denied approval executed its command: %v", err)
	}
	if values := events(); len(values) != 2 || values[0].RunId != d2.RunId {
		t.Fatalf("stopped rule or repeated events dispatched again: %+v", values)
	}
	var list struct {
		Entries []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Head  string `json:"head"`
		} `json:"entries"`
	}
	artifactCall("list", map[string]any{"limit": 10}, &list)
	if len(list.Entries) != 1 || list.Entries[0].Title != "D1 P1" {
		t.Fatalf("changes were required to update the original chart once: %+v", list.Entries)
	}
	entry := list.Entries[0]
	var history struct {
		Entries []struct {
			ID         string `json:"id"`
			Parent     string `json:"parent"`
			Provenance struct {
				Sources []struct {
					URI  string `json:"uri"`
					Note string `json:"note"`
				} `json:"sources"`
			} `json:"provenance"`
		} `json:"entries"`
	}
	artifactCall("history", map[string]any{"id": entry.ID, "limit": 10}, &history)
	if len(history.Entries) != 2 || history.Entries[0].ID != entry.Head || history.Entries[0].Parent != history.Entries[1].ID ||
		len(history.Entries[1].Provenance.Sources) != 2 || len(history.Entries[0].Provenance.Sources) != 1 ||
		history.Entries[0].Provenance.Sources[0].URI != "east.csv" || history.Entries[0].Provenance.Sources[0].Note != *selected[0].Sha256 {
		t.Fatalf("the original Native head or revision-specific evidence was lost: %+v", history)
	}
	readChart := func(revision string) ([]*int, string) {
		t.Helper()
		var chart struct {
			LayoutJSON string `json:"layoutJSON"`
		}
		artifactCall("slides", map[string]string{"id": entry.ID, "revision": revision}, &chart)
		var layout struct {
			Slides []filewatchSlide `json:"slides"`
		}
		if err := json.Unmarshal([]byte(chart.LayoutJSON), &layout); err != nil || len(layout.Slides) != 1 ||
			len(layout.Slides[0].Elements) != 1 || len(layout.Slides[0].Elements[0].Chart.Data.Series) != 1 {
			t.Fatalf("native chart missing at %s: %s %v", revision, chart.LayoutJSON, err)
		}
		page := layout.Slides[0]
		values := page.Elements[0].Chart.Data.Series[0].Values
		var notes strings.Builder
		for _, part := range page.Notes {
			notes.WriteString(part.Text)
		}
		return values, notes.String()
	}
	if values, notes := readChart(history.Entries[1].ID); len(values) != 2 || values[0] == nil || *values[0] != 2 ||
		values[1] == nil || *values[1] != 6 || !strings.Contains(notes, "2/2") {
		t.Fatalf("D1 values and evidence %v %s", values, notes)
	}
	if values, notes := readChart(entry.Head); len(values) != 2 || values[0] == nil || *values[0] != 2 || values[1] != nil ||
		!strings.Contains(notes, "1/2") ||
		!strings.Contains(notes, "missing west.csv") || !strings.Contains(notes, *selected[0].Sha256) {
		t.Fatalf("D2 lost its missing partition or reused the wrong data: %v %s", values, notes)
	}
}

type filewatchDataModel struct{ create, edit, slides string }

type filewatchSlide struct {
	Notes []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"notes"`
	Elements []struct {
		ID    string `json:"id"`
		Chart struct {
			Data struct {
				Categories []string `json:"categories"`
				Series     []struct {
					Name   string `json:"name"`
					Values []*int `json:"values"`
				} `json:"series"`
			} `json:"data"`
		} `json:"chart"`
	} `json:"elements"`
}

func (m *filewatchDataModel) call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return completedTextResponse("P1 analysis"), nil
	}
	var input string
	results := map[string]*chat.ToolResult{}
	scheduled := false
	for _, message := range request.Messages {
		if message.Role == chat.RoleUser {
			scheduled = scheduled || strings.Contains(message.Text(), "Check the captured data")
			if strings.Contains(message.Text(), "<flame-file-observation>") {
				input = message.Text()
			}
		}
		for _, part := range message.Parts {
			if part.ToolResult != nil {
				results[part.ToolResult.ID] = part.ToolResult
			}
		}
	}
	if scheduled {
		if results["scheduled-approval"] == nil {
			return filewatchToolCall(chat.ToolCall{ID: "scheduled-approval", Name: "shell", Arguments: `{"command":"printf checked > schedule-approval.txt","description":"Write a check marker"}`})
		}
		return completedTextResponse("Scheduled verification settled"), nil
	}
	var observation struct {
		Revision int `json:"methodRevision"`
		Coverage struct {
			Expected int `json:"expected"`
			Read     int `json:"read"`
			Inputs   []struct {
				Path   string `json:"path"`
				State  string `json:"state"`
				Text   string `json:"text"`
				SHA256 string `json:"sha256"`
			} `json:"inputs"`
		} `json:"partitionCoverage"`
	}
	_, payload, ok := strings.Cut(input, "<flame-file-observation>\n")
	payload, _, _ = strings.Cut(payload, "\n</flame-file-observation>")
	if err := json.Unmarshal([]byte(payload), &observation); !ok || err != nil || observation.Revision != 2 || observation.Coverage.Expected != 2 {
		return nil, fmt.Errorf("unexpected method or evidence %q: %v", input, err)
	}
	facts := observation.Coverage
	period, title := "d1", "D1 P1"
	if facts.Read < facts.Expected {
		period, title = "d2", "D2 P1 (partial)"
		if results["partial-confirmation"] == nil {
			return filewatchToolCall(chat.ToolCall{ID: "partial-confirmation", Name: "ask_user", Arguments: `{"questions":[{"question":"Use available partitions?"}]}`})
		}
	}
	settled := "create-d1"
	if period == "d2" {
		settled = "edit-d2"
	}
	if result := results[settled]; result != nil {
		text, _ := result.Output.Text()
		if result.IsError || strings.Contains(text, `"failure"`) {
			return nil, fmt.Errorf("native chart was refused: %s", text)
		}
		return completedTextResponse(title + " retained"), nil
	}
	notes := fmt.Sprintf("M1 v%d; P1; %d/%d", observation.Revision, facts.Read, facts.Expected)
	var labels []string
	var values []int
	sources := []map[string]string{}
	for _, partition := range facts.Inputs {
		if partition.State != "read" {
			notes += fmt.Sprintf("; %s %s", partition.State, partition.Path)
			continue
		}
		for line := range strings.SplitSeq(partition.Text, "\n") {
			key, number, _ := strings.Cut(line, ",")
			if key != "P1" {
				continue
			}
			value, err := strconv.Atoi(number)
			if err != nil {
				return nil, err
			}
			labels, values = append(labels, partition.Path), append(values, value)
		}
		notes += "; " + partition.Path + " " + partition.SHA256
		sources = append(sources, map[string]string{"title": partition.Path, "uri": partition.Path, "note": partition.SHA256})
	}
	provenance := map[string]any{"sources": sources, "assumptions": []string{}, "units": "count", "reproduction": notes}
	if period == "d2" {
		return m.updateChart(request, results, labels, values, notes, provenance)
	}
	chart := map[string]any{"type": "chart", "chart": "bar", "title": title, "x": 1, "y": 2, "width": 8, "height": 4,
		"series": []any{map[string]any{"name": "P1", "labels": labels, "values": values}}}
	content, err := json.Marshal(map[string]any{"title": title, "slides": []any{map[string]any{"title": title, "notes": notes, "elements": []any{chart}}}})
	if err != nil {
		return nil, err
	}
	args, err := json.Marshal(map[string]any{"title": title, "format": "pptx", "content_json": string(content), "provenance": provenance})
	if err != nil {
		return nil, err
	}
	return filewatchToolCall(deferredToolCall(request, "discover-"+period, chat.ToolCall{ID: "create-" + period, Name: m.create, Arguments: string(args)}))
}

func (m *filewatchDataModel) updateChart(request *chat.Request, results map[string]*chat.ToolResult, labels []string, values []int, notes string, provenance map[string]any) (*chat.Response, error) {
	created := results["create-d1"]
	if created == nil || created.IsError {
		return nil, errors.New("the original chart receipt is missing from this Session")
	}
	var original struct {
		Value struct {
			ID         string `json:"id"`
			DocumentID string `json:"document_id"`
			SHA256     string `json:"sha256"`
		} `json:"value"`
	}
	text, _ := created.Output.Text()
	if err := json.Unmarshal([]byte(text), &original); err != nil || original.Value.ID == "" ||
		original.Value.DocumentID == "" || original.Value.SHA256 == "" {
		return nil, fmt.Errorf("the original chart receipt cannot be read: %s, %v", text, err)
	}
	target := original.Value
	inspected := results["inspect-d1"]
	if inspected == nil {
		args, err := json.Marshal(map[string]any{"id": target.DocumentID, "revision": target.ID, "source_sha256": target.SHA256, "path": []string{"slides", "0"}})
		if err != nil {
			return nil, err
		}
		return filewatchToolCall(deferredToolCall(request, "discover-slides", chat.ToolCall{ID: "inspect-d1", Name: m.slides, Arguments: string(args)}))
	}
	var inspection struct {
		Value struct {
			View struct {
				Value filewatchSlide `json:"value"`
			} `json:"view"`
		} `json:"value"`
	}
	text, _ = inspected.Output.Text()
	slide := &inspection.Value.View.Value
	if err := json.Unmarshal([]byte(text), &inspection); err != nil || inspected.IsError || len(slide.Elements) != 1 {
		return nil, fmt.Errorf("the original slide could not be inspected: %s, %v", text, err)
	}
	chart := slide.Elements[0]
	originalNote := slices.IndexFunc(slide.Notes, func(note struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}) bool {
		return strings.HasPrefix(note.Text, "M1 v")
	})
	if originalNote < 0 || chart.ID == "" {
		return nil, errors.New("the original chart and coverage note are required")
	}
	note := slide.Notes[originalNote]
	observed := make(map[string]*int, len(labels))
	for index, label := range labels {
		observed[label] = &values[index]
	}
	categories := chart.Chart.Data.Categories
	update := make([]*int, len(categories))
	for index, category := range categories {
		update[index] = observed[category]
	}
	ops, err := json.Marshal(map[string]any{"operations": []any{
		map[string]any{"type": "setChartData", "id": chart.ID, "expect": chart.Chart.Data, "data": map[string]any{
			"categories": categories, "series": []any{map[string]any{"name": "P1", "values": update}},
		}},
		map[string]any{"type": "replaceText", "id": note.ID, "expect": note.Text, "text": notes},
	}})
	if err != nil {
		return nil, err
	}
	args, err := json.Marshal(map[string]any{"id": target.DocumentID, "expected_revision": target.ID, "operations_json": string(ops), "provenance": provenance})
	if err != nil {
		return nil, err
	}
	return filewatchToolCall(deferredToolCall(request, "discover-edit", chat.ToolCall{ID: "edit-d2", Name: m.edit, Arguments: string(args)}))
}

func filewatchToolCall(call chat.ToolCall) (*chat.Response, error) {
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
}

type repeatedFilewatchEvents struct {
	t     *testing.T
	reads atomic.Int32
}

func (f *repeatedFilewatchEvents) wrap(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			f.t.Error(err)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var request struct {
			Method string `json:"method"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			f.t.Error(err)
			return
		}
		if request.Method == "runtime.subscribe" {
			w = &repeatedFilewatchWriter{ResponseWriter: w}
		}
		if request.Method == "workspace.files.read" {
			defer f.reads.Add(1)
		}
		handler.ServeHTTP(w, r)
	})
}

type repeatedFilewatchWriter struct {
	http.ResponseWriter
	previous []byte
}

func (w *repeatedFilewatchWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *repeatedFilewatchWriter) Write(body []byte) (int, error) {
	data := bytes.Index(body, []byte("data:"))
	if data < 0 {
		return w.ResponseWriter.Write(body)
	}
	var frame struct {
		Params protocol.RuntimeEventNotification `json:"params"`
	}
	if json.Unmarshal(bytes.TrimSpace(body[data+5:]), &frame) != nil || frame.Params.Event.Type != protocol.RuntimeFilesChanged {
		return w.ResponseWriter.Write(body)
	}
	if w.previous == nil {
		w.previous = bytes.Clone(body)
		return w.ResponseWriter.Write(body)
	}
	sequence := frame.Params.Event.Sequence
	original := fmt.Appendf(nil, `"sequence":%d`, sequence)
	shifted := bytes.Replace(body, original, fmt.Appendf(nil, `"sequence":%d`, sequence+1), 1)
	for _, repeated := range [][]byte{
		shifted,
		shifted,
		w.previous,
		bytes.Replace(body, original, fmt.Appendf(nil, `"sequence":%d`, sequence+2), 1),
	} {
		if _, err := w.ResponseWriter.Write(repeated); err != nil {
			return 0, err
		}
	}
	return len(body), nil
}
