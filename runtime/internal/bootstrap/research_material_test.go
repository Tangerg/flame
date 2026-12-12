package bootstrap

import (
	json "encoding/json/v2"
	"strconv"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestResearchMovesPreserveMaterialHistory(t *testing.T) {
	study := openResearchFixture(t)
	const id = "moving-source"
	from, to := study.project, study.otherProject
	move := func(id, project, target string, revision int, key string) *protocol.CallPluginResponse {
		t.Helper()
		return study.call(testsupport.KnowledgebaseMoveV1Method, map[string]any{
			"id": id, "project": project, "targetProject": target, "expectedRevision": revision,
		}, key)
	}
	replace := func(project *string, revision int, key string) *protocol.CallPluginResponse {
		t.Helper()
		return study.call(testsupport.KnowledgebaseImportV1Method, testsupport.KnowledgebaseImportV1Input{
			Content:          &testsupport.KnowledgebaseContent{Id: id, Project: project, Title: "Edited", Source: id + ".txt", Text: "Edited material"},
			ExpectedRevision: generatedNumber(t, strconv.Itoa(revision)),
		}, key)
	}
	if reply := move(id, from, to, 1, "move-before-import"); reply.Failure == nil || reply.Failure.Code != "not_found" {
		t.Errorf("moving an absent document returned %+v", reply.Failure)
	}
	study.importSource(id, from, "Original material", 0, "import-moving-source")
	before := study.provider.embeddings.Load()
	for i, project := range []*string{nil, &to} {
		reply := replace(project, 1, "replace-outside-project-"+strconv.Itoa(i))
		if reply.Failure == nil || reply.Failure.Code != "not_found" {
			t.Fatalf("replacement outside the material's Project returned %+v", reply)
		}
	}
	if study.provider.embeddings.Load() != before {
		t.Fatal("a replacement outside the material's Project dispatched an embedding")
	}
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
	before = study.provider.embeddings.Load()
	reindexed := study.call(testsupport.KnowledgebaseReindexV1Method, map[string]any{"id": id, "expectedRevision": retained + 1}, "reindex-at-capacity")
	replaced := replace(&from, retained+1, "replace-at-capacity")
	for _, reply := range []*protocol.CallPluginResponse{reindexed, replaced} {
		if reply.Failure == nil || reply.Failure.Code != "capacity" {
			t.Fatalf("indexing past the retained revision limit returned %+v", reply.Failure)
		}
	}
	if study.provider.embeddings.Load() != before {
		t.Fatal("an exhausted document dispatched an embedding")
	}
	for _, revision := range []int{1, retained + 1} {
		reply := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{"id": id, "project": from, "revision": revision, "page": 1}, "")
		var page testsupport.KnowledgebaseReadV2Output
		if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &page) != nil || page.Text != "Original material" || page.Document == nil || page.Document.Revision.String() != strconv.Itoa(revision) {
			t.Fatalf("could not read the retained revision %d: %+v", revision, reply)
		}
	}
}
