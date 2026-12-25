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
		Lifecycle:    run.Termination{Ending: run.Completed{}, FinishedAt: finishedAt},
		Capabilities: run.Capabilities{ChildRuns: true}, ModelSelection: selection, CreatedAt: at, UpdatedAt: finishedAt,
	}))
	child := testsupport.Must(run.Restore(run.Snapshot{
		ID: testsupport.MustRunID("run_export_child"), SessionID: sessionID,
		Lifecycle: run.Termination{Ending: run.Canceled{}, FinishedAt: finishedAt},
		CreatedAt: at, UpdatedAt: finishedAt,
		ModelSelection: root.ModelSelection(), Lineage: testsupport.Must(run.NewLineage(spawnID, root.ID(), root.ID())),
	}))
	for _, value := range []run.Run{root, child} {
		if err := db.Runs.Restore(t.Context(), value); err != nil {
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
	if err := db.Conversations.Write(t.Context(), sessionID,
		chat.NewUserMessage(chat.NewTextPart("retained question")),
	); err != nil {
		t.Fatal(err)
	}
	for index := range 102 {
		runID, state := root.ID(), "completed"
		var usage any
		if index == 0 {
			usage = `{}`
		}
		if index == 101 {
			runID, state = child.ID(), "unknown"
		}
		if _, err := db.ExecContext(t.Context(), `INSERT INTO model_invocations
			(call_id,session_id,run_id,segment_id,state,started_at,finished_at,outcome_evidence,logical_purpose,logical_request) VALUES(?,?,?,?,?,?,?,?,'conversation',?)`,
			fmt.Sprintf("model:export:%03d", index), sessionID.String(), runID, "seg_export", state,
			at.Add(time.Duration(index)*time.Millisecond).UnixNano(), at.Add(time.Second).UnixNano(), usage, string(testsupport.Must(json.Marshal(selection))),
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
	rt = restartRuntime(t, rt, cfg)
	timeline := protocol.ListTrajectoryRequest{SessionKey: key, RunID: root.ID().String(), PageQuery: protocol.PageQuery{Limit: new(1)}}
	for _, kind := range []string{"invocation", "item", "run", "toolAttempt"} {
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
	timeline.Cursor = rest.NextCursor
	last := testsupport.Must(rt.ListTrajectory(ctx, timeline))
	if len(last.Data) != 1 || last.Data[0].Kind != "toolAttempt" || last.NextCursor != "" {
		t.Fatalf("end of timeline = %+v", last)
	}

	list := protocol.ListInvocationsRequest{SessionKey: key, RunID: root.ID().String()}
	offset := 0
	for _, size := range []int{50, 51} {
		calls, err := rt.ListInvocations(ctx, list)
		if err != nil {
			t.Fatal(err)
		}
		if len(calls.Data) != size || (calls.NextCursor != "") != (offset == 0) {
			t.Fatalf("logical invocations at %d: got %d rows, continued=%v", offset, len(calls.Data), calls.NextCursor != "")
		}
		for _, call := range calls.Data {
			if want := fmt.Sprintf("model:export:%03d", offset); call.ID != want {
				t.Fatalf("logical invocation at %d: got %q, want %q", offset, call.ID, want)
			}
			offset++
		}
		list.PageQuery = protocol.PageQuery{Cursor: calls.NextCursor, Limit: new(51)}
	}
	request := protocol.ExportHistoryRequest{SessionKey: key, Format: protocol.ExportTrajectory, IncludeChildren: new(true)}
	options := protocol.CommandOptions{IdempotencyKey: rand.Text()}
	exported := testsupport.Must(rt.ExportHistory(ctx, request, options))
	data := testsupport.Must(rt.ReadContent(ctx, exported.File.Ref))
	replay := testsupport.Must(rt.ExportHistory(ctx, request, options))
	if replay.File.Ref != exported.File.Ref || exported.File.SHA256 != protocol.ContentDigest(data) || exported.ThroughRunID != root.ID().String() {
		t.Fatal("export command lost the original snapshot")
	}
	var trajectory protocol.Trajectory
	if err := json.Unmarshal(data, &trajectory, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	if trajectory.Revision != protocol.TrajectoryRevision || trajectory.Format != "flame.trajectory" || trajectory.SessionKey != key || len(trajectory.Runs) != 2 || len(trajectory.Items) != 2 || len(trajectory.Calls) != 102 || len(trajectory.Entries) != 108 {
		t.Fatalf("incomplete evidence: %d runs, %d items, %d calls, %d entries", len(trajectory.Runs), len(trajectory.Items), len(trajectory.Calls), len(trajectory.Entries))
	}
	for _, captured := range trajectory.Runs {
		if captured.Model.Provider != selection.Provider() || captured.Model.Model != selection.Model() || captured.Model.ReasoningEffort != selection.ReasoningEffort() {
			t.Fatalf("changed captured model: %+v", captured)
		}
	}
	if trajectory.Calls[0].ID != "model:export:000" || trajectory.Calls[0].Usage == nil || trajectory.Calls[1].Usage != nil || trajectory.Calls[101].State != protocol.ModelInvocationUnknown {
		t.Fatal("export lost absent, reported-zero, or unknown invocation evidence")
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
	staged := testsupport.Must(rt.StageContent(ctx, protocol.Upload{Purpose: "restore", Key: rand.Text(), Scope: testsupport.Must(rt.Discover(ctx)).Scope, Data: data, MediaType: "application/json"}))
	if _, err := rt.PreviewRestore(ctx, protocol.PreviewRestoreRequest{Mode: protocol.RestoreCreate, Ref: staged.Value.Ref, SHA256: staged.Value.SHA256, WorkspaceID: info.WorkspaceID}); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("restore a trajectory: %v", err)
	}
}
