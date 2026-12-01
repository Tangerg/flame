package bootstrap

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"encoding/xml"
	"io"
	"io/fs"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	framecall "github.com/Tangerg/frame/call"
	framevalue "github.com/Tangerg/frame/value"
)

func TestResearchKeepsPageEvidenceAndHidesRevokedSources(t *testing.T) {
	kb := &knowledgeProvider{
		t: t, toolArguments: `{"id":"limit-work","revision":1}`,
		referenced: map[string]string{}, retrieved: map[string]string{},
	}
	provider := httptest.NewServer(kb)
	t.Cleanup(provider.Close)
	cfg := poMCPConfig(t)
	cfg.distribution.WorkspaceTools = workspaceToolsReadOnly
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai-compatible", "knowledge-model")
	r := poMCPOpen(t, cfg)
	activateModelProviders(r)
	if _, err := r.host.application.delivery.Models.ListProviders(t.Context()); err != nil {
		t.Fatal(err)
	}
	baseURL, token := provider.URL+"/v1", "local-research-fixture"
	for _, name := range []string{"openai", "openai-compatible"} {
		r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: name,
			BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &baseURL},
			APIKey:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &token},
		}, "research-provider-"+name)
	}
	r.must(delivery.ModelsSetEmbeddingRole, protocol.EmbeddingRole{Provider: "openai", Model: "text-embedding-3-small"}, "research-embedding")
	analysis := r.installAndInspect(filepath.Join(firstPartyPackages, "analysis"), "install-quote-analysis")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: analysis.ID, Enabled: true}, "enable-quote-analysis")
	deliverables := r.installAndInspect(filepath.Join(firstPartyPackages, "deliverables"), "install-research-deliverables")
	if os.Getenv("FLAME_DELIVERABLES_OCR_TESTS") == "1" {
		values := map[string]protocol.PluginValueChange{}
		for name, key := range map[string]string{
			"pdfinfo-executable":       "FLAME_DELIVERABLES_PDFINFO",
			"pdftoppm-executable":      "FLAME_DELIVERABLES_PDFTOPPM",
			"pdftotext-executable":     "FLAME_DELIVERABLES_PDFTOTEXT",
			"tesseract-executable":     "FLAME_DELIVERABLES_TESSERACT",
			"tesseract-data-directory": "FLAME_DELIVERABLES_TESSDATA",
			"tool-installation-roots":  "FLAME_DELIVERABLES_TOOL_ROOTS",
		} {
			if value := os.Getenv(key); value != "" {
				values[name] = protocol.PluginValueChange{Type: protocol.PluginValueSet, Value: &value}
			}
		}
		r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{InstallationID: deliverables.ID, Digest: deliverables.Selected.Digest, ValueChanges: values}, "configure-research-render")
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: deliverables.ID, Enabled: true}, "enable-research-deliverables")
	deliverables = r.pluginInstallation(deliverables.ID)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "knowledgebase"))
	for _, name := range []string{"review-supplier-quotes", "review-research-evidence"} {
		if !slices.ContainsFunc(installed.Selected.Skills, func(skill protocol.PluginSkill) bool {
			return skill.Name == name
		}) {
			t.Fatalf("the installed research package did not admit %q", name)
		}
	}
	if !slices.ContainsFunc(installed.Selected.Components, func(component protocol.PluginClientComponent) bool {
		return component.ID == "work-inbox" && component.Placement == extension.ComponentPlacementWorkspaceView &&
			component.Contribution == "knowledgebase-operations"
	}) {
		t.Fatal("the installed research package did not admit its workspace inbox")
	}
	request := knowledgebaseRequests(t, installed)
	call := func(method string, input any, key string) *protocol.CallPluginResponse {
		t.Helper()
		return r.must(delivery.PluginsCall, request(method, input), key).(*protocol.CallPluginResponse)
	}
	nativeCall := func(t *testing.T, method string, input any, key string, out any) {
		t.Helper()
		contribution := slices.IndexFunc(deliverables.Selected.Contributions, func(value protocol.PluginContribution) bool {
			return value.ID == "deliverables"
		})
		if contribution < 0 {
			t.Fatal("deliverables capability is missing")
		}
		contract, err := plugincontract.ParseCapability([]byte(deliverables.Selected.Contributions[contribution].Contract))
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		response := r.must(delivery.PluginsCall, protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{InstallationID: deliverables.ID, Digest: deliverables.Selected.Digest,
				Contribution: "deliverables", Contract: contract.Identity().String(), Method: "flame.deliverables/" + method + ".v1",
				Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: deliverables.ID}},
			Input: encoded.String(),
		}, key).(*protocol.CallPluginResponse)
		if response.Failure != nil {
			t.Fatal(response.Failure)
		}
		if err := json.Unmarshal([]byte(response.Output), out); err != nil {
			t.Fatalf("%s output: %v", method, err)
		}
	}
	first := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Payments research"}, "research-new").(*protocol.Project)
	second := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Independent work"}, "research-other").(*protocol.Project)
	renderPDF := func(t *testing.T, source []byte, title, key string) map[string]string {
		t.Helper()
		digest := sha256.Sum256(source)
		var upload struct {
			ID string `json:"id"`
		}
		nativeCall(t, "upload", map[string]any{"size": len(source), "sha256": hex.EncodeToString(digest[:])}, key+"-upload", &upload)
		offset := 0
		for chunk := range slices.Chunk(source, 128<<10) {
			var appended any
			nativeCall(t, "append", map[string]any{"uploadId": upload.ID, "offset": offset, "base64": base64.StdEncoding.EncodeToString(chunk)}, key+"-append-"+strconv.Itoa(offset), &appended)
			offset += len(chunk)
		}
		var pdf struct {
			ID         string `json:"id"`
			DocumentID string `json:"documentId"`
		}
		nativeCall(t, "import", map[string]any{
			"title": title, "format": "pdf", "project": first.ID, "uploadId": upload.ID,
			"provenance": map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "", "reproduction": ""},
		}, key+"-native-import", &pdf)
		var render struct {
			ID string `json:"id"`
		}
		nativeCall(t, "render", map[string]string{"id": pdf.DocumentID, "revision": pdf.ID}, key+"-render", &render)
		return map[string]string{"installationId": deliverables.ID, "id": pdf.DocumentID, "revision": pdf.ID, "render": render.ID}
	}
	context := func(title, key string) *protocol.Session {
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: title, ProjectID: first.ID}, key).(*protocol.Session)
	}
	started := context("Research", "research-session")
	importSource := func(id, project, text string, expected int, key string) {
		t.Helper()
		result := call(testsupport.KnowledgebaseImportV1Method, map[string]any{
			"content":          map[string]any{"id": id, "title": "Payment guide", "source": id + ".txt", "project": project, "text": text},
			"expectedRevision": expected,
		}, key)
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
	}
	const old = "Overview\fLimit 30\nIndependent metric 12\f"
	importSource("limit", first.ID, old, 0, "research-import-limit")
	importSource("check", first.ID, "Independent checks\fLimit verified\nMetric verified\f", 0, "research-import-check")
	importSource("other", second.ID, "Other Project private text", 0, "research-import-other")
	accept := func(id, statement string, line int) {
		t.Helper()
		result := call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
			"project": first.ID, "id": id, "expectedRevision": 0, "statement": statement,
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
	nativeCall(t, "create", map[string]any{
		"format": "pptx", "title": "Verified limits", "project": first.ID, "contentJSON": originalContent,
		"provenance": map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "count", "reproduction": "Compare the two inspected source lines."},
	}, "create-research-chart", &chart)
	documentID, revision := chart.DocumentID, chart.ID
	if documentID == "" || revision == "" {
		t.Fatalf("native chart create did not identify its revision: %+v", chart)
	}
	var projected struct {
		LayoutJSON string `json:"layoutJSON"`
	}
	nativeCall(t, "slides", map[string]string{"id": documentID, "revision": revision}, "", &projected)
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
	workInput := func(id string) map[string]any {
		return map[string]any{
			"project": first.ID, "id": id, "expectedRevision": 0, "title": "Limit is 30",
			"method": method, "claims": []map[string]any{{"id": "limit", "revision": 1}},
			"artifact": map[string]string{"installationId": deliverables.ID, "id": documentID, "revision": revision, "object": element.ID},
		}
	}
	untitled := workInput("limit-work")
	untitled["title"] = " "
	for range 2 {
		result := call(testsupport.KnowledgebaseAcceptWorkV1Method, untitled, "accept-untitled")
		if result.Failure == nil || result.Failure.Code != "invalid_work" {
			t.Fatalf("expected the original refusal for untitled research work: %+v", result)
		}
	}
	acceptWork := func(id string) testsupport.KnowledgebaseAcceptWorkV1OutputWireWorkReceipt {
		t.Helper()
		result := call(testsupport.KnowledgebaseAcceptWorkV1Method, workInput(id), "accept-work-"+id)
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
		result := call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{"project": first.ID, "id": work.Id}, "")
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		var view testsupport.KnowledgebaseWorkView
		if err := json.Unmarshal([]byte(result.Output), &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	if current := readWork(); current.State != "current" || current.Evidence == nil || len(current.Claims) != 1 || len(current.Claims[0].Evidence) != 2 {
		t.Fatalf("accepted work lacks exact page lines and native revision: %+v", current)
	}
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "knowledgebase"}
	workTool := func(tool protocol.MCPTool) bool { return tool.Name == "read_research_work" }
	tools := r.poMCPTools(server, func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, workTool)
	})
	kb.toolName.Store(tools[slices.IndexFunc(tools, workTool)].ModelName)
	readThroughSession := func(project, task string) string {
		t.Helper()
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{ProjectID: project, Title: task}, "session-"+task).(*protocol.Session)
		run := r.endpoint.Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: task}},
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
		finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: started.RunID}, "").(*protocol.RunRef)
		if finished.Outcome == nil || finished.Outcome.Type != protocol.OutcomeCompleted {
			t.Fatalf("read research work did not complete: %+v", finished.Outcome)
		}
		kb.mu.Lock()
		defer kb.mu.Unlock()
		result := kb.retrieved[task]
		if result == "" {
			t.Fatal("the new Session did not receive the original Work result")
		}
		return result
	}
	acceptedView := call(testsupport.KnowledgebaseReadWorkV1Method,
		map[string]any{"project": first.ID, "id": work.Id, "revision": 1}, "")
	if result, err := framevalue.ParseJSON([]byte(readThroughSession(first.ID, "reuse-saved-method"))); err != nil ||
		acceptedView.Failure != nil || result.String() != acceptedView.Output {
		t.Fatalf("the model Tool and research view read different Work: %+v, %s, %v", acceptedView, result.String(), err)
	}
	if foreign := readThroughSession(second.ID, "read-foreign-method"); !strings.Contains(foreign, "not found") ||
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
	nativeCall(t, "edit", map[string]string{"id": documentID, "expectedRevision": revision, "operationsJSON": string(operations)}, "update-research-chart", &chart)
	updatedRevision := chart.ID
	if updatedRevision == "" || updatedRevision == revision {
		t.Fatalf("editing the chart did not create a new native revision: %+v", chart)
	}
	importSource("limit", first.ID, "Overview\fLimit 20\nIndependent metric 12\f", 1, "research-update-limit")

	r = reopenPluginRuntime(t, r, &cfg)
	if changed := readWork(); changed.State != "recheck" || changed.Artifact == nil || changed.Evidence == nil ||
		changed.Artifact.Revision != revision || changed.Evidence.Head == nil || *changed.Evidence.Head != updatedRevision ||
		!changed.Evidence.ObjectAtHead || changed.Claims[0].State != "recheck" {
		t.Fatalf("restart lost the chart head or source invalidation: %+v", changed)
	}
	var exported struct {
		ID string `json:"id"`
	}
	nativeCall(t, "export", map[string]string{"id": documentID, "revision": updatedRevision, "kind": "native"}, "export-current-chart", &exported)
	var chunk struct {
		Base64 string `json:"base64"`
		Done   bool   `json:"done"`
	}
	nativeCall(t, "download", map[string]any{"assetId": exported.ID, "offset": 0, "length": 196608}, "", &chunk)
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
		result := call(testsupport.KnowledgebaseReadClaimV1Method, map[string]any{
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

	inaccessible := call(testsupport.KnowledgebaseReadV2Method, map[string]any{"project": first.ID, "id": "other", "page": 1}, "")
	if inaccessible.Failure == nil || inaccessible.Failure.Code != "not_found" {
		t.Fatalf("same-title material escaped the Project boundary: %+v", inaccessible)
	}
	moved := call(testsupport.KnowledgebaseMoveV1Method, map[string]any{
		"id": "limit", "project": first.ID, "targetProject": second.ID, "expectedRevision": 2,
	}, "research-revoke")
	if moved.Failure != nil {
		t.Fatal(moved.Failure)
	}
	listed := call(testsupport.KnowledgebaseListClaimsV1Method, map[string]any{"project": first.ID}, "")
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
	if result := readThroughSession(first.ID, "read-work-after-withdrawal"); json.Unmarshal([]byte(result), &modelView) != nil ||
		modelView.State != "recheck" || modelView.Method != nil || modelView.Artifact != nil || strings.Contains(result, "Limit 30") {
		t.Fatalf("the model received Work evidence after withdrawal: %s", result)
	}
	oldLink := call(testsupport.KnowledgebaseReadV2Method, map[string]any{
		"project": first.ID, "id": "limit", "revision": 1, "page": 2,
	}, "")
	if oldLink.Failure == nil || oldLink.Failure.Code != "not_found" {
		t.Fatalf("revoked historical page remained readable: %+v", oldLink)
	}

	t.Run("moves preserve the original material and its revision limit", func(t *testing.T) {
		const id = "moving-source"
		from, to := first.ID, second.ID
		move := func(id, project, target string, revision int, key string) *protocol.CallPluginResponse {
			t.Helper()
			return call(testsupport.KnowledgebaseMoveV1Method, map[string]any{
				"id": id, "project": project, "targetProject": target, "expectedRevision": revision,
			}, key)
		}
		if reply := move(id, from, to, 1, "move-before-import"); reply.Failure == nil || reply.Failure.Code != "not_found" {
			t.Errorf("moving an absent document returned %+v", reply.Failure)
		}
		importSource(id, from, "Original material", 0, "import-moving-source")
		const retained = 32
		for revision := 1; revision <= retained; revision++ {
			if reply := move(id, from, to, revision, "move-source-"+strconv.Itoa(revision)); reply.Failure != nil {
				t.Fatal(reply.Failure)
			}
			from, to = to, from
		}
		if reply := move(id, to, from, retained, "move-from-former-project"); reply.Failure == nil || reply.Failure.Code != "not_found" {
			t.Errorf("a stale move from the former Project returned %+v", reply.Failure)
		}
		if reply := move(id, from, to, retained+1, "move-at-capacity"); reply.Failure == nil || reply.Failure.Code != "capacity" {
			t.Errorf("moving past the retained revision limit returned %+v", reply.Failure)
		}
		before := kb.embeddings.Load()
		reindexed := call(testsupport.KnowledgebaseReindexV1Method, map[string]any{"id": id, "expectedRevision": retained + 1}, "reindex-at-capacity")
		replaced := call(testsupport.KnowledgebaseImportV1Method, map[string]any{
			"content":          map[string]any{"id": id, "title": "Edited", "project": from, "source": id + ".txt", "text": "Edited material"},
			"expectedRevision": retained + 1,
		}, "replace-at-capacity")
		for _, reply := range []*protocol.CallPluginResponse{reindexed, replaced} {
			if reply.Failure == nil || reply.Failure.Code != "capacity" {
				t.Fatalf("indexing past the retained revision limit returned %+v", reply.Failure)
			}
		}
		if kb.embeddings.Load() != before {
			t.Fatal("an exhausted document dispatched an embedding")
		}
		for _, revision := range []int{1, retained + 1} {
			reply := call(testsupport.KnowledgebaseReadV2Method, map[string]any{"id": id, "project": from, "revision": revision, "page": 1}, "")
			var page testsupport.KnowledgebaseDocumentRead
			if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &page) != nil || page.Text != "Original material" || page.Document == nil || page.Document.Revision.String() != strconv.Itoa(revision) {
				t.Fatalf("could not read the retained revision %d: %+v", revision, reply)
			}
		}
	})

	t.Run("supplier comparisons require complete source prices and current terms", func(t *testing.T) {
		one, two := generatedNumber(t, "1"), generatedNumber(t, "2")
		start, end := generatedNumber(t, "3"), generatedNumber(t, "4")
		offer := func(id string) *testsupport.KnowledgebaseSupplierQuote {
			price := testsupport.KnowledgebaseCompareQuotesV2InputWireMaterialCitation{
				DocumentId: id, Revision: one, Page: one, FirstLine: one, LastLine: one, FirstColumn: start, LastColumn: end,
			}
			quantity := price
			quantity.FirstLine, quantity.LastLine = two, two
			return &testsupport.KnowledgebaseSupplierQuote{
				Label: id, Price: &price, TermsSource: &quantity,
				Terms: &testsupport.KnowledgebaseTerms{Currency: "USD", Rate: "1", CommonQuantity: "10", TaxBasisPoints: generatedNumber(t, "0")},
			}
		}
		firstOffer, secondOffer := offer("east"), offer("west")
		importSource("east", first.ID, "价\t12  USD\n量\t10", 0, "import-east")
		importSource("west", first.ID, "价\t20  USD\n量\t10", 0, "import-west")
		input := testsupport.KnowledgebaseQuoteComparisonInput{
			Project: first.ID, AnalysisInstallation: analysis.ID, Basis: &testsupport.KnowledgebaseCompareQuotesV2InputQuotesBasis{Currency: "USD", Unit: "part"},
			Offers: []*testsupport.KnowledgebaseSupplierQuote{firstOffer, secondOffer},
		}
		compare := func() testsupport.KnowledgebaseQuoteComparison {
			t.Helper()
			reply := call(testsupport.KnowledgebaseCompareQuotesV2Method, input, "")
			var result testsupport.KnowledgebaseQuoteComparison
			if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &result) != nil || len(result.Rows) != 2 {
				t.Fatalf("compare supplier prices: %+v", reply)
			}
			return result
		}
		if result := compare(); result.Summary == nil || result.Summary.Lowest != "1.20" || result.Summary.Highest != "2.00" {
			t.Fatalf("original prices did not produce the reviewed comparison: %+v", result)
		}
		priceOnly := offer("price-line")
		priceOnly.Terms.CommonQuantity = "12"
		importSource("price-line", first.ID, "  12  \n  12", 0, "price-and-quantity-on-separate-lines")
		input.Offers[0] = priceOnly
		priceOnly.TermsSource = &testsupport.KnowledgebaseCompareQuotesV2InputWireMaterialCitation{
			DocumentId: "price-line", Revision: one, Page: one, FirstLine: one, LastLine: one,
		}
		if reply := call(testsupport.KnowledgebaseCompareQuotesV2Method, input, ""); reply.Failure == nil || reply.Failure.Code != "invalid_quote_selection" {
			t.Errorf("the price cell and its containing price-only line counted as separate evidence: %+v", reply.Failure)
		}
		priceOnly.TermsSource.FirstLine, priceOnly.TermsSource.LastLine = two, two
		if result := compare(); result.Summary == nil || result.Summary.Lowest != "1.00" {
			t.Fatalf("the same number on a separate quantity line lost its calculation: %+v", result)
		}
		input.Offers[0] = firstOffer
		firstOffer.Price.LastColumn = start
		if reply := call(testsupport.KnowledgebaseCompareQuotesV2Method, input, ""); reply.Failure == nil || reply.Failure.Code != "invalid_quote_selection" {
			t.Errorf("accepted a partial source price: %+v", reply)
		}
		firstOffer.Price.LastColumn = end
		importSource("east", first.ID, "价\t120  USD\n量\t10", 1, "extend-east-price")
		changed := compare()
		east, west := changed.Rows[0], changed.Rows[1]
		if changed.Summary != nil || east.State != "recheck" || east.Calculation != nil || east.Evidence == nil ||
			!east.Evidence.NeedsRecheck || east.Evidence.Excerpt != "12" || west.State != "current" || west.Calculation == nil {
			t.Errorf("extending the original price left a stale calculation: %+v", changed)
		}
		importSource("west", first.ID, "价\t20  USD\n量\t100", 1, "extend-west-quantity")
		west = compare().Rows[1]
		if west.State != "recheck" || west.Calculation != nil || west.TermsEvidence == nil ||
			!west.TermsEvidence.NeedsRecheck || west.TermsEvidence.Excerpt != "10" {
			t.Errorf("extending the quoted quantity left the old terms current: %+v", west)
		}
	})

	t.Run("index a long PDF through its last page", func(t *testing.T) {
		if os.Getenv("FLAME_DELIVERABLES_OCR_TESTS") != "1" {
			t.Skip("requires the configured confined PDF renderers")
		}
		// The page-only copy of the repository reaudit extracts more than 128 KiB of UTF-8.
		source, err := os.ReadFile("../../../plugins/deliverables/backend/testdata/reaudit-pages.pdf")
		if err != nil {
			t.Fatal(err)
		}
		basis := renderPDF(t, source, "Repository reaudit", "long-native")
		const material = "long-native-pdf"
		imported := call(testsupport.KnowledgebaseImportPdfV1Method, map[string]any{
			"project": first.ID, "id": material, "expectedRevision": 0, "source": basis,
		}, "index-long-native")
		if imported.Failure != nil {
			t.Fatal(imported.Failure)
		}
		reply := call(testsupport.KnowledgebaseReadV2Method, map[string]any{
			"project": first.ID, "id": material, "revision": 1, "page": 39,
		}, "")
		var page testsupport.KnowledgebaseDocumentRead
		if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &page) != nil {
			t.Fatalf("cannot read the last page: %+v", reply)
		}
		if page.Pages.String() != "39" || page.Document == nil || page.Document.Pdf == nil || page.Document.Pdf.Render != basis["render"] ||
			(page.Document.Pdf.Gaps != nil && len(*page.Document.Pdf.Gaps) != 0) || !strings.Contains(page.Text, "复现路径可能包含本次临时目录的绝对路径") {
			t.Fatalf("the last page lost original text, coverage or its render: %+v", page)
		}
	})

	t.Run("correct a scanned page against its original PDF", func(t *testing.T) {
		if os.Getenv("FLAME_DELIVERABLES_OCR_TESTS") != "1" {
			t.Skip("requires the configured confined PDF renderers and OCR")
		}
		source, err := os.ReadFile("../../../plugins/deliverables/backend/testdata/research-quote.pdf")
		if err != nil {
			t.Fatal(err)
		}
		basis := renderPDF(t, source, "Supplier quote", "quote")
		importPDF := func(project, key string) *protocol.CallPluginResponse {
			return call(testsupport.KnowledgebaseImportPdfV1Method, map[string]any{
				"project": project, "id": "quote", "expectedRevision": 0, "source": basis,
			}, key)
		}
		if denied := importPDF(second.ID, "other-project-quote"); denied.Failure == nil || denied.Failure.Code != "not_found" {
			t.Fatalf("another Project imported the native quote: %+v", denied)
		}
		accepted := importPDF(first.ID, "exact-quote")
		if accepted.Failure != nil {
			t.Fatal(accepted.Failure)
		}
		if replay := importPDF(first.ID, "exact-quote"); replay.Failure != nil || replay.Output != accepted.Output {
			t.Fatalf("recovery did not return the original import receipt: %+v", replay)
		}
		readPage := func(revision, page int) testsupport.KnowledgebaseDocumentRead {
			t.Helper()
			reply := call(testsupport.KnowledgebaseReadV2Method, map[string]any{
				"project": first.ID, "id": "quote", "revision": revision, "page": page,
			}, "")
			var output testsupport.KnowledgebaseDocumentRead
			if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &output) != nil {
				t.Fatalf("cannot inspect original page: %+v", reply)
			}
			return output
		}
		original := readPage(1, 2)
		if !strings.HasPrefix(original.Text, "Supply quote A-108") || original.Pages.String() != "3" || original.Document.Pdf == nil ||
			original.Document.Pdf.Id != basis["id"] || original.Document.Pdf.Revision != basis["revision"] || original.Document.Pdf.Render != basis["render"] ||
			original.Document.Pdf.Gaps == nil || len(*original.Document.Pdf.Gaps) != 1 || (*original.Document.Pdf.Gaps)[0].String() != "3" {
			t.Fatalf("retained material lost OCR text, page coverage or native basis: %+v", original)
		}
		if blank := readPage(1, 3); blank.Text != "" {
			t.Fatalf("blank original page was not preserved: %+v", blank)
		}
		blankCitation := call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
			"project": first.ID, "id": "empty-quote", "expectedRevision": 0,
			"statement": "Unsubstantiated observation", "reason": "The selected page was blank",
			"citations": []map[string]any{{"documentId": "quote", "revision": 1, "page": 3, "firstLine": 1, "lastLine": 1}},
		}, "blank-page-citation")
		if blankCitation.Failure == nil || blankCitation.Failure.Code != "invalid_claim" {
			t.Fatalf("a blank OCR page became accepted evidence: %+v", blankCitation)
		}
		tableLine := func(text, value string) int {
			t.Helper()
			index := slices.IndexFunc(strings.Split(text, "\n"), func(line string) bool { return strings.Contains(line, value) })
			if index < 0 {
				t.Fatalf("source page omitted %q: %q", value, text)
			}
			return index + 1
		}
		nativeText := readPage(1, 1).Text
		header := tableLine(nativeText, "Unit Price USD")
		nativeLine := tableLine(nativeText, "310.00")
		scanHeader := tableLine(original.Text, "Unit Price USD")
		scanLine := tableLine(original.Text, "420.00")
		gapLine := tableLine(original.Text, "Pending quote")
		tableInput := func(project string, revision int) map[string]any {
			return map[string]any{
				"project": project, "id": "quote", "revision": revision,
				"header": map[string]int{"page": 1, "line": header},
				"ranges": []map[string]int{
					{"page": 1, "firstLine": header, "lastLine": nativeLine},
					{"page": 2, "firstLine": scanHeader, "lastLine": gapLine},
					{"page": 3, "firstLine": 1, "lastLine": 1},
				},
			}
		}
		readTable := func(revision int) testsupport.KnowledgebaseTableRead {
			t.Helper()
			reply := call(testsupport.KnowledgebaseReadTableV1Method, tableInput(first.ID, revision), "")
			var result testsupport.KnowledgebaseTableRead
			if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &result) != nil {
				t.Fatalf("cannot inspect the selected table: %+v", reply)
			}
			return result
		}
		table := readTable(1)
		if len(table.Header) != 3 || table.Header[2].Text != "Unit Price USD" || len(table.Rows) != 2 ||
			table.Rows[0].Page.String() != "1" || table.Rows[0].Cells[2].Text != "310.00" ||
			table.Rows[1].Page.String() != "2" || table.Rows[1].Cells[2].Text != "420.00" ||
			len(table.Gaps) != 2 || table.Gaps[0].Kind != "columns_unaligned" || table.Gaps[1].Kind != "empty_range" {
			t.Fatalf("mixed-source table lost values, boundaries, or gaps: %+v", table)
		}
		if denied := call(testsupport.KnowledgebaseReadTableV1Method, tableInput(second.ID, 1), ""); denied.Failure == nil || denied.Failure.Code != "not_found" {
			t.Fatalf("another Project read the original table: %+v", denied)
		}
		price := table.Rows[1].Cells[2]
		quantity := table.Rows[1].Cells[1]
		importSource("quote-b", first.ID, "Supply quote B-203\n310.00 CAD for 10 units, excluding tax", 0, "import-quote-b")
		importSource("quote-c", first.ID, "Supply quote C-801\n360.00 USD for 12 units, including tax", 0, "import-quote-c")
		compareQuotes := func(project string) testsupport.KnowledgebaseQuoteComparison {
			t.Helper()
			reply := call(testsupport.KnowledgebaseCompareQuotesV2Method, map[string]any{
				"project": project, "analysisInstallation": analysis.ID, "basis": map[string]string{"unit": "unit", "currency": "USD"},
				"offers": []map[string]any{
					{
						"label": "Supplier A", "price": map[string]any{"documentId": "quote", "revision": 1, "page": 2,
							"firstLine": scanLine, "lastLine": scanLine, "firstColumn": price.FirstColumn, "lastColumn": price.LastColumn},
						"termsSource": map[string]any{"documentId": "quote", "revision": 1, "page": 2,
							"firstLine": scanLine, "lastLine": scanLine, "firstColumn": quantity.FirstColumn, "lastColumn": quantity.LastColumn},
						"terms": map[string]any{"currency": "USD", "rate": "1", "commonQuantity": "12", "taxBasisPoints": 1000, "taxIncluded": true},
					},
					{
						"label": "Supplier B", "price": map[string]any{"documentId": "quote-b", "revision": 1, "page": 1,
							"firstLine": 2, "lastLine": 2, "firstColumn": 1, "lastColumn": 6},
						"termsSource": map[string]any{"documentId": "quote-b", "revision": 1, "page": 1, "firstLine": 2, "lastLine": 2},
						"terms":       map[string]any{"currency": "CAD", "rate": "0.8", "commonQuantity": "10", "taxBasisPoints": 1000, "taxIncluded": false},
					},
					{
						"label": "Supplier C", "price": map[string]any{"documentId": "quote-c", "revision": 1, "page": 1,
							"firstLine": 2, "lastLine": 2, "firstColumn": 1, "lastColumn": 6},
						"termsSource": map[string]any{"documentId": "quote-c", "revision": 1, "page": 1, "firstLine": 2, "lastLine": 2},
						"terms":       map[string]any{"currency": "USD", "rate": "1", "commonQuantity": "12", "taxBasisPoints": 1000, "taxIncluded": true},
					},
				},
			}, "")
			var comparison testsupport.KnowledgebaseQuoteComparison
			if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &comparison) != nil {
				t.Fatalf("cannot compare exact quotes: %+v", reply)
			}
			return comparison
		}
		comparison := compareQuotes(first.ID)
		if len(comparison.Rows) != 3 || comparison.Rule == nil || comparison.Summary == nil ||
			comparison.Summary.Lowest != "27.28" || comparison.Summary.Highest != "35.00" || comparison.Summary.Spread != "7.72" {
			t.Fatalf("supplier terms were not normalized on the same basis: %+v", comparison)
		}
		for index, want := range []string{"420.00", "310.00", "360.00"} {
			row := comparison.Rows[index]
			if row.State != "current" || row.Evidence == nil || row.Evidence.Excerpt != want || row.Calculation == nil ||
				row.TermsEvidence == nil || row.Calculation.State != "comparable" || row.Calculation.UnitPrice == nil {
				t.Fatalf("offer %d did not retain the source price and calculation: %+v", index, row)
			}
		}
		hidden := compareQuotes(second.ID)
		if hidden.Summary != nil {
			t.Fatalf("comparison summarized another Project's quotes: %+v", hidden)
		}
		for _, row := range hidden.Rows {
			if row.State != "unavailable" || row.Evidence != nil || row.TermsEvidence != nil || row.Calculation != nil {
				t.Fatalf("comparison leaked another Project's quote: %+v", row)
			}
		}
		importSource("quote-b", first.ID, "Supply quote B-203\n310.00 CAD for 12 units, excluding tax", 1, "replace-quote-b-quantity")
		termsChanged := compareQuotes(first.ID)
		changedOffer := termsChanged.Rows[1]
		if termsChanged.Summary != nil || termsChanged.Rows[0].Calculation == nil || termsChanged.Rows[2].Calculation == nil ||
			changedOffer.State != "recheck" || changedOffer.Calculation != nil ||
			changedOffer.Evidence == nil || changedOffer.Evidence.NeedsRecheck ||
			changedOffer.TermsEvidence == nil || !changedOffer.TermsEvidence.NeedsRecheck ||
			changedOffer.TermsEvidence.Excerpt != "310.00 CAD for 10 units, excluding tax" {
			t.Fatalf("a change to the quoted quantity did not withdraw the old comparison: %+v", changedOffer)
		}
		importSource("quote-b", first.ID, "Supply quote B-203\n330.00 CAD for 12 units, excluding tax", 2, "replace-quote-b-price")
		changed := compareQuotes(first.ID)
		if changed.Summary != nil || changed.Rows[0].Calculation == nil || changed.Rows[1].Calculation != nil ||
			changed.Rows[1].State != "recheck" || changed.Rows[1].Evidence == nil || changed.Rows[1].Evidence.Excerpt != "310.00" {
			t.Fatalf("changing a price did not isolate the affected offer: %+v", changed)
		}
		partCell := table.Rows[1].Cells[0]
		part := partCell.Text
		if len([]rune(part)) != 2 || part == "A1" {
			t.Fatalf("original part needs an equal-width correction: %q", part)
		}
		acceptedPrice := call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
			"project": first.ID, "id": "quote-price", "expectedRevision": 0,
			"statement": "The scanned quote has a USD 420.00 unit price.", "reason": "Price inspected on the original page",
			"citations": []map[string]any{{
				"documentId": "quote", "revision": 1, "page": 2, "firstLine": scanLine, "lastLine": scanLine,
				"firstColumn": price.FirstColumn, "lastColumn": price.LastColumn,
			}},
		}, "scanned-price-citation")
		if acceptedPrice.Failure != nil {
			t.Fatalf("cannot cite the original price cell: %+v", acceptedPrice)
		}
		lines := strings.Split(original.Text, "\n")
		line := scanLine - 1
		excerpt := lines[line]
		acceptQuote := func(materialRevision, expectedClaim int, statement, key string) {
			t.Helper()
			claim := call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
				"project": first.ID, "id": "quote-check", "expectedRevision": expectedClaim,
				"statement": statement, "reason": "Page checked against the original",
				"citations": []map[string]any{{
					"documentId": "quote", "revision": materialRevision, "page": 2, "firstLine": scanLine, "lastLine": scanLine,
					"firstColumn": partCell.FirstColumn, "lastColumn": partCell.LastColumn,
				}},
			}, key)
			if claim.Failure != nil {
				t.Fatal(claim.Failure)
			}
		}
		const note = "Buyer note: confirm delivery before ordering."
		const originalStatement = "The supplier quote requires a part number check."
		const originalLabel = "Read the originally inspected part number"
		const updatedLabel = "Read the corrected part number"
		sourceLink := func(revision int) string {
			t.Helper()
			target, err := json.Marshal(map[string]any{
				"material": "quote", "revision": revision, "page": 2, "firstLine": scanLine, "lastLine": scanLine,
				"firstColumn": partCell.FirstColumn, "lastColumn": partCell.LastColumn,
			})
			if err != nil {
				t.Fatal(err)
			}
			link := url.URL{Scheme: "flame", Host: "view", RawQuery: url.Values{
				"view": {"package:" + installed.ID + ":project-research"}, "target": {first.ID + "/" + string(target)},
			}.Encode()}
			return link.String()
		}
		originalLink, correctedLink := sourceLink(1), sourceLink(2)
		acceptQuote(1, 0, originalStatement, "quote-claim")
		var report struct {
			ID         string `json:"id"`
			DocumentID string `json:"documentId"`
		}
		content, err := json.Marshal(map[string]any{"title": "Supplier comparison", "blocks": []any{
			map[string]any{"type": "paragraph", "runs": []map[string]string{{"text": originalStatement}}},
			map[string]any{"type": "paragraph", "runs": []map[string]string{{"text": note}}},
			map[string]any{"type": "paragraph", "runs": []map[string]string{{"text": originalLabel, "url": originalLink}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		nativeCall(t, "create", map[string]any{
			"title": "Supplier comparison", "format": "docx", "project": first.ID, "contentJSON": string(content),
			"provenance": map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "", "reproduction": ""},
		}, "quote-report", &report)
		acceptReport := func(claimRevision, expectedWork int, key string) {
			t.Helper()
			receipt := call(testsupport.KnowledgebaseAcceptWorkV1Method, map[string]any{
				"project": first.ID, "id": "quote-report", "expectedRevision": expectedWork, "title": "Supplier comparison", "method": method,
				"claims":   []map[string]any{{"id": "quote-check", "revision": claimRevision}},
				"artifact": map[string]string{"installationId": deliverables.ID, "id": report.DocumentID, "revision": report.ID},
			}, key)
			if receipt.Failure != nil {
				t.Fatal(receipt.Failure)
			}
		}
		acceptReport(1, 0, "accept-quote-report")
		lines[line] = strings.Replace(excerpt, part, "A1", 1)
		corrected := strings.Join(lines, "\n")
		fixed := call(testsupport.KnowledgebaseCorrectPdfPageV1Method, map[string]any{
			"project": first.ID, "id": "quote", "expectedRevision": 1, "page": 2, "text": corrected,
		}, "quote-correction")
		if fixed.Failure != nil {
			t.Fatal(fixed.Failure)
		}
		if next := readPage(2, 2); next.Text != corrected || next.Document.Pdf == nil || next.Document.Pdf.Render != basis["render"] {
			t.Fatalf("correction did not retain its exact original: %+v", next)
		}
		if before := readPage(1, 2); before.Text != original.Text {
			t.Fatalf("correction rewrote the inspected material: %+v", before)
		}
		var state testsupport.KnowledgebaseReadClaimV1OutputWireClaimRead
		recheck := call(testsupport.KnowledgebaseReadClaimV1Method, map[string]any{"id": "quote-check", "project": first.ID}, "")
		if recheck.Failure != nil || json.Unmarshal([]byte(recheck.Output), &state) != nil || state.State != "recheck" ||
			len(state.Evidence) != 1 || state.Evidence[0].Excerpt != part {
			t.Fatalf("accepted claim did not retain its original excerpt with recheck: %+v", recheck)
		}
		if after := readTable(2); len(after.Rows) != 2 || after.Rows[1].Cells[0].Text != "A1" ||
			after.Rows[1].Cells[2].Text != "420.00" || readTable(1).Rows[1].Cells[0].Text != part {
			t.Fatalf("table correction changed the wrong revision or cell: %+v", after)
		}
		priceReply := call(testsupport.KnowledgebaseReadClaimV1Method, map[string]any{"id": "quote-price", "project": first.ID}, "")
		var priceState testsupport.KnowledgebaseReadClaimV1OutputWireClaimRead
		if priceReply.Failure != nil || json.Unmarshal([]byte(priceReply.Output), &priceState) != nil ||
			priceState.State != "current" || len(priceState.Evidence) != 1 || priceState.Evidence[0].Excerpt != "420.00" {
			t.Fatalf("a correction outside the cited span invalidated the price: %+v", priceReply)
		}
		var retained struct {
			Base64 string `json:"base64"`
		}
		nativeCall(t, "download", map[string]any{"assetId": basis["revision"], "offset": 0, "length": len(source)}, "", &retained)
		if retained.Base64 != base64.StdEncoding.EncodeToString(source) {
			t.Fatal("correcting the extraction modified the original PDF")
		}
		const updatedStatement = "The quote identifies A1 at 420.00."
		acceptQuote(2, 1, updatedStatement, "accept-corrected-quote")
		var inspection struct {
			InspectionJSON string `json:"inspectionJSON"`
		}
		nativeCall(t, "read", map[string]string{"id": report.DocumentID, "revision": report.ID}, "", &inspection)
		var blocks struct {
			Items []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(inspection.InspectionJSON), &blocks); err != nil || len(blocks.Items) != 3 || blocks.Items[0].Text != originalStatement {
			t.Fatalf("unexpected report blocks: %+v, %v", blocks, err)
		}
		change, err := json.Marshal(map[string]any{"operations": []map[string]string{
			{"type": "replaceText", "id": blocks.Items[0].ID, "expect": originalStatement, "text": updatedStatement},
			{"type": "appendParagraph", "text": updatedLabel, "url": correctedLink},
		}})
		if err != nil {
			t.Fatal(err)
		}
		priorReport := report.ID
		nativeCall(t, "edit", map[string]string{"id": report.DocumentID, "expectedRevision": priorReport, "operationsJSON": string(change)}, "update-quote-report", &report)
		acceptReport(2, 1, "accept-updated-quote-report")
		nativeCall(t, "read", map[string]string{"id": report.DocumentID, "revision": report.ID}, "", &inspection)
		if err := json.Unmarshal([]byte(inspection.InspectionJSON), &blocks); err != nil || report.ID == priorReport || len(blocks.Items) != 4 ||
			blocks.Items[0].Text != updatedStatement || blocks.Items[1].Text != note ||
			blocks.Items[2].Text != originalLabel || blocks.Items[3].Text != updatedLabel {
			t.Fatalf("updating the report lost the corrected statement or buyer note: %+v, %v", blocks, err)
		}
		assertReportLinks := func(revision, key string, expected ...string) {
			t.Helper()
			var exported struct {
				ID string `json:"id"`
			}
			nativeCall(t, "export", map[string]string{"id": report.DocumentID, "revision": revision, "kind": "native"}, key, &exported)
			var chunk struct {
				Base64 string `json:"base64"`
			}
			nativeCall(t, "download", map[string]any{"assetId": exported.ID, "offset": 0, "length": 196608}, "", &chunk)
			native, err := base64.StdEncoding.DecodeString(chunk.Base64)
			if err != nil {
				t.Fatal(err)
			}
			archive, err := zip.NewReader(bytes.NewReader(native), int64(len(native)))
			if err != nil {
				t.Fatal(err)
			}
			data, err := fs.ReadFile(archive, "word/_rels/document.xml.rels")
			if err != nil {
				t.Fatal(err)
			}
			var relations struct {
				Links []struct {
					ID     string `xml:"Id,attr"`
					Target string `xml:"Target,attr"`
					Mode   string `xml:"TargetMode,attr"`
				} `xml:"Relationship"`
			}
			if err := xml.Unmarshal(data, &relations); err != nil {
				t.Fatal(err)
			}
			body, err := fs.ReadFile(archive, "word/document.xml")
			if err != nil {
				t.Fatal(err)
			}
			var targets []string
			for _, link := range relations.Links {
				if link.Mode == "External" && strings.Contains(string(body), "<w:hyperlink") &&
					strings.Contains(string(body), "r:id=\""+link.ID+"\"") {
					targets = append(targets, link.Target)
				}
			}
			if !slices.Equal(targets, expected) {
				t.Fatalf("native revision %s links = %v, want %v", revision, targets, expected)
			}
		}
		assertReportLinks(priorReport, "export-original-quote-report", originalLink)
		assertReportLinks(report.ID, "export-corrected-quote-report", originalLink, correctedLink)
		var final testsupport.KnowledgebaseWorkView
		output := call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{"id": "quote-report", "project": first.ID}, "")
		if output.Failure != nil || json.Unmarshal([]byte(output.Output), &final) != nil || final.State != "current" ||
			final.Artifact == nil || final.Artifact.Revision != report.ID || len(final.Claims) != 1 || len(final.Claims[0].Evidence) != 1 ||
			final.Claims[0].Evidence[0].Excerpt != "A1" {
			t.Fatalf("the updated report lost its accepted evidence: %+v", output)
		}
		historical := call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{
			"id": "quote-report", "project": first.ID, "revision": 1,
		}, "")
		var archived testsupport.KnowledgebaseWorkView
		if historical.Failure != nil || json.Unmarshal([]byte(historical.Output), &archived) != nil ||
			archived.State != "recheck" || archived.Artifact == nil || archived.Artifact.Revision != priorReport ||
			len(archived.Claims) != 1 || len(archived.Claims[0].Evidence) != 1 || archived.Claims[0].Evidence[0].Excerpt != part {
			t.Fatalf("the exact prior review did not retain its report and evidence: %+v", historical)
		}
	})
}
