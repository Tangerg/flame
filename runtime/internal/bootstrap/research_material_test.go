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
	move := func(id, project, target string, revision int) protocol.CallPluginRequest {
		t.Helper()
		return study.knowledgeRequest(testsupport.KnowledgebaseMoveV1Method, map[string]any{
			"id": id, "project": project, "targetProject": target, "expectedRevision": revision,
		})
	}
	replace := func(project *string, revision int, key string) protocol.PluginFailure {
		t.Helper()
		return study.refusal(testsupport.KnowledgebaseImportV1Method, testsupport.KnowledgebaseImportV1Input{
			Content:          &testsupport.KnowledgebaseContent{Id: id, Project: project, Title: "Edited", Source: id + ".txt", Text: "Edited material"},
			ExpectedRevision: generatedNumber(t, strconv.Itoa(revision)),
		}, key)
	}
	if reply := study.runtime.pluginRefusal(move(id, from, to, 1), fixtureCommandKey("move-before-import")); reply.Code != "not_found" {
		t.Errorf("moving an absent document returned %+v", reply)
	}
	study.importSource(id, from, "Original material", 0, fixtureCommandKey("import-moving-source"))
	before := study.provider.embeddings.Load()
	for i, project := range []*string{nil, &to} {
		reply := replace(project, 1, fixtureCommandKey("replace-outside-project-"+strconv.Itoa(i)))
		if reply.Code != "not_found" {
			t.Fatalf("replacement outside the material's Project returned %+v", reply)
		}
	}
	if study.provider.embeddings.Load() != before {
		t.Fatal("a replacement outside the material's Project dispatched an embedding")
	}
	const retained = 32
	for revision := 1; revision <= retained; revision++ {
		study.runtime.mustPluginCall(move(id, from, to, revision), fixtureCommandKey("move-source-"+strconv.Itoa(revision)))
		from, to = to, from
	}
	if reply := study.runtime.pluginRefusal(move(id, to, from, retained), "move-from-former-project"); reply.Code != "not_found" {
		t.Errorf("a stale move from the former Project returned %+v", reply)
	}
	if reply := study.runtime.pluginRefusal(move(id, from, to, retained+1), fixtureCommandKey("move-at-capacity")); reply.Code != "capacity" {
		t.Errorf("moving past the retained revision limit returned %+v", reply)
	}
	before = study.provider.embeddings.Load()
	reindexed := study.refusal(testsupport.KnowledgebaseReindexV1Method, map[string]any{"id": id, "expectedRevision": retained + 1}, fixtureCommandKey("reindex-at-capacity"))
	replaced := replace(&from, retained+1, fixtureCommandKey("replace-at-capacity"))
	for _, reply := range []protocol.PluginFailure{reindexed, replaced} {
		if reply.Code != "capacity" {
			t.Fatalf("indexing past the retained revision limit returned %+v", reply)
		}
	}
	if study.provider.embeddings.Load() != before {
		t.Fatal("an exhausted document dispatched an embedding")
	}
	for _, revision := range []int{1, retained + 1} {
		reply := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{"id": id, "project": from, "revision": revision, "page": 1}, "")
		var page testsupport.KnowledgebaseReadV2Output
		if json.Unmarshal(reply.Output, &page) != nil || page.Text != "Original material" || page.Document == nil || page.Document.Revision.String() != strconv.Itoa(revision) {
			t.Fatalf("could not read the retained revision %d: %+v", revision, reply)
		}
	}
}
