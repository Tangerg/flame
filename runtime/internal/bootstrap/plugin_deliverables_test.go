package bootstrap

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	json "encoding/json/v2"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type deliverablesFixture struct {
	runtime        *poMCPRuntime
	deliverablesID string
	request        func(string, any) protocol.CallPluginRequest
}

func installDeliverables(r *poMCPRuntime, withTools bool) deliverablesFixture {
	r.t.Helper()
	deliverables := r.installAndInspect(filepath.Join(firstPartyPackages, "deliverables"), "install-test-deliverables")
	if withTools {
		values := map[string]protocol.SecretEdit{}
		for name, key := range map[string]string{
			"office-executable":        "FLAME_DELIVERABLES_OFFICE",
			"pdfinfo-executable":       "FLAME_DELIVERABLES_PDFINFO",
			"pdftoppm-executable":      "FLAME_DELIVERABLES_PDFTOPPM",
			"pdftotext-executable":     "FLAME_DELIVERABLES_PDFTOTEXT",
			"tesseract-executable":     "FLAME_DELIVERABLES_TESSERACT",
			"tesseract-data-directory": "FLAME_DELIVERABLES_TESSDATA",
			"tool-installation-roots":  "FLAME_DELIVERABLES_TOOL_ROOTS",
		} {
			if value := os.Getenv(key); value != "" {
				values[name] = protocol.SecretEdit{Op: protocol.SecretSet, Value: &value}
			}
		}
		r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: deliverables.ID, Release: deliverables.Selected.Digest}, Version: r.installation(deliverables.ID).Version, Inputs: values}, "configure-render-tools")
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(deliverables.ID, true), "enable-test-deliverables")
	deliverables = r.pluginInstallation(deliverables.ID)
	return bindDeliverables(r, deliverables)
}

func bindDeliverables(r *poMCPRuntime, installed *installedFixture) deliverablesFixture {
	r.t.Helper()
	for _, contribution := range installed.Details.Contributions {
		if contribution.ID == "deliverables" {
			return deliverablesFixture{r, installed.ID, installedCapabilityRequests(r.t, installed, contribution.ID)}
		}
	}
	r.t.Fatal("deliverables capability is missing")
	return deliverablesFixture{}
}

func (d deliverablesFixture) invoke(method string, input any, key string) *protocol.PluginOutput {
	d.runtime.t.Helper()
	request := d.request("flame.deliverables/"+method+".v1", input)
	return d.runtime.must(delivery.PluginsCall, request, key).(*protocol.PluginOutput)
}

func (d deliverablesFixture) nativeCall(method string, input any, key string, out any) string {
	t := d.runtime.t
	t.Helper()
	reply := d.invoke(method, input, key)
	if out != nil {
		if err := json.Unmarshal(reply.Output, out); err != nil {
			t.Fatalf("%s output: %v", method, err)
		}
	}
	return string(reply.Output)
}

func (d deliverablesFixture) requireRefusal(method string, input any, key, code string) {
	d.runtime.t.Helper()
	if failure := d.runtime.pluginRefusal(d.request("flame.deliverables/"+method+".v1", input), key); failure.Code != code {
		d.runtime.t.Fatalf("%s: want %s, got %+v", key, code, failure)
	}
}

type nativeRevision struct {
	ID         string `json:"id"`
	DocumentID string `json:"documentId"`
	SHA256     string `json:"sha256"`
	Size       int    `json:"size"`
	Parent     string `json:"parent"`
}

func TestDeliverablesExportsTheSelectedOfficePreview(t *testing.T) {
	if os.Getenv("FLAME_DELIVERABLES_NATIVE_TESTS") != "1" {
		t.Skip("requires the configured Office and Poppler renderers")
	}
	r := poMCPOpen(t, testRuntimeConfig(t))
	d := installDeliverables(r, true)
	r.awaitBackend(d.deliverablesID, protocol.BackendRunning)
	var doc nativeRevision
	d.nativeCall("create", map[string]any{
		"title": "Shipping quote", "format": "docx",
		"contentJSON": `{"title":"Shipping quote","blocks":[{"type":"paragraph","runs":[{"text":"Delivery in three days"}]}]}`,
		"provenance":  map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "", "reproduction": ""},
	}, fixtureCommandKey("create-quote"), &doc)
	revision := map[string]string{"id": doc.DocumentID, "revision": doc.ID}
	render := func(key string) (string, string) {
		t.Helper()
		var preview struct {
			ID     string `json:"id"`
			Assets []struct {
				ID   string `json:"id"`
				MIME string `json:"mime"`
			} `json:"assets"`
		}
		d.nativeCall("render", revision, fixtureCommandKey(key), &preview)
		for _, asset := range preview.Assets {
			if asset.MIME == "application/pdf" {
				return preview.ID, asset.ID
			}
		}
		t.Fatal("Office preview has no PDF")
		return "", ""
	}
	earlier, earlierPDF := render("first-preview")
	_, latestPDF := render("second-preview")
	if earlierPDF == latestPDF {
		t.Fatal("need distinct previews to verify export selection")
	}
	var exported struct {
		ID string `json:"id"`
	}
	input := maps.Clone(revision)
	input["kind"] = "pdf"
	d.nativeCall("export", input, fixtureCommandKey("latest-pdf"), &exported)
	if exported.ID != latestPDF {
		t.Fatalf("default PDF = %s, want latest %s", exported.ID, latestPDF)
	}
	input["renderId"] = earlier
	d.nativeCall("export", input, fixtureCommandKey("selected-pdf"), &exported)
	if exported.ID != earlierPDF {
		t.Fatalf("selected PDF = %s, want earlier %s", exported.ID, earlierPDF)
	}
	input["renderId"] = doc.ID
	d.requireRefusal("export", input, fixtureCommandKey("missing-preview"), "render_not_found")
	input["kind"] = "bundle"
	d.requireRefusal("export", input, fixtureCommandKey("missing-bundle-preview"), "render_not_found")
}

func TestDeliverablesInstalledNativeRevisionsAndReceiptsSurviveRuntimeRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	d := bindDeliverables(r, poMCPActivate(r, filepath.Join(firstPartyPackages, "deliverables")))
	r.awaitBackend(d.deliverablesID, protocol.BackendRunning)
	content := `{"title":"Runtime deliverable","blocks":[{"type":"paragraph","runs":[{"text":"Retained original content"}]}]}`
	input := map[string]any{"title": "Runtime deliverable", "format": "docx", "contentJSON": content, "provenance": map[string]any{"sources": []any{}, "assumptions": []any{}, "units": "", "reproduction": "Isolated public Runtime fixture"}}
	var first nativeRevision
	created := d.nativeCall("create", input, fixtureCommandKey("original-deliverable"), &first)
	uneven := maps.Clone(input)
	uneven["contentJSON"] = `{"title":"Uneven table","blocks":[{"type":"table","headers":["Name","Value"],"rows":[["only a name"]]}]}`
	d.requireRefusal("create", uneven, fixtureCommandKey("uneven-table"), "invalid_native")
	var opened struct {
		InspectionJSON string `json:"inspectionJSON"`
	}
	d.nativeCall("read", map[string]string{"id": first.DocumentID}, "", &opened)
	var inspection struct {
		Items []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(opened.InspectionJSON), &inspection); err != nil || len(inspection.Items) != 1 {
		t.Fatalf("native inspection was not retained: %s: %v", opened.InspectionJSON, err)
	}
	operations := generatedJSON(t, map[string]any{"operations": []any{map[string]any{"type": "replaceText", "id": inspection.Items[0].ID, "expect": inspection.Items[0].Text, "text": "Revised native content"}}}).String()
	d.checkComments(first)

	suggest := func(edits, key string) string {
		t.Helper()
		var offer struct {
			ID string `json:"id"`
		}
		d.nativeCall("suggest", map[string]any{
			"id": first.DocumentID, "revision": first.ID, "note": "Edit this paragraph", "operationsJSON": edits,
		}, key, &offer)
		return offer.ID
	}
	// A valid edit can fill the entire input limit before receipt metadata.
	fullID := suggest(operations+strings.Repeat(" ", (2<<20)-len(operations)), fixtureCommandKey("full-suggestion"))
	dismiss := map[string]any{"id": first.DocumentID, "suggestion": fullID, "outcome": "dismissed", "chosen": []int{}}
	d.nativeCall("settle", dismiss, fixtureCommandKey("dismiss-full"), nil)
	proposal := suggest(operations, fixtureCommandKey("paragraph-suggestion"))
	change := map[string]any{"id": first.DocumentID, "suggestion": proposal, "outcome": "adopted", "chosen": []int{1}}
	d.requireRefusal("settle", change, fixtureCommandKey("nonexistent-edit"), "invalid_suggestion")
	change["chosen"] = []int{0}
	var decision struct {
		Chosen []int `json:"chosen"`
	}
	d.nativeCall("settle", change, fixtureCommandKey("into-draft"), &decision)
	if len(decision.Chosen) != 1 || decision.Chosen[0] != 0 {
		t.Fatalf("selected operations missing from receipt: %+v", decision)
	}
	type suggestion struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		Publication *struct {
			Revision string `json:"revision"`
			Choices  []int  `json:"choices"`
		} `json:"publication"`
	}
	// A full-size suggestion needs its own page even with room for two entries.
	readSuggestion := func(before, id, status string) (suggestion, string) {
		t.Helper()
		query := map[string]any{"id": first.DocumentID, "limit": 2}
		if before != "" {
			query["before"] = before
		}
		var page struct {
			Entries []suggestion `json:"entries"`
			Next    string       `json:"next"`
		}
		d.nativeCall("suggestions", query, "", &page)
		if len(page.Entries) != 1 || page.Entries[0].ID != id || page.Entries[0].Status != status {
			t.Fatalf("expected %s suggestion %s, got %+v", status, id, page)
		}
		return page.Entries[0], page.Next
	}
	draft, cursor := readSuggestion("", proposal, "adopted")
	if draft.Publication != nil || cursor == "" {
		t.Fatalf("expected an unpublished draft and a continuation: %+v, %q", draft, cursor)
	}
	if _, more := readSuggestion(cursor, fullID, "dismissed"); more != "" {
		t.Fatal("unexpected records after both decisions")
	}

	editInput := map[string]any{"id": first.DocumentID, "expectedRevision": first.ID, "operationsJSON": strings.Replace(operations, "Revised native content", "Different native content", 1),
		"adopted": []map[string]any{{"suggestion": proposal, "position": 0, "choice": 0}}}
	d.requireRefusal("edit", editInput, fixtureCommandKey("misattributed-edit"), "invalid_suggestion")
	editInput["operationsJSON"] = operations
	var second nativeRevision
	edited := d.nativeCall("edit", editInput, fixtureCommandKey("original-edit"), &second)
	if second.Parent != first.ID || second.SHA256 == first.SHA256 {
		t.Fatalf("native revision transition failed: %+v", second)
	}
	d.requireRefusal("edit", editInput, fixtureCommandKey("stale-edit"), "revision_conflict")
	var transfer struct {
		Base64 string `json:"base64"`
		Done   bool   `json:"done"`
	}
	d.nativeCall("download", map[string]any{"assetId": second.ID, "offset": 0}, "", &transfer)
	bytes, err := base64.StdEncoding.DecodeString(transfer.Base64)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(bytes)
	if !transfer.Done || len(bytes) != second.Size || hex.EncodeToString(hash[:]) != second.SHA256 {
		t.Fatal("download did not preserve the exact native revision")
	}
	d.runtime = reopenPluginRuntime(t, r, &cfg)
	d.runtime.awaitBackend(d.deliverablesID, protocol.BackendRunning)
	if d.nativeCall("create", input, fixtureCommandKey("original-deliverable"), nil) != created {
		t.Fatal("original creation receipt changed")
	}
	if d.nativeCall("edit", editInput, fixtureCommandKey("original-edit"), nil) != edited {
		t.Fatal("original edit receipt changed")
	}
	d.requireRefusal("create", uneven, fixtureCommandKey("uneven-table"), "invalid_native")
	published, cursor := readSuggestion("", proposal, "adopted")
	if saved := published.Publication; cursor == "" || saved == nil || saved.Revision != second.ID || len(saved.Choices) != 1 || saved.Choices[0] != 0 {
		t.Fatalf("missing saved choice after replay: %+v", saved)
	}
	if _, more := readSuggestion(cursor, fullID, "dismissed"); more != "" {
		t.Fatal("unexpected records after replay")
	}
	for revision, text := range map[string]string{"": "Revised native content", first.ID: "Retained original content"} {
		opened.InspectionJSON = ""
		query := map[string]string{"id": first.DocumentID}
		if revision != "" {
			query["revision"] = revision
		}
		d.nativeCall("read", query, "", &opened)
		if !strings.Contains(opened.InspectionJSON, text) {
			t.Fatalf("revision %q lost %q", revision, text)
		}
	}
	d.nativeCall("remove", map[string]any{"id": first.DocumentID, "expectedRevision": second.ID}, fixtureCommandKey("remove-deliverable"), nil)
	if d.nativeCall("create", input, fixtureCommandKey("original-deliverable"), nil) != created {
		t.Fatal("deletion changed the original receipt")
	}
	var remaining struct {
		Entries []struct{} `json:"entries"`
	}
	d.nativeCall("list", map[string]int{"limit": 1}, "", &remaining)
	if remaining.Entries == nil || len(remaining.Entries) != 0 {
		t.Fatalf("receipt replay recreated removed native content: %+v", remaining)
	}
	d.checkWorkbookTransfer(input["provenance"])
}

func (d deliverablesFixture) checkComments(first nativeRevision) {
	t := d.runtime.t
	type thread struct {
		ID       string `json:"id"`
		Version  int    `json:"version"`
		Status   string `json:"status"`
		Messages []struct {
			Body string `json:"body"`
		} `json:"messages"`
	}
	command := func(method string, in map[string]any, key string) thread {
		t.Helper()
		var value thread
		d.nativeCall(method, in, key, &value)
		return value
	}
	comment := map[string]any{"id": first.DocumentID, "revision": first.ID, "body": "Explain this paragraph"}
	old := command("comment", comment, fixtureCommandKey("first-comment"))
	decision := func(on thread) map[string]any {
		return map[string]any{"id": first.DocumentID, "thread": on.ID, "expectedVersion": on.Version}
	}
	newer := command("comment", comment, fixtureCommandKey("newer-comment"))
	command("resolve", decision(newer), fixtureCommandKey("resolve-newer"))
	page := func(filter, before, id string) (thread, string) {
		t.Helper()
		query := map[string]any{"id": first.DocumentID, "limit": 1}
		if before != "" {
			query["before"] = before
		}
		if filter != "" {
			query["status"] = filter
		}
		var result struct {
			Entries []thread `json:"entries"`
			Next    string   `json:"next"`
		}
		d.nativeCall("threads", query, "", &result)
		if len(result.Entries) != 1 || result.Entries[0].ID != id {
			t.Fatalf("expected thread %q, got %+v", id, result)
		}
		return result.Entries[0], result.Next
	}
	_, cursor := page("", "", newer.ID)
	if cursor == "" {
		t.Fatal("missing next page of comments")
	}
	if _, more := page("", cursor, old.ID); more != "" {
		t.Fatal("unexpected trailing comments")
	}
	if _, more := page("open", "", old.ID); more != "" {
		t.Fatal("resolved thread counted as open")
	}
	reply := func(body string) thread {
		return command("reply", map[string]any{"id": first.DocumentID, "thread": old.ID, "body": body}, fixtureCommandKey(body))
	}
	reply("first-reply")
	current := reply("second-reply")
	d.requireRefusal("resolve", decision(old), fixtureCommandKey("obsolete-decision"), "thread_conflict")
	closed := command("resolve", decision(current), fixtureCommandKey("confirmed-close"))
	reopened := command("reopen", decision(closed), fixtureCommandKey("reopen-thread"))
	if result := command("resolve", decision(current), fixtureCommandKey("confirmed-close")); result.Version != closed.Version || result.Status != "resolved" {
		t.Fatalf("lost original close receipt: %+v", result)
	}
	if result, _ := page("open", "", old.ID); result.Version != reopened.Version || len(result.Messages) != 3 || result.Messages[1].Body != "first-reply" || result.Messages[2].Body != "second-reply" {
		t.Fatalf("replay changed the thread: %+v", result)
	}
}

func (d deliverablesFixture) checkWorkbookTransfer(provenance any) {
	t := d.runtime.t
	create := func(title string) nativeRevision {
		t.Helper()
		var revision nativeRevision
		d.nativeCall("create", map[string]any{
			"title": title, "format": "xlsx", "provenance": provenance,
			"contentJSON": `{"title":"Workbook","sheets":[{"name":"Data","cells":[{"address":"A1","value":{"type":"number","value":42}}]}]}`,
		}, fixtureCommandKey("workbook-"+title), &revision)
		return revision
	}
	source, target := create("Source"), create("Target")
	type cell struct {
		Ref    string `json:"ref"`
		Expect string `json:"expect"`
		Shown  struct {
			Value int `json:"value"`
		} `json:"shown"`
	}
	type worksheet struct {
		ID    string `json:"id"`
		Cells []cell `json:"cells"`
	}
	sheet := func(revision nativeRevision) worksheet {
		t.Helper()
		var data struct {
			LayoutJSON string `json:"layoutJSON"`
		}
		var layout struct {
			Sheets []worksheet `json:"sheets"`
		}
		d.nativeCall("sheets", map[string]string{"id": revision.DocumentID, "revision": revision.ID}, "", &data)
		if err := json.Unmarshal([]byte(data.LayoutJSON), &layout); err != nil || len(layout.Sheets) != 1 {
			t.Fatalf("read workbook layout: %+v, %v", layout, err)
		}
		return layout.Sheets[0]
	}
	value := func(page worksheet, address string, expected int) string {
		t.Helper()
		for _, c := range page.Cells {
			if c.Ref == address && c.Shown.Value == expected && c.Expect != "" {
				return c.Expect
			}
		}
		t.Fatalf("expected %s to hold %d, got %+v", address, expected, page.Cells)
		return ""
	}
	from, to := sheet(source), sheet(target)
	pair := map[string]string{"from": from.ID + "!A1", "to": to.ID + "!B1", "expect": ""}
	update := map[string]any{
		"id": target.DocumentID, "expectedRevision": target.ID,
		"source": map[string]string{"id": source.DocumentID, "revision": source.ID},
		"cells":  []map[string]string{pair},
	}
	var revision nativeRevision
	d.nativeCall("update-cells", update, fixtureCommandKey("first-transfer"), &revision)
	if revision.Parent != target.ID {
		t.Fatalf("transfer changed lineage: %+v", revision)
	}
	var recorded struct {
		Processing string `json:"processingJSON"`
	}
	var evidence struct {
		Workbook struct {
			ID       string `json:"id"`
			Revision string `json:"revision"`
			SHA256   string `json:"sha256"`
		} `json:"sourceWorkbook"`
		Cells []map[string]string `json:"cells"`
	}
	d.nativeCall("read", map[string]string{"id": target.DocumentID}, "", &recorded)
	if json.Unmarshal([]byte(recorded.Processing), &evidence) != nil || evidence.Workbook.ID != source.DocumentID ||
		evidence.Workbook.Revision != source.ID || evidence.Workbook.SHA256 != source.SHA256 || len(evidence.Cells) != 1 ||
		evidence.Cells[0]["from"] != pair["from"] || evidence.Cells[0]["to"] != pair["to"] {
		t.Fatalf("workbook source missing: %+v", recorded)
	}
	d.requireRefusal("update-cells", update, fixtureCommandKey("outdated-target"), "revision_conflict")
	operations := generatedJSON(t, map[string]any{"operations": []any{map[string]any{
		"type": "setCell", "id": pair["from"], "expect": value(from, "A1", 42),
		"value": map[string]any{"type": "number", "value": 73},
	}}})
	var changed nativeRevision
	d.nativeCall("edit", map[string]any{"id": source.DocumentID, "expectedRevision": source.ID, "operationsJSON": operations.String()}, fixtureCommandKey("change-source"), &changed)
	if changed.Parent != source.ID {
		t.Fatalf("edit changed source lineage: %+v", changed)
	}
	update["expectedRevision"] = revision.ID
	evidence.Cells[0]["expect"] = value(sheet(revision), "B1", 42)
	update["cells"] = evidence.Cells
	d.requireRefusal("update-cells", update, fixtureCommandKey("outdated-source"), "revision_conflict")
	update["source"] = map[string]string{"id": evidence.Workbook.ID, "revision": changed.ID}
	var refreshed nativeRevision
	d.nativeCall("update-cells", update, fixtureCommandKey("reuse-transfer"), &refreshed)
	if refreshed.Parent != revision.ID {
		t.Fatalf("refresh changed lineage: %+v", refreshed)
	}
	value(sheet(refreshed), "B1", 73)
	value(sheet(revision), "B1", 42)
}
