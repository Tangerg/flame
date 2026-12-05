package bootstrap

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	json "encoding/json/v2"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestSalesAnalysisPublishesTheSameReviewedResultInNativeFiles(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	analysis := poMCPActivate(r, filepath.Join(firstPartyPackages, "analysis"))
	deliverables := r.installAndInspect(filepath.Join(firstPartyPackages, "deliverables"), "install-sales-deliverables")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: deliverables.ID, Enabled: true}, "enable-sales-deliverables")
	waitCallContributorState(t, r, deliverables.ID, protocol.MCPServerConnected)
	deliverables = r.pluginInstallation(deliverables.ID)
	project := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Monthly sales"}, "sales-project").(*protocol.Project)
	other := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Separate project"}, "sales-other").(*protocol.Project)
	route := func(installed *protocol.PluginInstallation, contribution, feature string) func(string, any, string) *protocol.CallPluginResponse {
		t.Helper()
		entry := slices.IndexFunc(installed.Selected.Contributions, func(entry protocol.PluginContribution) bool {
			return entry.ID == contribution
		})
		if entry < 0 {
			t.Fatalf("missing contribution %s", contribution)
		}
		capability, err := plugincontract.ParseCapability([]byte(installed.Selected.Contributions[entry].Contract))
		if err != nil {
			t.Fatal(err)
		}
		return func(method string, input any, key string) *protocol.CallPluginResponse {
			t.Helper()
			payload, err := framevalue.EncodeJSON(input)
			if err != nil {
				t.Fatal(err)
			}
			return r.must(delivery.PluginsCall, protocol.CallPluginRequest{
				Route: protocol.PluginCallRoute{
					InstallationID: installed.ID, Digest: installed.Selected.Digest, Contribution: contribution,
					Contract: capability.Identity().String(), Method: "flame." + feature + "/" + method + ".v1",
					Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
				}, Input: payload.String(),
			}, key).(*protocol.CallPluginResponse)
		}
	}
	sales := route(analysis, "sales-analysis", "analysis")
	office := route(deliverables, "deliverables", "deliverables")
	read := func(reply *protocol.CallPluginResponse, output any) {
		t.Helper()
		if reply.Failure != nil {
			t.Fatalf("operation failed: %+v", reply.Failure)
		}
		if err := json.Unmarshal([]byte(reply.Output), output); err != nil {
			t.Fatalf("decode operation result: %v", err)
		}
	}
	refuse := func(reply *protocol.CallPluginResponse, code string) {
		t.Helper()
		if reply.Failure == nil || reply.Failure.Code != code {
			t.Fatalf("expected %s, got %+v", code, reply)
		}
	}
	refuse(sales("list-sales", map[string]string{"project": project.Name}, ""), "invalid_project")
	refuse(sales("list-sales-results", map[string]string{"project": project.Name, "datasetId": "sales"}, ""), "invalid_project")
	refuse(sales("read-sales", map[string]any{"project": project.Name, "datasetId": "sales", "revision": 1}, ""), "invalid_project")
	refuse(sales("read-sales-result", map[string]string{"project": project.Name, "resultId": "missing"}, ""), "invalid_project")
	invalidRun := func() *protocol.CallPluginResponse {
		return sales("run-sales", map[string]any{
			"project": project.Name, "datasetId": "sales", "revision": 1,
			"parameters": map[string]int{"costBasisPoints": 10000},
		}, "invalid-sales-project")
	}
	refuse(invalidRun(), "invalid_project")
	refuse(invalidRun(), "invalid_project")
	const original = "\ufeffdate,revenue_usd,refund_usd,cost_usd\r\n2026-01-05,100.10,0.00,40.01\r\n2026-01-06,50.00,5.00,22.22\r\n2026-02-05,210.00,10.00,120.24\r\n2026-02-09,,0.00,40.00\r\n"
	const extended = original + "2026-03-05,80.00,0.00,35.00\n"
	ingest := func(source string, expected int, key string) *protocol.CallPluginResponse {
		return sales("import-sales", map[string]any{
			"project": project.ID, "datasetId": "sales", "expectedRevision": expected, "filename": "sales.csv", "csv": source,
		}, key)
	}
	imported := ingest(original, 0, "original-csv")
	var header struct {
		Revision int    `json:"revision"`
		SHA256   string `json:"sha256"`
		Rows     int    `json:"rows"`
		Issues   []struct {
			Line int `json:"line"`
		} `json:"issues"`
	}
	read(imported, &header)
	if header.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(original))) {
		t.Fatalf("the imported revision changed the original CSV digest: %s", header.SHA256)
	}
	if header.Revision != 1 || header.Rows != 3 || len(header.Issues) != 1 || header.Issues[0].Line != 5 {
		t.Fatalf("missing revenue was treated as zero or lost: %+v", header)
	}
	if retry := ingest(original, 0, "original-csv"); retry.Failure != nil || retry.Output != imported.Output {
		t.Fatalf("retry changed the input revision: %+v", retry)
	}
	type totals struct {
		Revenue        int64 `json:"revenue"`
		ScenarioCost   int64 `json:"scenarioCost"`
		ScenarioMargin int64 `json:"scenarioMargin"`
	}
	type result struct {
		ID     string `json:"id"`
		Totals totals `json:"totals"`
		Months []struct {
			Month string `json:"month"`
		} `json:"months"`
		Definition struct {
			SQL    string `json:"sql"`
			Engine string `json:"engine"`
		} `json:"definition"`
	}
	run := func(revision, basis int, key string) result {
		t.Helper()
		receipt := sales("run-sales", map[string]any{
			"project": project.ID, "datasetId": "sales", "revision": revision,
			"parameters": map[string]int{"costBasisPoints": basis},
		}, key)
		var calculated result
		read(receipt, &calculated)
		return calculated
	}
	baseline := run(1, 10000, "baseline")
	if baseline.Totals != (totals{36010, 18247, 16263}) || len(baseline.Months) != 2 ||
		baseline.Months[0].Month != "2026-01" || baseline.Months[1].Month != "2026-02" ||
		!strings.HasPrefix(baseline.Definition.Engine, "SQLite ") || !strings.Contains(baseline.Definition.SQL, "GROUP BY month") {
		t.Fatalf("unexpected original SQL result: %+v", baseline)
	}
	historical := func(old result) {
		t.Helper()
		var view struct {
			Current bool   `json:"current"`
			Result  result `json:"result"`
		}
		read(sales("read-sales-result", map[string]string{"project": project.ID, "resultId": old.ID}, ""), &view)
		if view.Current || view.Result.ID != old.ID || view.Result.Totals != old.Totals {
			t.Fatalf("historical result lost its identity or stayed current: %+v", view)
		}
	}
	refuse(sales("read-sales-result", map[string]string{"project": other.ID, "resultId": baseline.ID}, ""), "not_found")

	type publication struct {
		ID         string `json:"id"`
		DocumentID string `json:"documentId"`
		Parent     string `json:"parent"`
		Provenance struct {
			Sources []struct {
				URI string `json:"uri"`
			} `json:"sources"`
		} `json:"provenance"`
	}
	publish := func(format, resultID, key string, previous *publication) *protocol.CallPluginResponse {
		source := map[string]string{"installationId": analysis.ID, "project": project.ID, "resultId": resultID}
		input := map[string]any{"source": source, "format": format}
		if previous == nil {
			input["title"] = "Sales outlook"
		} else {
			input["update"] = map[string]string{"id": previous.DocumentID, "expectedRevision": previous.ID}
		}
		return office("publish-sales-analysis", input, key)
	}
	nativePart := func(revision publication, part string) string {
		t.Helper()
		var data struct {
			Base64 string `json:"base64"`
		}
		read(office("download", map[string]any{"assetId": revision.ID, "offset": 0, "length": 192 * 1024}, ""), &data)
		file, err := base64.StdEncoding.DecodeString(data.Base64)
		if err != nil {
			t.Fatal(err)
		}
		container, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
		if err != nil {
			t.Fatal(err)
		}
		entry, err := container.Open(part)
		if err != nil {
			t.Fatal(err)
		}
		defer entry.Close()
		xml, err := io.ReadAll(entry)
		if err != nil {
			t.Fatal(err)
		}
		return string(xml)
	}
	var report, workbook publication
	read(publish("docx", baseline.ID, "baseline-report", nil), &report)
	read(publish("xlsx", baseline.ID, "baseline-workbook", nil), &workbook)
	if !strings.Contains(nativePart(report, "word/document.xml"), "162.63") ||
		!strings.Contains(nativePart(workbook, "xl/worksheets/sheet1.xml"), "162.63") {
		t.Fatal("native report and workbook diverged from the retained calculation")
	}
	var authoredWorkbook publication
	read(office("edit", map[string]string{
		"id": workbook.DocumentID, "expectedRevision": workbook.ID,
		"operationsJSON": `{"operations":[{"type":"setCell","id":"xl/worksheets/sheet1.xml!P14","expect":"","value":{"type":"string","value":"Buyer workbook note"}},{"type":"setCell","id":"xl/worksheets/sheet1.xml!P15","expect":"","value":{"type":"formula","value":"=SUM(G2:G4)"}}]}`,
	}, "edit-workbook-outside-sales"), &authoredWorkbook)
	scenario := run(1, 12500, "cost-scenario")
	if scenario.ID == baseline.ID || scenario.Totals != (totals{36010, 22809, 11701}) {
		t.Fatalf("scenario rounding or execution identity changed: %+v", scenario)
	}
	historical(baseline)
	refuse(publish("docx", baseline.ID, "historical-report", &report), "stale_analysis")
	read(ingest(extended, 1, "new-month"), &header)
	historical(scenario)
	var retained struct {
		CSV string `json:"csv"`
	}
	read(sales("read-sales", map[string]any{"project": project.ID, "datasetId": "sales", "revision": 1}, ""), &retained)
	if retained.CSV != original || header.Revision != 2 {
		t.Fatalf("a new input rewrote its earlier source: %+v", header)
	}
	current := run(2, 12500, "updated-scenario")
	if current.Totals != (totals{44010, 27184, 15326}) || len(current.Months) != 3 {
		t.Fatalf("the new month was not included: %+v", current)
	}
	var updated, updatedReport publication
	workbookCommand := publish("xlsx", current.ID, "updated-workbook", &authoredWorkbook)
	read(workbookCommand, &updated)
	if reply := publish("xlsx", current.ID, "updated-workbook", &authoredWorkbook); reply.Failure != nil || reply.Output != workbookCommand.Output {
		t.Fatalf("workbook retry did not return the original publication: %+v", reply)
	}
	read(publish("docx", current.ID, "updated-report", &report), &updatedReport)
	worksheet := nativePart(updated, "xl/worksheets/sheet1.xml")
	if updated.DocumentID != workbook.DocumentID || updated.Parent != authoredWorkbook.ID ||
		updatedReport.DocumentID != report.DocumentID || updatedReport.Parent != report.ID ||
		len(updated.Provenance.Sources) != 1 || !strings.HasSuffix(updated.Provenance.Sources[0].URI, "/"+current.ID) ||
		!strings.Contains(worksheet, "153.26") || !strings.Contains(worksheet, "Buyer workbook note") || !strings.Contains(worksheet, ">SUM(G2:G4)<") ||
		!strings.Contains(nativePart(updated, "xl/charts/chart1.xml"), "G$4") ||
		!strings.Contains(nativePart(updatedReport, "word/document.xml"), "153.26") {
		t.Fatalf("native update lost the original file, chart or result link: %+v, %+v", updated, updatedReport)
	}
	refuse(publish("xlsx", current.ID, "stale-native-update", &workbook), "revision_conflict")
	var blockedWorkbook publication
	read(office("edit", map[string]string{
		"id": updated.DocumentID, "expectedRevision": updated.ID,
		"operationsJSON": `{"operations":[{"type":"setCell","id":"xl/worksheets/sheet1.xml!G6","expect":"","value":{"type":"string","value":"Keep author content"}}]}`,
	}, "edit-next-managed-workbook-cell"), &blockedWorkbook)
	var manuallyEdited publication
	read(office("edit", map[string]string{
		"id": updatedReport.DocumentID, "expectedRevision": updatedReport.ID,
		"operationsJSON": `{"operations":[{"type":"appendParagraph","text":"Buyer review note"}]}`,
	}, "manual-edit"), &manuallyEdited)
	read(ingest(extended+"2026-04-05,50.00,0.00,25.00\n", 2, "april-sales"), &header)
	april := run(3, 12500, "april-scenario")
	if april.Totals != (totals{49010, 30309, 17201}) || len(april.Months) != 4 {
		t.Fatalf("the new month did not reach the calculation: %+v", april)
	}
	refuse(publish("xlsx", april.ID, "protect-workbook-overlap", &blockedWorkbook), "publication_changed")
	if !strings.Contains(nativePart(blockedWorkbook, "xl/worksheets/sheet1.xml"), "Keep author content") {
		t.Fatal("the conflicting workbook revision lost the author's content")
	}
	var nextReport publication
	aprilCommand := publish("docx", april.ID, "update-reviewed-report", &manuallyEdited)
	read(aprilCommand, &nextReport)
	if retry := publish("docx", april.ID, "update-reviewed-report", &manuallyEdited); retry.Failure != nil || retry.Output != aprilCommand.Output {
		t.Fatalf("retry did not recover the original update: %+v", retry)
	}
	native := nativePart(nextReport, "word/document.xml")
	if nextReport.DocumentID != report.DocumentID || nextReport.Parent != manuallyEdited.ID ||
		!strings.Contains(native, "172.01") || !strings.Contains(native, "Buyer review note") ||
		!strings.HasSuffix(nextReport.Provenance.Sources[0].URI, "/"+april.ID) {
		t.Fatalf("updating the report lost the author note or exact new result: %+v", nextReport)
	}
	var inspection struct {
		InspectionJSON string `json:"inspectionJSON"`
	}
	read(office("read", map[string]string{"id": nextReport.DocumentID, "revision": nextReport.ID}, ""), &inspection)
	var runs struct {
		Items []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(inspection.InspectionJSON), &runs); err != nil {
		t.Fatal(err)
	}
	managed := slices.IndexFunc(runs.Items, func(row struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}) bool {
		return row.Text == "$172.01"
	})
	if managed < 0 {
		t.Fatal("the generated margin was not available as an editable Word run")
	}
	changes, err := json.Marshal(map[string]any{"operations": []map[string]string{{
		"type": "replaceText", "id": runs.Items[managed].ID, "expect": "$172.01", "text": "$171.00",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var conflicting publication
	read(office("edit", map[string]string{
		"id": nextReport.DocumentID, "expectedRevision": nextReport.ID, "operationsJSON": string(changes),
	}, "edit-calculated-margin"), &conflicting)
	refuse(publish("docx", april.ID, "protect-edited-margin", &conflicting), "publication_changed")
	if !strings.Contains(nativePart(conflicting, "word/document.xml"), "171.00") {
		t.Fatal("a conflicting update overwrote the author's generated-field edit")
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: analysis.ID, Enabled: false}, "stop-analysis")
	waitCallContributorState(t, r, analysis.ID, protocol.MCPServerDisabled)
	r.must(delivery.MCPServersReconnect, protocol.MCPServerRequest{
		Server: protocol.MCPServerID{
			Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: deliverables.ID},
			Name:   "deliverables",
		},
	}, "reconnect-deliverables-without-analysis")
	waitCallContributorState(t, r, deliverables.ID, protocol.MCPServerConnected)
	if !strings.Contains(nativePart(updatedReport, "word/document.xml"), "153.26") {
		t.Fatal("the accepted report was unavailable while Analysis was offline")
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: analysis.ID, Enabled: true}, "reopen-analysis")
	waitCallContributorState(t, r, analysis.ID, protocol.MCPServerConnected)
	repeated := run(1, 12500, "reproduce-historical-scenario")
	if repeated.ID == scenario.ID || repeated.Totals != scenario.Totals || repeated.Definition != scenario.Definition {
		t.Fatalf("the reopened plugin did not reproduce the stored scenario: %+v", repeated)
	}
	historical(repeated)
	var retainedCurrent struct {
		Current bool   `json:"current"`
		Result  result `json:"result"`
	}
	read(sales("read-sales-result", map[string]string{"project": project.ID, "resultId": april.ID}, ""), &retainedCurrent)
	if !retainedCurrent.Current || retainedCurrent.Result.Totals != april.Totals {
		t.Fatalf("reproducing an old result changed the current analysis: %+v", retainedCurrent)
	}
}
