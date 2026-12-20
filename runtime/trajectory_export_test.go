package runtime

import (
	"crypto/rand"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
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
			Body:     transcript.ToolCallBody{Invocation: transcript.ToolInvocation{Name: "delegate_task"}, FinishedAt: at, ExecutionDuration: new(time.Duration)},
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
			(call_id,session_id,run_id,segment_id,state,started_at,finished_at,outcome_evidence,logical_purpose) VALUES(?,?,?,?,?,?,?,?,'conversation')`,
			fmt.Sprintf("model:export:%03d", index), sessionID.String(), runID, "seg_export", state,
			at.Add(time.Duration(index)*time.Millisecond).UnixNano(), at.Add(time.Second).UnixNano(), usage,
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
			(call_id,item_id,session_id,run_id,segment_id,state,started_at,finished_at,result_digest,model_result)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			"tool:export:1", "item_export_spawn", sessionID.String(), root.ID(), fmt.Sprintf("seg_tool_%d", index), state,
			at.Add(time.Duration(index)*time.Second).UnixNano(), at.Add(time.Duration(index+1)*time.Second).UnixNano(), digest, result,
		); err != nil {
			t.Fatal(err)
		}
	}
	content := testsupport.Must(framevalue.EncodeJSON(map[string]string{"text": "retained observation"}))
	for i, subject := range []annotation.Subject{
		{RunID: root.ID()},
		{ItemID: childItemID.ItemID},
		{SessionID: root.SessionID(), RunID: testsupport.MustRunID("run_already_removed")},
		{SessionID: child.SessionID(), RunID: child.ID(), ItemID: childItemID.ItemID},
		{},
	} {
		entry := annotation.Entry{CommandID: fmt.Sprintf("note-%d", i), Source: extension.AnnotationSource{ContributionSource: extension.ContributionSource{InstallationID: "f630f241-28b4-4fba-89bb-ddac2710a683", Release: framevalue.Hash([]byte("original release")).String(), Contribution: "notes"}, ContractReference: "test.notes.v1"}, Subject: subject, Content: content, CreatedAt: at}
		if err := db.Annotations.Append(t.Context(), entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	rt := openTestRuntime(t, cfg)
	if err := rt.CreateFeedback(t.Context(), protocol.FeedbackRequest{
		SessionID: sessionID.String(), Payload: `{"rating":"negative","text":"  misses the requested behavior  "}`,
	}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	rt = restartRuntime(t, rt, cfg)
	request := protocol.ExportTrajectoryRequest{SessionID: sessionID.String()}
	if response, err := rt.ExportTrajectory(t.Context(), request, protocol.CallOptions{}); !errors.Is(err, protocol.ErrCapabilityNotNeg) || response != nil {
		t.Fatalf("child evidence without capability = %v, %v", response, err)
	}
	options := protocol.CallOptions{RequestMeta: protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
		Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
	}}}
	timeline := protocol.ListSessionTrajectoryRequest{SessionID: sessionID.String()}
	page, err := rt.ListSessionTrajectory(t.Context(), timeline, options)
	if err != nil || len(page.Data) != 100 || page.Data[0].Model == nil || page.Data[0].Model.CallID != "model:export:100" {
		t.Fatalf("first trajectory page did not start at the latest root call: %v", err)
	}
	// These three sources share a timestamp. Every page boundary must retain
	// the original root-only scope and advance by the complete ordering key.
	timeline.Limit = new(1)
	for _, want := range []protocol.TrajectoryEntryType{protocol.TrajectoryEntryRun, protocol.TrajectoryEntryModel, protocol.TrajectoryEntryItem} {
		timeline.Cursor = page.NextCursor
		page, err = rt.ListSessionTrajectory(t.Context(), timeline, options)
		if err != nil || len(page.Data) != 1 || page.Data[0].Type != want || !page.Data[0].OccurredAt.Equal(at) {
			t.Fatalf("trajectory continuation for %s = %+v, %v", want, page, err)
		}
	}
	if page.Data[0].Item.ID != spawnID.String() || page.NextCursor != "" {
		t.Fatalf("root trajectory included child evidence: %+v", page)
	}
	calls, err := rt.ListModelInvocations(t.Context(), protocol.ListModelInvocationsRequest{RunID: root.ID().String()}, options)
	if err != nil || len(calls.Data) == 0 || calls.Data[0].CallID != "model:export:100" {
		t.Fatalf("model invocation page = %+v, %v", calls, err)
	}
	exported, err := rt.ExportTrajectory(t.Context(), request, options)
	if err != nil {
		t.Fatal(err)
	}
	trajectory := exported.Trajectory
	if trajectory.SchemaVersion != protocol.SessionTrajectoryVersion || trajectory.Session.ID != sessionID.String() ||
		len(trajectory.Runs) != 2 || len(trajectory.Items) != 2 || len(trajectory.ModelInvocations) != 102 ||
		len(trajectory.ToolAttempts) != 2 || len(trajectory.Messages) != 1 || len(trajectory.Annotations) != 5 {
		t.Fatalf("incomplete exported evidence: runs=%d items=%d models=%d tools=%d messages=%d feedback=%d",
			len(trajectory.Runs), len(trajectory.Items), len(trajectory.ModelInvocations), len(trajectory.ToolAttempts), len(trajectory.Messages), len(trajectory.Annotations))
	}
	for i, want := range []string{"note-0", "note-1", "note-2", "note-3"} {
		if got := trajectory.Annotations[i].CommandID; got != want {
			t.Fatalf("annotation %d = %q, want %q", i, got, want)
		}
	}
	for _, captured := range trajectory.Runs {
		if captured.Provider != selection.Provider() || captured.Model != selection.Model() || captured.ReasoningEffort != selection.ReasoningEffort() {
			t.Fatalf("exported Run %s changed its captured model: %s/%s (%s)", captured.ID, captured.Provider, captured.Model, captured.ReasoningEffort)
		}
	}
	if trajectory.ModelInvocations[0].CallID != "model:export:000" || trajectory.ToolAttempts[0].CallID != "tool:export:1" {
		t.Fatal("export changed persisted execution identities")
	}
	if trajectory.ModelInvocations[0].Usage == nil || trajectory.ModelInvocations[1].Usage != nil ||
		trajectory.ModelInvocations[101].State != protocol.ModelInvocationUnknown {
		t.Fatal("export lost absent, reported-zero, or unknown invocation evidence")
	}
	if trajectory.ToolAttempts[0].SegmentID == trajectory.ToolAttempts[1].SegmentID ||
		trajectory.ToolAttempts[0].State != protocol.ToolAttemptIncomplete || trajectory.ToolAttempts[1].State != protocol.ToolAttemptCompleted {
		t.Fatalf("Tool attempt history = %+v", trajectory.ToolAttempts)
	}
	if !slices.ContainsFunc(trajectory.Annotations, func(entry protocol.SessionAnnotation) bool {
		var signal map[string]string
		return json.Unmarshal(entry.Content, &signal) == nil && signal["text"] == "  misses the requested behavior  " &&
			signal["rating"] == "negative" && entry.Source.ContractReference == pluginsdk.FeedbackReference
	}) {
		t.Fatal("export rewrote the user's independent quality signal")
	}
	for _, entry := range trajectory.Annotations {
		if entry.CreatedAt.After(trajectory.CollectedAt) {
			t.Fatal("export collection timestamp precedes included feedback")
		}
	}
	encoded, err := json.Marshal(trajectory)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]jsontext.Value
	if err := json.Unmarshal(encoded, &document); err != nil || len(document["limitations"]) == 0 {
		t.Fatalf("structured evidence document = %v", err)
	}
	if _, importable := document["version"]; importable {
		t.Fatal("evaluation document masquerades as an importable Session artifact")
	}
}
