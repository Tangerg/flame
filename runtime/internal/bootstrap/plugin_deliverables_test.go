package bootstrap

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestDeliverablesInstalledNativeRevisionsAndReceiptsSurviveRuntimeRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "deliverables")
	installed := poMCPActivate(r, source)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	encoded, err := os.ReadFile(filepath.Join(source, "io.github.tangerg.flame/contracts/capability.generated.json"))
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.ParseCapability(encoded)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method string, input any, key string) *protocol.CallPluginResponse {
		t.Helper()
		value, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		return r.must(delivery.PluginsCall, protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID,
				Digest:         installed.Selected.Digest,
				Contribution:   "deliverables",
				Contract:       contract.Identity().String(),
				Method:         "flame.deliverables/" + method + ".v1",
				Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: value.String(),
		}, key).(*protocol.CallPluginResponse)
	}
	type nativeRevision struct {
		ID         string `json:"id"`
		DocumentID string `json:"documentId"`
		SHA256     string `json:"sha256"`
		Size       int    `json:"size"`
		Parent     string `json:"parent"`
	}
	content := `{"title":"Runtime deliverable","blocks":[{"type":"paragraph","runs":[{"text":"Retained original content"}]}]}`
	input := map[string]any{"title": "Runtime deliverable", "format": "docx", "contentJSON": content, "provenance": map[string]any{"sources": []any{}, "assumptions": []any{}, "units": "", "reproduction": "Isolated public Runtime fixture"}}
	created := call("create", input, "original-deliverable")
	if created.Failure != nil {
		t.Fatal(created.Failure)
	}
	var first nativeRevision
	if err := json.Unmarshal([]byte(created.Output), &first); err != nil || first.ID == "" || first.DocumentID == "" {
		t.Fatalf("invalid native revision: %s: %v", created.Output, err)
	}
	read := call("read", map[string]any{"id": first.DocumentID}, "")
	var opened struct {
		InspectionJSON string `json:"inspectionJSON"`
	}
	if read.Failure != nil || json.Unmarshal([]byte(read.Output), &opened) != nil {
		t.Fatalf("inspection failed: %+v", read)
	}
	var inspection struct {
		Items []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(opened.InspectionJSON), &inspection); err != nil || len(inspection.Items) != 1 {
		t.Fatalf("native inspection was not retained: %s: %v", opened.InspectionJSON, err)
	}
	operations, err := framevalue.EncodeJSON(map[string]any{"operations": []any{map[string]any{"type": "replaceText", "id": inspection.Items[0].ID, "expect": inspection.Items[0].Text, "text": "Revised native content"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("comments survive paging, stale decisions and receipt replay", func(t *testing.T) {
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
			result := call(method, in, key)
			var value thread
			if result.Failure != nil || json.Unmarshal([]byte(result.Output), &value) != nil || value.ID == "" {
				t.Fatalf("%s failed: %+v", method, result)
			}
			return value
		}
		comment := map[string]any{"id": first.DocumentID, "revision": first.ID, "body": "Explain this paragraph"}
		old := command("comment", comment, "first-comment")
		decision := func(on thread) map[string]any {
			return map[string]any{"id": first.DocumentID, "thread": on.ID, "expectedVersion": on.Version}
		}
		ids := []string{old.ID}
		for i := range 32 {
			newer := command("comment", comment, fmt.Sprintf("comment-%d", i))
			command("resolve", decision(newer), fmt.Sprintf("resolve-%d", i))
			ids = append(ids, newer.ID)
		}
		query := map[string]any{"id": first.DocumentID, "limit": 32}
		for {
			result := call("threads", query, "")
			var page struct {
				Entries []thread `json:"entries"`
				Next    string   `json:"next"`
			}
			if result.Failure != nil || json.Unmarshal([]byte(result.Output), &page) != nil || len(page.Entries) == 0 || len(page.Entries) > 32 {
				t.Fatalf("cannot read thread page: %+v", result)
			}
			for _, item := range page.Entries {
				if len(ids) == 0 || item.ID != ids[len(ids)-1] {
					t.Fatalf("unexpected thread %q, remaining in creation order: %v", item.ID, ids)
				}
				ids = ids[:len(ids)-1]
			}
			if page.Next == "" {
				break
			}
			query["before"] = page.Next
		}
		if len(ids) != 0 {
			t.Fatalf("thread paging lost the oldest comments: %v", ids)
		}
		readOpen := func() thread {
			t.Helper()
			result := call("threads", map[string]any{"id": first.DocumentID, "limit": 32, "status": "open"}, "")
			var page struct {
				Entries []thread `json:"entries"`
			}
			if result.Failure != nil || json.Unmarshal([]byte(result.Output), &page) != nil || len(page.Entries) != 1 || page.Entries[0].ID != old.ID {
				t.Fatalf("old comment missing from open threads: %+v", result)
			}
			return page.Entries[0]
		}
		readOpen()
		reply := func(body string) thread {
			return command("reply", map[string]any{"id": first.DocumentID, "thread": old.ID, "body": body}, body)
		}
		reply("first-reply")
		current := reply("second-reply")
		conflict := call("resolve", decision(old), "obsolete-decision")
		if conflict.Failure == nil || conflict.Failure.Code != "thread_conflict" {
			t.Fatalf("old view closed a changed thread: %+v", conflict)
		}
		closed := command("resolve", decision(current), "confirmed-close")
		reopened := command("reopen", decision(closed), "reopen-thread")
		if result := command("resolve", decision(current), "confirmed-close"); result.Version != closed.Version || result.Status != "resolved" {
			t.Fatalf("lost original close receipt: %+v", result)
		}
		if result := readOpen(); result.Version != reopened.Version || len(result.Messages) != 3 || result.Messages[1].Body != "first-reply" || result.Messages[2].Body != "second-reply" {
			t.Fatalf("replay changed the thread: %+v", result)
		}
	})

	suggest := func(edits, key string) string {
		t.Helper()
		result := call("suggest", map[string]any{
			"id": first.DocumentID, "revision": first.ID, "note": "Edit this paragraph", "operationsJSON": edits,
		}, key)
		var offer struct {
			ID string `json:"id"`
		}
		if result.Failure != nil || json.Unmarshal([]byte(result.Output), &offer) != nil || offer.ID == "" {
			t.Fatalf("suggestion %s failed: %+v", key, result.Failure)
		}
		return offer.ID
	}
	// A valid edit can fill the entire input limit before receipt metadata.
	fullID := suggest(operations.String()+strings.Repeat(" ", (2<<20)-len(operations.String())), "full-suggestion")
	dismiss := map[string]any{"id": first.DocumentID, "suggestion": fullID, "outcome": "dismissed", "chosen": []int{}}
	if settled := call("settle", dismiss, "dismiss-full"); settled.Failure != nil || !strings.Contains(settled.Output, `"status":"dismissed"`) {
		t.Fatalf("could not settle a full suggestion: %+v", settled.Failure)
	}
	proposal := suggest(operations.String(), "paragraph-suggestion")
	change := map[string]any{"id": first.DocumentID, "suggestion": proposal, "outcome": "adopted", "chosen": []int{1}}
	if refused := call("settle", change, "nonexistent-edit"); refused.Failure == nil || refused.Failure.Code != "invalid_suggestion" {
		t.Fatalf("adopted a nonexistent operation: %+v", refused)
	}
	change["chosen"] = []int{0}
	if settled := call("settle", change, "into-draft"); settled.Failure != nil || !strings.Contains(settled.Output, `"chosen":[0]`) {
		t.Fatalf("selected operations missing from receipt: %+v", settled)
	}
	type suggestion struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		Publication *struct {
			Revision string `json:"revision"`
			Choices  []int  `json:"choices"`
		} `json:"publication"`
	}
	readAdoption := func() suggestion {
		t.Helper()
		query := map[string]any{"id": first.DocumentID, "limit": 32}
		var entries []suggestion
		for {
			result := call("suggestions", query, "")
			var page struct {
				Entries []suggestion `json:"entries"`
				Next    string       `json:"next"`
			}
			if result.Failure != nil || json.Unmarshal([]byte(result.Output), &page) != nil || len(page.Entries) == 0 {
				t.Fatalf("could not read the suggestions: %+v", result.Failure)
			}
			entries = append(entries, page.Entries...)
			if page.Next == "" {
				break
			}
			if len(entries) >= 2 {
				t.Fatalf("unexpected suggestions after both decisions: %+v", entries)
			}
			query["before"] = page.Next
		}
		if len(entries) != 2 || entries[0].ID != proposal || entries[0].Status != "adopted" || entries[1].ID != fullID || entries[1].Status != "dismissed" {
			t.Fatalf("missing or incorrect decisions: %+v", entries)
		}
		return entries[0]
	}
	if readAdoption().Publication != nil {
		t.Fatal("draft adoption reported as a published revision")
	}
	t.Run("workbook results require two current revisions", func(t *testing.T) {
		create := func(title string) nativeRevision {
			result := call("create", map[string]any{
				"title": title, "format": "xlsx", "provenance": input["provenance"],
				"contentJSON": `{"title":"Workbook","sheets":[{"name":"Data","cells":[{"address":"A1","value":{"type":"number","value":42}}]}]}`,
			}, "workbook-"+title)
			var revision nativeRevision
			if result.Failure != nil || json.Unmarshal([]byte(result.Output), &revision) != nil || revision.ID == "" {
				t.Fatalf("workbook creation failed: %+v", result)
			}
			t.Cleanup(func() {
				current := call("read", map[string]any{"id": revision.DocumentID}, "")
				var state struct {
					Revision nativeRevision `json:"revision"`
				}
				if json.Unmarshal([]byte(current.Output), &state) != nil {
					t.Errorf("read workbook for removal: %+v", current)
					return
				}
				if removed := call("remove", map[string]any{"id": revision.DocumentID, "expectedRevision": state.Revision.ID}, "remove-"+title); removed.Failure != nil {
					t.Error(removed.Failure)
				}
			})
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
			result := call("sheets", map[string]any{"id": revision.DocumentID, "revision": revision.ID}, "")
			var data struct {
				LayoutJSON string `json:"layoutJSON"`
			}
			var layout struct {
				Sheets []worksheet `json:"sheets"`
			}
			if result.Failure != nil || json.Unmarshal([]byte(result.Output), &data) != nil || json.Unmarshal([]byte(data.LayoutJSON), &layout) != nil || len(layout.Sheets) != 1 {
				t.Fatalf("read workbook layout: %+v", result)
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
		result := call("update-cells", update, "first-transfer")
		var revision nativeRevision
		if result.Failure != nil || json.Unmarshal([]byte(result.Output), &revision) != nil || revision.Parent != target.ID {
			t.Fatalf("transfer failed: %+v", result)
		}
		saved := call("read", map[string]any{"id": target.DocumentID}, "")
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
		if saved.Failure != nil || json.Unmarshal([]byte(saved.Output), &recorded) != nil ||
			json.Unmarshal([]byte(recorded.Processing), &evidence) != nil || evidence.Workbook.ID != source.DocumentID ||
			evidence.Workbook.Revision != source.ID || evidence.Workbook.SHA256 != source.SHA256 || len(evidence.Cells) != 1 ||
			evidence.Cells[0]["from"] != pair["from"] || evidence.Cells[0]["to"] != pair["to"] {
			t.Fatalf("workbook source missing: %+v", saved)
		}
		if stale := call("update-cells", update, "outdated-target"); stale.Failure == nil || stale.Failure.Code != "revision_conflict" {
			t.Fatalf("overwrote newer target: %+v", stale)
		}
		operations, err := framevalue.EncodeJSON(map[string]any{"operations": []any{map[string]any{
			"type": "setCell", "id": pair["from"], "expect": value(from, "A1", 42),
			"value": map[string]any{"type": "number", "value": 73},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		edited := call("edit", map[string]any{"id": source.DocumentID, "expectedRevision": source.ID, "operationsJSON": operations.String()}, "change-source")
		var changed nativeRevision
		if edited.Failure != nil || json.Unmarshal([]byte(edited.Output), &changed) != nil || changed.Parent != source.ID {
			t.Fatalf("edit source failed: %+v", edited)
		}
		update["expectedRevision"] = revision.ID
		evidence.Cells[0]["expect"] = value(sheet(revision), "B1", 42)
		update["cells"] = evidence.Cells
		if stale := call("update-cells", update, "outdated-source"); stale.Failure == nil || stale.Failure.Code != "revision_conflict" {
			t.Fatalf("accepted outdated source: %+v", stale)
		}
		update["source"] = map[string]string{"id": evidence.Workbook.ID, "revision": changed.ID}
		again := call("update-cells", update, "reuse-transfer")
		var refreshed nativeRevision
		if again.Failure != nil || json.Unmarshal([]byte(again.Output), &refreshed) != nil || refreshed.Parent != revision.ID {
			t.Fatalf("saved mapping could not be refreshed: %+v", again)
		}
		value(sheet(refreshed), "B1", 73)
		value(sheet(revision), "B1", 42)
	})
	editInput := map[string]any{"id": first.DocumentID, "expectedRevision": first.ID, "operationsJSON": strings.Replace(operations.String(), "Revised native content", "Different native content", 1),
		"adopted": []map[string]any{{"suggestion": proposal, "position": 0, "choice": 0}}}
	if rejected := call("edit", editInput, "misattributed-edit"); rejected.Failure == nil || rejected.Failure.Code != "invalid_suggestion" {
		t.Fatalf("saved different edits under an adopted suggestion: %+v", rejected)
	}
	editInput["operationsJSON"] = operations.String()
	edited := call("edit", editInput, "original-edit")
	var second nativeRevision
	if edited.Failure != nil || json.Unmarshal([]byte(edited.Output), &second) != nil || second.Parent != first.ID || second.SHA256 == first.SHA256 {
		t.Fatalf("native revision transition failed: %+v", edited)
	}
	stale := call("edit", editInput, "stale-edit")
	if stale.Failure == nil || stale.Failure.Code != "revision_conflict" {
		t.Fatalf("stale revision was not refused: %+v", stale)
	}
	download := call("download", map[string]any{"assetId": second.ID, "offset": 0, "length": 192 * 1024}, "")
	var transfer struct {
		Base64 string `json:"base64"`
		Done   bool   `json:"done"`
	}
	if download.Failure != nil || json.Unmarshal([]byte(download.Output), &transfer) != nil || !transfer.Done {
		t.Fatalf("native transfer failed: %+v", download)
	}
	bytes, err := base64.StdEncoding.DecodeString(transfer.Base64)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(bytes)
	if len(bytes) != second.Size || hex.EncodeToString(hash[:]) != second.SHA256 {
		t.Fatal("download did not preserve the exact native revision")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	if recovered := call("create", input, "original-deliverable"); recovered.Failure != nil || recovered.Output != created.Output {
		t.Fatalf("original creation receipt changed: %+v", recovered)
	}
	if recovered := call("edit", editInput, "original-edit"); recovered.Failure != nil || recovered.Output != edited.Output {
		t.Fatalf("original edit receipt changed: %+v", recovered)
	}
	if saved := readAdoption().Publication; saved == nil || saved.Revision != second.ID || len(saved.Choices) != 1 || saved.Choices[0] != 0 {
		t.Fatalf("missing saved choice after replay: %+v", saved)
	}
	current := call("read", map[string]any{"id": first.DocumentID}, "")
	if current.Failure != nil || !strings.Contains(current.Output, "Revised native content") {
		t.Fatalf("native revision did not survive restart: %+v", current)
	}
	old := call("read", map[string]any{"id": first.DocumentID, "revision": first.ID}, "")
	if old.Failure != nil || !strings.Contains(old.Output, "Retained original content") {
		t.Fatalf("historical native bytes were overwritten: %+v", old)
	}
	removed := call("remove", map[string]any{"id": first.DocumentID, "expectedRevision": second.ID}, "remove-deliverable")
	if removed.Failure != nil {
		t.Fatal(removed.Failure)
	}
	call("create", input, "original-deliverable")
	remaining := call("list", map[string]any{"limit": 10}, "")
	if remaining.Failure != nil || remaining.Output != `{"entries":[]}` {
		t.Fatalf("receipt replay recreated removed native content: %+v", remaining)
	}
}
