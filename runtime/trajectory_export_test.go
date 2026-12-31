package runtime

import (
	"crypto/rand"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func TestExportTrajectoryReopensCompleteEvidenceThroughBinding(t *testing.T) {
	cfg := isolatedConfig(t)
	selection := testsupport.Must(flamemodel.New("anthropic", "claude-opus-5"))
	// Once a catalog has been installed, only Runtime can restore it and
	// resume writes. Seed historical evidence before the first activation.
	db, err := persistencefixture.Open(t, t.Context(), cfg.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	finishedAt := at.Add(time.Minute)
	sessionID := testsupport.MustSessionID("ses_export")
	owner := testsupport.Must(session.New(session.Draft{
		ID: sessionID, Workspace: testsupport.Must((workspaceadapter.Resolver{}).Bind(cfg.DefaultWorkspacePath)),
		Selection: selection, CreatedAt: at,
	}))
	if err := db.Sessions.Insert(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	spawnID := testsupport.MustItemID("item_export_spawn")
	root := testsupport.Must(run.Restore(run.Snapshot{
		ID: testsupport.MustRunID("run_export_root"), SessionID: sessionID,
		Lifecycle:    run.Termination{Ending: run.Completed{}},
		Capabilities: run.Capabilities{ChildRuns: true}, ModelSelection: selection, CreatedAt: at, UpdatedAt: finishedAt,
	}))
	childID := testsupport.MustRunID("run_export_child")
	child := testsupport.Must(run.Restore(run.Snapshot{
		ID: childID, SessionID: sessionID,
		Lifecycle: run.Termination{Ending: run.Canceled{}},
		CreatedAt: at, UpdatedAt: finishedAt,
		ModelSelection: root.ModelSelection(), Lineage: testsupport.Must(run.NewLineage(childID, root.ID(), root.ID(), spawnID)),
	}))
	for _, value := range []run.Run{root, child} {
		if err := db.Runs.Restore(t.Context(), sessions.HistoryRun{Run: value}); err != nil {
			t.Fatal(err)
		}
	}
	childItemID := transcript.ItemIdentity{ItemID: testsupport.MustItemID("item_export_child"), SessionID: child.SessionID(), RunID: child.ID(), OccurredAt: at}
	for _, value := range []transcript.Item{
		testsupport.Must(transcript.RestoreItem(transcript.ItemSnapshot{
			Identity: transcript.ItemIdentity{ItemID: spawnID, SessionID: root.SessionID(), RunID: root.ID(), OccurredAt: at},
			Status:   transcript.ItemIncomplete,
			Body: transcript.ToolCallBody{
				Invocation: transcript.ToolInvocation{Name: "delegate_task"}, FinishedAt: at, ExecutionDuration: new(time.Duration),
				Failure: &tool.Failure{Kind: tool.FailureChildRunCanceled},
			},
		})),
		testsupport.Must(transcript.NewAgentMessage(childItemID, transcript.MessageFinalAnswer, []transcript.ContentBlock{{Kind: transcript.TextContent, Text: "child evidence"}})),
	} {
		if err := db.Transcript.AppendItem(t.Context(), value); err != nil {
			t.Fatal(err)
		}
	}
	question := chat.NewUserMessage(chat.NewTextPart("retained question"))
	if err := db.Conversations.Write(t.Context(), sessionID, question); err != nil {
		t.Fatal(err)
	}
	sent := testsupport.Must(modelcall.ChatRequest(&chat.Request{Messages: []chat.Message{question}})).JSON().String()
	for index := range 102 {
		runID, state, failure := root.ID(), "completed", ""
		var tokens any
		if index == 0 {
			tokens = 0
		}
		if index == 101 {
			runID, state, failure = child.ID(), "unknown", "the run ended before the answer was recorded"
		}
		if _, err := db.ExecContext(t.Context(), `INSERT INTO model_calls
			(id,kind,use,origin,provider,model,reasoning_effort,session_id,run_id,started_at,state,finished_at,input_tokens,output_tokens,request,failure)
			VALUES(?,'chat','interaction','automatic',?,?,?,?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("model:export:%03d", index), selection.Provider(), selection.Model(), selection.ReasoningEffort(), sessionID.String(), runID,
			at.Add(time.Duration(index)*time.Millisecond).UnixNano(), state, at.Add(time.Second).UnixNano(), tokens, tokens, sent, failure,
		); err != nil {
			t.Fatal(err)
		}
	}
	for index, state := range []string{"incomplete", "completed"} {
		var digest, result any
		if state == "completed" {
			encoded := testsupport.Must(json.Marshal(chat.ToolResult{
				ID: "delegate", Name: "delegate_task", IsError: true, Output: toolcontract.NewTextOutput("child canceled"),
			}))
			digest, result = scoperun.ComputeDigest(encoded).String(), string(encoded)
		}
		if _, err := db.ExecContext(t.Context(), `INSERT INTO tool_invocations
			(call_id,source_call_id,effect,item_id,session_id,run_id,segment_id,state,started_at,finished_at,result_digest,model_result)
			VALUES(?,'delegate','',?,?,?,?,?,?,?,?,?)`,
			"tool:export:1", "item_export_spawn", sessionID.String(), root.ID(), fmt.Sprintf("seg_tool_%d", index), state,
			at.Add(time.Duration(index)*time.Second).UnixNano(), at.Add(time.Duration(index+1)*time.Second).UnixNano(), digest, result,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	rt := openTestRuntime(t, cfg)
	ctx := t.Context()
	info := testsupport.Must(rt.GetSession(ctx, protocol.GetSessionRequest{SessionID: sessionID.String()}))
	key := info.Key()
	item := testsupport.Must(rt.GetItem(ctx, protocol.GetItemRequest{SessionKey: key, ItemID: childItemID.ItemID.String()}))
	roles := testsupport.Must(rt.ListRoles(ctx, protocol.ListRolesRequest{Role: pluginsdk.FeedbackReference}))
	if item.EvidenceDigest == "" || len(roles.Data) != 1 || roles.Data[0].Resolved == nil {
		t.Fatalf("child evidence or selected source missing: %+v, %+v", item, roles)
	}
	vote := protocol.FeedbackRequest{SessionKey: key, Observation: protocol.Observation{Target: protocol.Ref{Type: "Item", ID: item.ID}, Source: *roles.Data[0].Resolved, Digest: item.EvidenceDigest, Payload: jsontext.Value(`{"rating":"negative","text":"  misses the requested behavior  "}`)}}
	var notes []string
	for range 5 {
		accepted, err := rt.RecordFeedback(ctx, vote, protocol.CommandOptions{IdempotencyKey: rand.Text()})
		if err != nil {
			t.Fatal(err)
		}
		notes = append(notes, accepted.ID)
		vote.SupersedesID = accepted.ID
	}
	timeline := protocol.ListTrajectoryRequest{SessionKey: key, RunID: root.ID().String(), PageQuery: protocol.PageQuery{Limit: new(1)}}
	first := testsupport.Must(rt.ListTrajectory(ctx, timeline))
	if first.NextCursor == "" {
		t.Fatal("missing trajectory continuation")
	}
	rt = restartRuntime(t, rt, cfg)
	for _, kind := range []string{"item", "modelCall", "run", "toolAttempt"} {
		page, err := rt.ListTrajectory(ctx, timeline)
		if err != nil || len(page.Data) != 1 || page.Data[0].Kind != kind || !page.Data[0].OccurredAt.Equal(at) || page.Data[0].RunID != root.ID().String() || page.NextCursor == "" {
			t.Fatalf("root timeline %s = %+v, %v", kind, page, err)
		}
		timeline.Cursor = page.NextCursor
	}
	timeline.Limit = new(100)
	rest := testsupport.Must(rt.ListTrajectory(ctx, timeline))
	if len(rest.Data) != 100 || rest.Data[0].CallID != "model:export:001" || rest.Data[99].CallID != "model:export:100" || rest.NextCursor == "" {
		t.Fatalf("root-only timeline = %+v", rest)
	}
	resumed := timeline
	resumed.Cursor = first.NextCursor
	resumed.Limit = new(103)
	prior := testsupport.Must(rt.ListTrajectory(ctx, resumed))
	if len(prior.Data) != 103 || prior.NextCursor == "" || !slices.EqualFunc(prior.Data[3:], rest.Data, func(a, b protocol.Trace) bool {
		return a.ID == b.ID
	}) {
		t.Fatal("the saved trajectory cursor did not resume the same evidence after restart and a change of page size")
	}
	if prior.NextCursor != rest.NextCursor {
		t.Fatal("the same remaining evidence acquired a second cursor after restart")
	}
	timeline.Cursor = rest.NextCursor
	last := testsupport.Must(rt.ListTrajectory(ctx, timeline))
	if len(last.Data) != 1 || last.Data[0].Kind != "toolAttempt" || last.NextCursor != "" {
		t.Fatalf("end of timeline = %+v", last)
	}
	request := protocol.ExportHistoryRequest{SessionKey: key, Format: protocol.ExportTrajectory, IncludeChildren: new(true)}
	options := protocol.CommandOptions{IdempotencyKey: rand.Text()}
	exported := testsupport.Must(rt.ExportHistory(ctx, request, options))
	data := testsupport.Must(rt.ReadContent(ctx, exported.File))
	replay := testsupport.Must(rt.ExportHistory(ctx, request, options))
	if replay.File.Ref != exported.File.Ref || exported.File.SHA256 != protocol.ContentDigest(data) || exported.ThroughRunID != root.ID().String() {
		t.Fatal("export command lost the original snapshot")
	}
	var trajectory protocol.Trajectory
	if err := json.Unmarshal(data, &trajectory, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	if trajectory.Revision != protocol.Version || trajectory.Format != "flame.trajectory" || trajectory.SessionKey != key || len(trajectory.Runs) != 2 || len(trajectory.Items) != 2 || len(trajectory.Calls) != 102 || len(trajectory.Entries) != 108 {
		t.Fatalf("incomplete evidence: %d runs, %d items, %d calls, %d entries", len(trajectory.Runs), len(trajectory.Items), len(trajectory.Calls), len(trajectory.Entries))
	}
	for _, captured := range trajectory.Runs {
		if captured.Model.Provider != selection.Provider() || captured.Model.Model != selection.Model() || captured.Model.ReasoningEffort != selection.ReasoningEffort() {
			t.Fatalf("changed captured model: %+v", captured)
		}
	}
	if trajectory.Calls[0].ID != "model:export:000" || trajectory.Calls[0].Tokens == nil || trajectory.Calls[1].Tokens != nil || trajectory.Calls[101].State != protocol.ModelCallUnknown {
		t.Fatal("export lost a model call's reported zero, missing usage or unknown end")
	}
	var attempts []protocol.Trace
	var got []string
	for _, entry := range trajectory.Entries {
		if entry.Kind == "toolAttempt" {
			attempts = append(attempts, entry)
		}
		for _, note := range entry.Annotations {
			if entry.ItemID != item.ID || note.Digest != item.EvidenceDigest || note.CreatedAt.After(trajectory.ObservedAt) || note.Source.Contract != pluginsdk.FeedbackReference {
				t.Fatalf("feedback detached from observed child: %+v", note)
			}
			var signal map[string]string
			if err := json.Unmarshal(note.Payload, &signal); err != nil || signal["text"] != "  misses the requested behavior  " || signal["rating"] != "negative" {
				t.Fatalf("changed quality signal: %+v", note)
			}
			got = append(got, note.ID)
		}
	}
	if !slices.Equal(got, notes) {
		t.Fatalf("feedback = %v, want %v", got, notes)
	}
	if len(attempts) != 2 || attempts[0].ID == attempts[1].ID || attempts[0].Summary != "incomplete" || attempts[1].Summary != "completed" || attempts[0].ItemID != spawnID.String() {
		t.Fatalf("tool attempt history = %+v", attempts)
	}
	// A Session includes the whole tree. A Run includes only itself by
	// default. An item filter narrows either scope without changing it.
	byItem := protocol.ListTrajectoryRequest{SessionKey: key, Kind: "item", ItemID: item.ID}
	visible := testsupport.Must(rt.ListTrajectory(ctx, byItem))
	if len(visible.Data) != 1 || visible.Data[0].RunID != child.ID().String() || len(visible.Data[0].Annotations) != len(notes) {
		t.Fatalf("child item in session: %+v", visible)
	}
	byItem.RunID = root.ID().String()
	if unrelated := testsupport.Must(rt.ListTrajectory(ctx, byItem)); len(unrelated.Data) != 0 {
		t.Fatalf("child in root-only item query: %+v", unrelated)
	}
	byItem.IncludeChildren = true
	if branch := testsupport.Must(rt.ListTrajectory(ctx, byItem)); len(branch.Data) != 1 || branch.Data[0].ID != visible.Data[0].ID {
		t.Fatalf("child missing from root subtree: %+v", branch)
	}
	byItem.Kind = "modelCall"
	if other := testsupport.Must(rt.ListTrajectory(ctx, byItem)); len(other.Data) != 0 {
		t.Fatalf("a model call matched an item: %+v", other)
	}

	staged := testsupport.Must(rt.StageContent(ctx, protocol.Upload{Purpose: "restore", Key: rand.Text(), Scope: testsupport.Must(rt.Discover(ctx)).Scope, Data: data, MediaType: "application/json"}))
	if _, err := rt.PreviewRestore(ctx, protocol.PreviewRestoreRequest{Mode: protocol.RestoreCreate, Ref: staged.Value.Ref, SHA256: staged.Value.SHA256, WorkspaceID: info.WorkspaceID}); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("restore a trajectory: %v", err)
	}
}
