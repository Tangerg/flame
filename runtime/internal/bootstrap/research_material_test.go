package bootstrap

import (
	json "encoding/json/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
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
		return study.call(testsupport.KnowledgebaseImportV1Method, testsupport.KnowledgebaseImportInput{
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
		var page testsupport.KnowledgebaseDocumentRead
		if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &page) != nil || page.Text != "Original material" || page.Document == nil || page.Document.Revision.String() != strconv.Itoa(revision) {
			t.Fatalf("could not read the retained revision %d: %+v", revision, reply)
		}
	}
}

func TestResearchQuotesRequireIndependentCurrentFields(t *testing.T) {
	study := openResearchFixture(t)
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
	firstOffer.Label = strings.Repeat("供", 119) + "📦"
	study.importSource("east", study.project, "价\t12  USD\n量\t10", 0, "import-east")
	study.importSource("west", study.project, "价\t20  USD\n量\t10", 0, "import-west")
	input := testsupport.KnowledgebaseQuoteComparisonInput{
		Project: study.project, AnalysisInstallation: study.analysisID, Basis: &testsupport.KnowledgebaseCompareQuotesV2InputQuotesBasis{Currency: "USD", Unit: strings.Repeat("件", 47) + "📦"},
		Offers: []*testsupport.KnowledgebaseSupplierQuote{firstOffer, secondOffer},
	}
	compare := func() testsupport.KnowledgebaseQuoteComparison {
		t.Helper()
		reply := study.call(testsupport.KnowledgebaseCompareQuotesV2Method, input, "")
		var result testsupport.KnowledgebaseQuoteComparison
		if reply.Failure != nil || json.Unmarshal([]byte(reply.Output), &result) != nil || len(result.Rows) != 2 {
			t.Fatalf("compare supplier prices: %+v", reply)
		}
		return result
	}
	original := compare()
	if original.Rows[0].Label != firstOffer.Label || original.Basis == nil || original.Basis.Unit != input.Basis.Unit {
		t.Errorf("comparison changed the supplier label or quoted unit: %+v", original)
	}
	if original.Summary == nil || original.Summary.Lowest != "1.20" || original.Summary.Highest != "2.00" {
		t.Fatalf("original prices did not produce the reviewed comparison: %+v", original)
	}
	priceOnly := offer("price-line")
	priceOnly.Terms.CommonQuantity = "12"
	study.importSource("price-line", study.project, "  12  \n  12", 0, "price-and-quantity-on-separate-lines")
	input.Offers[0] = priceOnly
	priceOnly.TermsSource = &testsupport.KnowledgebaseCompareQuotesV2InputWireMaterialCitation{
		DocumentId: "price-line", Revision: one, Page: one, FirstLine: one, LastLine: one,
	}
	if reply := study.call(testsupport.KnowledgebaseCompareQuotesV2Method, input, ""); reply.Failure == nil || reply.Failure.Code != "invalid_quote_selection" {
		t.Errorf("the price cell and its containing price-only line counted as separate evidence: %+v", reply.Failure)
	}
	priceOnly.TermsSource.FirstLine, priceOnly.TermsSource.LastLine = two, two
	if result := compare(); result.Summary == nil || result.Summary.Lowest != "1.00" {
		t.Fatalf("the same number on a separate quantity line lost its calculation: %+v", result)
	}
	input.Offers[0] = firstOffer
	firstOffer.Price.LastColumn = start
	if reply := study.call(testsupport.KnowledgebaseCompareQuotesV2Method, input, ""); reply.Failure == nil || reply.Failure.Code != "invalid_quote_selection" {
		t.Errorf("accepted a partial source price: %+v", reply)
	}
	firstOffer.Price.LastColumn = end
	study.importSource("east", study.project, "价\t120  USD\n量\t10", 1, "extend-east-price")
	changed := compare()
	east, west := changed.Rows[0], changed.Rows[1]
	if changed.Summary != nil || east.State != "recheck" || east.Calculation != nil || east.Evidence == nil ||
		!east.Evidence.NeedsRecheck || east.Evidence.Excerpt != "12" || west.State != "current" || west.Calculation == nil {
		t.Errorf("extending the original price left a stale calculation: %+v", changed)
	}
	study.importSource("west", study.project, "价\t20  USD\n量\t100", 1, "extend-west-quantity")
	west = compare().Rows[1]
	if west.State != "recheck" || west.Calculation != nil || west.TermsEvidence == nil ||
		!west.TermsEvidence.NeedsRecheck || west.TermsEvidence.Excerpt != "10" {
		t.Errorf("extending the quoted quantity left the old terms current: %+v", west)
	}
}
