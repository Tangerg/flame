package bootstrap

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestResearchKeepsPageEvidenceAndHidesRevokedSources(t *testing.T) {
	study := openResearchFixture(t)
	for _, name := range []string{"review-supplier-quotes", "review-research-evidence"} {
		if !slices.ContainsFunc(study.knowledgebase.Selected.Skills, func(skill protocol.PluginSkill) bool {
			return skill.Name == name
		}) {
			t.Fatalf("the installed research package did not admit %q", name)
		}
	}
	if !slices.ContainsFunc(study.knowledgebase.Selected.Components, func(component protocol.PluginClientComponent) bool {
		return component.ID == "work-inbox" && component.Placement == extension.ComponentPlacementWorkspaceView &&
			component.Contribution == "knowledgebase-operations"
	}) {
		t.Fatal("the installed research package did not admit its workspace inbox")
	}
	context := func(title, key string) *protocol.Session {
		return study.runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: title, ProjectID: study.project}, key).(*protocol.Session)
	}
	started := context("Research", "research-session")
	const old = "Overview\fLimit 30\nIndependent metric 12\f"
	study.importSource("limit", study.project, old, 0, "research-import-limit")
	study.importSource("check", study.project, "Independent checks\fLimit verified\nMetric verified\f", 0, "research-import-check")
	study.importSource("other", study.otherProject, "Other Project private text", 0, "research-import-other")
	accept := func(id, statement string, line int) {
		t.Helper()
		result := study.call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
			"project": study.project, "id": id, "expectedRevision": 0, "statement": statement,
			"reason": "Both passages inspected",
			"citations": []map[string]any{
				{"documentId": "limit", "revision": 1, "page": 2, "firstLine": line, "lastLine": line},
				{"documentId": "check", "revision": 1, "page": 2, "firstLine": line, "lastLine": line},
			},
		}, "research-accept-"+id)
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
	}
	accept("limit", "Limit is 30", 1)
	accept("metric", "Independent metric is 12", 2)
	const originalContent = `{"title":"Payments","slides":[{"title":"Limit evidence","elements":[{"type":"chart","chart":"bar","title":"Verified limit","x":1,"y":1,"width":8,"height":4,"series":[{"name":"Limit","labels":["Payments"],"values":[30]}]}]}]}`
	var chart struct {
		ID         string `json:"id"`
		DocumentID string `json:"documentId"`
	}
	study.nativeCall("create", map[string]any{
		"format": "pptx", "title": "Verified limits", "project": study.project, "contentJSON": originalContent,
		"provenance": map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "count", "reproduction": "Compare the two inspected source lines."},
	}, "create-research-chart", &chart)
	documentID, revision := chart.DocumentID, chart.ID
	if documentID == "" || revision == "" {
		t.Fatalf("native chart create did not identify its revision: %+v", chart)
	}
	var projected struct {
		LayoutJSON string `json:"layoutJSON"`
	}
	study.nativeCall("slides", map[string]string{"id": documentID, "revision": revision}, "", &projected)
	var layout struct {
		Slides []struct {
			Elements []struct {
				ID    string `json:"id"`
				Kind  string `json:"kind"`
				Chart *struct {
					Data jsontext.Value `json:"data"`
				} `json:"chart"`
			} `json:"elements"`
		} `json:"slides"`
	}
	if err := json.Unmarshal([]byte(projected.LayoutJSON), &layout); err != nil {
		t.Fatal(err)
	}
	if len(layout.Slides) != 1 {
		t.Fatalf("invalid chart layout: %s", projected.LayoutJSON)
	}
	chartIndex := slices.IndexFunc(layout.Slides[0].Elements, func(element struct {
		ID    string `json:"id"`
		Kind  string `json:"kind"`
		Chart *struct {
			Data jsontext.Value `json:"data"`
		} `json:"chart"`
	}) bool {
		return element.Kind == "chart"
	})
	if chartIndex < 0 || layout.Slides[0].Elements[chartIndex].Chart == nil {
		t.Fatalf("invalid native chart: %s", projected.LayoutJSON)
	}
	element := layout.Slides[0].Elements[chartIndex]
	method := map[string]string{"name": "Two-source verification", "instructions": "Compare the original page lines, then update the native chart."}
	workTitle := strings.Repeat("研", 127) + "📊"
	workInput := func(id string) map[string]any {
		return map[string]any{
			"project": study.project, "id": id, "expectedRevision": 0, "title": workTitle,
			"method": method, "claims": []map[string]any{{"id": "limit", "revision": 1}},
			"artifact": map[string]string{"installationId": study.deliverablesID, "id": documentID, "revision": revision, "object": element.ID},
		}
	}
	untitled := workInput("limit-work")
	untitled["title"] = " "
	for range 2 {
		result := study.call(testsupport.KnowledgebaseAcceptWorkV1Method, untitled, "accept-untitled")
		if result.Failure == nil || result.Failure.Code != "invalid_work" {
			t.Fatalf("expected the original refusal for untitled research work: %+v", result)
		}
	}
	acceptWork := func(id string) testsupport.KnowledgebaseAcceptWorkV1OutputWireWorkReceipt {
		t.Helper()
		result := study.call(testsupport.KnowledgebaseAcceptWorkV1Method, workInput(id), "accept-work-"+id)
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		var receipt testsupport.KnowledgebaseAcceptWorkV1OutputWireWorkReceipt
		if err := json.Unmarshal([]byte(result.Output), &receipt); err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	work := acceptWork("limit-work")
	if original := acceptWork("limit-work"); original.MethodVersion != work.MethodVersion || original.Revision.String() != work.Revision.String() {
		t.Fatal("replay replaced the accepted work")
	}
	if second := acceptWork("same-method"); second.MethodVersion != work.MethodVersion || second.MethodVersion == "" {
		t.Fatal("reusing the same procedure invented a new method version")
	}
	readWork := func() testsupport.KnowledgebaseWorkView {
		t.Helper()
		result := study.call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{"project": study.project, "id": work.Id}, "")
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		var view testsupport.KnowledgebaseWorkView
		if err := json.Unmarshal([]byte(result.Output), &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	accepted := readWork()
	if accepted.Title != workTitle {
		t.Errorf("accepted work title = %q, want %q", accepted.Title, workTitle)
	}
	if accepted.State != "current" || accepted.Evidence == nil || len(accepted.Claims) != 1 || len(accepted.Claims[0].Evidence) != 2 {
		t.Fatalf("accepted work lacks exact page lines and native revision: %+v", accepted)
	}
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: study.knowledgebase.ID}, Name: "knowledgebase"}
	workTool := func(tool protocol.MCPTool) bool { return tool.Name == "read_research" }
	tools := study.runtime.poMCPTools(server, func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, workTool)
	})
	study.provider.toolName.Store(tools[slices.IndexFunc(tools, workTool)].ModelName)
	readThroughSession := func(project, task string) string {
		t.Helper()
		session := study.runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{ProjectID: project, Title: task}, "session-"+task).(*protocol.Session)
		run := study.runtime.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: task}},
		}, protocol.CallMetadata{IdempotencyKey: "run-" + task, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if run.Failure != nil {
			t.Fatal(run.Failure)
		}
		for _, err := range run.Events {
			if err != nil {
				t.Fatal(err)
			}
		}
		started := run.Value.(*protocol.StartRunResponse)
		finished := study.runtime.must(delivery.RunsGet, protocol.GetRunRequest{RunID: started.RunID}, "").(*protocol.RunRef)
		if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
			t.Fatalf("read research work did not complete: %+v", finished.Outcome)
		}
		study.provider.mu.Lock()
		defer study.provider.mu.Unlock()
		result := study.provider.retrieved[task]
		if result == "" {
			t.Fatal("the new Session did not receive the original Work result")
		}
		return result
	}
	acceptedView := study.call(testsupport.KnowledgebaseReadWorkV1Method,
		map[string]any{"project": study.project, "id": work.Id, "revision": 1}, "")
	retrieved, err := framevalue.ParseJSON([]byte(readThroughSession(study.project, "reuse-saved-method")))
	if err != nil {
		t.Fatal(err)
	}
	// The model reads the same Work with snake_case keys.
	if result, err := pluginsdk.WireInput[testsupport.KnowledgebaseWorkView](retrieved); err != nil ||
		acceptedView.Failure != nil || result.String() != acceptedView.Output {
		t.Fatalf("the model Tool and research view read different Work: %+v, %s, %v", acceptedView, result.String(), err)
	}
	if foreign := readThroughSession(study.otherProject, "read-foreign-method"); !strings.Contains(foreign, "not found") ||
		strings.Contains(foreign, method["instructions"]) {
		t.Fatalf("a different Project received private Work: %s", foreign)
	}
	operations, err := json.Marshal(map[string]any{"operations": []any{map[string]any{
		"type": "setChartData", "id": element.ID, "expect": element.Chart.Data,
		"data": map[string]any{"categories": []string{"Payments"}, "series": []any{map[string]any{"name": "Limit", "values": []int{20}}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	study.nativeCall("edit", map[string]string{"id": documentID, "expectedRevision": revision, "operationsJSON": string(operations)}, "update-research-chart", &chart)
	updatedRevision := chart.ID
	if updatedRevision == "" || updatedRevision == revision {
		t.Fatalf("editing the chart did not create a new native revision: %+v", chart)
	}
	study.importSource("limit", study.project, "Overview\fLimit 20\nIndependent metric 12\f", 1, "research-update-limit")

	study.runtime = reopenPluginRuntime(t, study.runtime, &study.config)
	if changed := readWork(); changed.State != "recheck" || changed.Artifact == nil || changed.Evidence == nil ||
		changed.Artifact.Revision != revision || changed.Evidence.Head == nil || *changed.Evidence.Head != updatedRevision ||
		!changed.Evidence.ObjectAtHead || changed.Claims[0].State != "recheck" {
		t.Fatalf("restart lost the chart head or source invalidation: %+v", changed)
	}
	var exported struct {
		ID string `json:"id"`
	}
	study.nativeCall("export", map[string]string{"id": documentID, "revision": updatedRevision, "kind": "native"}, "export-current-chart", &exported)
	var chunk struct {
		Base64 string `json:"base64"`
		Done   bool   `json:"done"`
	}
	study.nativeCall("download", map[string]any{"assetId": exported.ID, "offset": 0, "length": 196608}, "", &chunk)
	native, err := base64.StdEncoding.DecodeString(chunk.Base64)
	if err != nil || !chunk.Done {
		t.Fatalf("native chart export incomplete: %v", err)
	}
	archive, err := zip.NewReader(bytes.NewReader(native), int64(len(native)))
	if err != nil {
		t.Fatal(err)
	}
	editable := false
	for _, part := range archive.File {
		if !strings.HasPrefix(part.Name, "ppt/charts/chart") || !strings.HasSuffix(part.Name, ".xml") {
			continue
		}
		reader, err := part.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		editable = editable || bytes.Contains(raw, []byte(">20<"))
	}
	if !editable {
		t.Fatal("the editable PPTX did not contain the latest chart data")
	}
	reopened := context("Review evidence", "research-reopen")
	if reopened.ID == started.ID || reopened.ProjectID != started.ProjectID {
		t.Fatal("the independent Session did not retain the Project identity")
	}
	read := func(id string) testsupport.KnowledgebaseReadClaimV1OutputWireClaimRead {
		t.Helper()
		result := study.call(testsupport.KnowledgebaseReadClaimV1Method, map[string]any{
			"project": reopened.ProjectID, "id": id, "revision": 1,
		}, "")
		var claim testsupport.KnowledgebaseReadClaimV1OutputWireClaimRead
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		if err := json.Unmarshal([]byte(result.Output), &claim); err != nil {
			t.Fatal(err)
		}
		return claim
	}
	limit, metric := read("limit"), read("metric")
	if limit.State != "recheck" || len(limit.Evidence) != 2 ||
		limit.Evidence[0].Excerpt != "Limit 30" || !limit.Evidence[0].NeedsRecheck ||
		limit.Evidence[1].NeedsRecheck || metric.State != "current" {
		t.Fatalf("source update did not preserve original evidence and localize recheck: limit=%+v metric=%+v", limit, metric)
	}

	inaccessible := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{"project": study.project, "id": "other", "page": 1}, "")
	if inaccessible.Failure == nil || inaccessible.Failure.Code != "not_found" {
		t.Fatalf("same-title material escaped the Project boundary: %+v", inaccessible)
	}
	moved := study.call(testsupport.KnowledgebaseMoveV1Method, map[string]any{
		"id": "limit", "project": study.project, "targetProject": study.otherProject, "expectedRevision": 2,
	}, "research-revoke")
	if moved.Failure != nil {
		t.Fatal(moved.Failure)
	}
	listed := study.call(testsupport.KnowledgebaseListClaimsV1Method, map[string]any{"project": study.project}, "")
	if listed.Failure != nil || strings.Contains(listed.Output, "Limit is 30") || strings.Contains(listed.Output, "Independent metric is 12") {
		t.Fatalf("claim list exposed stale source text: %+v", listed)
	}
	revoked := read("limit")
	if revoked.State != "unavailable" || revoked.Statement != nil || revoked.Reason != nil || len(revoked.Evidence) != 0 {
		t.Fatalf("revoked evidence leaked by historical link: %+v", revoked)
	}
	if hidden := readWork(); hidden.State != "recheck" || hidden.Title != "" || hidden.Artifact != nil ||
		hidden.Evidence != nil || hidden.Method != nil || len(hidden.Claims) != 1 || hidden.Claims[0].Statement != nil {
		t.Fatalf("research work retained links or content derived from revoked material: %+v", hidden)
	}
	var modelView testsupport.KnowledgebaseWorkView
	if result := readThroughSession(study.project, "read-work-after-withdrawal"); json.Unmarshal([]byte(result), &modelView) != nil ||
		modelView.State != "recheck" || modelView.Method != nil || modelView.Artifact != nil || strings.Contains(result, "Limit 30") {
		t.Fatalf("the model received Work evidence after withdrawal: %s", result)
	}
	oldLink := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{
		"project": study.project, "id": "limit", "revision": 1, "page": 2,
	}, "")
	if oldLink.Failure == nil || oldLink.Failure.Code != "not_found" {
		t.Fatalf("revoked historical page remained readable: %+v", oldLink)
	}

}
