package bootstrap

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	json "encoding/json/v2"
	"encoding/xml"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (study *researchFixture) renderPDF(source []byte, title, key string) map[string]string {
	t := study.runtime.t
	t.Helper()
	digest := sha256.Sum256(source)
	var upload struct {
		ID string `json:"id"`
	}
	study.nativeCall("upload", map[string]any{"size": len(source), "sha256": hex.EncodeToString(digest[:])}, fixtureCommandKey(key+"-upload"), &upload)
	offset := 0
	for chunk := range slices.Chunk(source, 128<<10) {
		var appended any
		study.nativeCall("append", map[string]any{"uploadId": upload.ID, "offset": offset, "base64": base64.StdEncoding.EncodeToString(chunk)}, fixtureCommandKey(key+"-append-"+strconv.Itoa(offset)), &appended)
		offset += len(chunk)
	}
	var pdf struct {
		ID         string `json:"id"`
		DocumentID string `json:"documentId"`
	}
	study.nativeCall("import", map[string]any{
		"title": title, "format": "pdf", "project": study.project, "uploadId": upload.ID,
		"provenance": map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "", "reproduction": ""},
	}, fixtureCommandKey(key+"-native-import"), &pdf)
	var render struct {
		ID string `json:"id"`
	}
	study.nativeCall("render", map[string]string{"id": pdf.DocumentID, "revision": pdf.ID}, fixtureCommandKey(key+"-render"), &render)
	return map[string]string{"installationId": study.deliverablesID, "id": pdf.DocumentID, "revision": pdf.ID, "render": render.ID}
}

func TestResearchImportsImageOnlyPDFWithManualPageText(t *testing.T) {
	if os.Getenv("FLAME_DELIVERABLES_OCR_TESTS") != "1" {
		t.Skip("requires the configured confined Poppler renderers")
	}
	t.Setenv("FLAME_DELIVERABLES_TESSERACT", "")
	t.Setenv("FLAME_DELIVERABLES_TESSDATA", "")
	study := openResearchFixture(t)
	source, err := os.ReadFile("testdata/research-image-only.pdf")
	if err != nil {
		t.Fatal(err)
	}
	basis := study.renderPDF(source, "PDF without embedded text", "image-only-pdf")
	const material = "manually-indexed-pdf"
	input := map[string]any{"project": study.project, "id": material, "expectedRevision": 0, "source": basis}
	refused := study.refusal(testsupport.KnowledgebaseImportPdfV1Method, input, fixtureCommandKey("refuse-empty-pdf"))
	if refused.Code != "pdf_text_required" {
		t.Fatalf("importing without readable text = %+v, want pdf_text_required", refused)
	}
	const firstPage = "Supply quote A-108\nA7    120    420.00"
	input["firstPageText"] = firstPage
	study.call(testsupport.KnowledgebaseImportPdfV1Method, input, fixtureCommandKey("index-first-page"))

	type header struct {
		ID              string `json:"id"`
		Revision        int    `json:"revision"`
		MissingPDFPages []int  `json:"missingPdfPages"`
		PDF             *struct {
			Gaps   []int  `json:"gaps"`
			Render string `json:"render"`
		} `json:"pdf"`
	}
	assertCurrent := func(revision int, missing []int) {
		t.Helper()
		list := study.call(testsupport.KnowledgebaseListV1Method, map[string]string{"project": study.project}, "")
		var documents []header
		if json.Unmarshal(list.Output, &documents) != nil || len(documents) != 1 {
			t.Fatalf("cannot reopen the indexed PDF: %+v", list)
		}
		current := documents[0]
		if current.ID != material || current.Revision != revision || !slices.Equal(current.MissingPDFPages, missing) {
			t.Fatalf("current PDF = %+v, want revision %d and missing text on %v", current, revision, missing)
		}
		if current.PDF == nil || current.PDF.Render != basis["render"] || !slices.Equal(current.PDF.Gaps, []int{1, 2}) {
			t.Fatalf("original extraction evidence was lost: %+v", current.PDF)
		}
	}
	assertCurrent(1, []int{2})

	page := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{
		"project": study.project, "id": material, "revision": 1, "page": 1,
	}, "")
	var read testsupport.KnowledgebaseReadV2Output
	if json.Unmarshal(page.Output, &read) != nil || read.Text != firstPage || read.Pages.String() != "2" {
		t.Fatalf("the first page or original page count did not survive import: %+v", page)
	}
	study.call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
		"project": study.project, "id": "manual-quote", "expectedRevision": 0,
		"statement": "The quote lists 120 units", "reason": "The first page was transcribed",
		"citations": []map[string]any{{"documentId": material, "revision": 1, "page": 1, "firstLine": 2, "lastLine": 2}},
	}, fixtureCommandKey("cite-manual-page"))

	study.call(testsupport.KnowledgebaseCorrectPdfPageV1Method, map[string]any{
		"project": study.project, "id": material, "expectedRevision": 1, "page": 2, "text": "No additional terms.",
	}, fixtureCommandKey("correct-second-page"))
	assertCurrent(2, nil)

	edit := map[string]any{
		"project": study.project, "id": material, "expectedRevision": 1, "page": 2, "text": "Outdated transcription.",
	}
	refused = study.refusal(testsupport.KnowledgebaseCorrectPdfPageV1Method, edit, fixtureCommandKey("reject-stale-correction"))
	if refused.Code != "revision_conflict" {
		t.Fatalf("correcting an older revision = %+v, want revision_conflict", refused)
	}
	assertCurrent(2, nil)
	const revisedFirst = "Supply quote A-108\nA7    120    USD 420.00"
	study.call(testsupport.KnowledgebaseCorrectPdfPageV1Method, map[string]any{
		"project": study.project, "id": material, "expectedRevision": 2, "page": 1, "text": revisedFirst,
	}, fixtureCommandKey("correct-first-page"))
	assertCurrent(3, nil)
	for index, want := range []string{revisedFirst, "No additional terms."} {
		page := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{
			"project": study.project, "id": material, "page": index + 1,
		}, "")
		var current testsupport.KnowledgebaseReadV2Output
		if json.Unmarshal(page.Output, &current) != nil || current.Document == nil || current.Document.Revision.String() != "3" || current.Text != want {
			t.Fatalf("corrected page %d = %+v, want revision 3 with %q", index+1, page, want)
		}
	}
}

func TestResearchIndexesLongPDFThroughItsLastPage(t *testing.T) {
	if os.Getenv("FLAME_DELIVERABLES_OCR_TESTS") != "1" {
		t.Skip("requires the configured confined PDF renderers")
	}
	study := openResearchFixture(t)
	// The page-only copy of the repository reaudit extracts more than 128 KiB of UTF-8.
	source, err := os.ReadFile("../../../plugins/deliverables/backend/testdata/reaudit-pages.pdf")
	if err != nil {
		t.Fatal(err)
	}
	basis := study.renderPDF(source, "Repository reaudit", "long-native")
	const material = "long-native-pdf"
	study.call(testsupport.KnowledgebaseImportPdfV1Method, map[string]any{
		"project": study.project, "id": material, "expectedRevision": 0, "source": basis,
	}, fixtureCommandKey("index-long-native"))
	reply := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{
		"project": study.project, "id": material, "revision": 1, "page": 39,
	}, "")
	var page testsupport.KnowledgebaseReadV2Output
	if json.Unmarshal(reply.Output, &page) != nil {
		t.Fatalf("cannot read the last page: %+v", reply)
	}
	if page.Pages.String() != "39" || page.Document == nil || page.Document.Pdf == nil || page.Document.Pdf.Render != basis["render"] ||
		(page.Document.Pdf.Gaps != nil && len(*page.Document.Pdf.Gaps) != 0) || !strings.Contains(page.Text, "复现路径可能包含本次临时目录的绝对路径") {
		t.Fatalf("the last page lost original text, coverage or its render: %+v", page)
	}
}

func TestResearchCorrectsScannedQuotesAgainstTheirOriginalPDF(t *testing.T) {
	if os.Getenv("FLAME_DELIVERABLES_OCR_TESTS") != "1" {
		t.Skip("requires the configured confined PDF renderers and OCR")
	}
	study := openResearchFixture(t)
	source, err := os.ReadFile("../../../plugins/deliverables/backend/testdata/research-quote.pdf")
	if err != nil {
		t.Fatal(err)
	}
	basis := study.renderPDF(source, "Supplier quote", "quote")
	importPDF := func(project string) protocol.CallPluginRequest {
		return study.knowledgeRequest(testsupport.KnowledgebaseImportPdfV1Method, map[string]any{
			"project": project, "id": "quote", "expectedRevision": 0, "source": basis,
		})
	}
	if denied := study.runtime.pluginRefusal(importPDF(study.otherProject), fixtureCommandKey("other-project-quote")); denied.Code != "not_found" {
		t.Fatalf("another Project imported the native quote: %+v", denied)
	}
	accepted := study.runtime.mustPluginCall(importPDF(study.project), fixtureCommandKey("exact-quote"))
	if replay := study.runtime.mustPluginCall(importPDF(study.project), fixtureCommandKey("exact-quote")); replay != accepted {
		t.Fatalf("recovery did not return the original import receipt: %+v", replay)
	}
	readPage := func(revision, page int) testsupport.KnowledgebaseReadV2Output {
		t.Helper()
		reply := study.call(testsupport.KnowledgebaseReadV2Method, map[string]any{
			"project": study.project, "id": "quote", "revision": revision, "page": page,
		}, "")
		var output testsupport.KnowledgebaseReadV2Output
		if json.Unmarshal(reply.Output, &output) != nil {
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
	blankCitation := study.refusal(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
		"project": study.project, "id": "empty-quote", "expectedRevision": 0,
		"statement": "Unsubstantiated observation", "reason": "The selected page was blank",
		"citations": []map[string]any{{"documentId": "quote", "revision": 1, "page": 3, "firstLine": 1, "lastLine": 1}},
	}, fixtureCommandKey("blank-page-citation"))
	if blankCitation.Code != "invalid_claim" {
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
	readTable := func(revision int) testsupport.KnowledgebaseReadTableV1Output {
		t.Helper()
		reply := study.call(testsupport.KnowledgebaseReadTableV1Method, tableInput(study.project, revision), "")
		var result testsupport.KnowledgebaseReadTableV1Output
		if json.Unmarshal(reply.Output, &result) != nil {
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
	if denied := study.refusal(testsupport.KnowledgebaseReadTableV1Method, tableInput(study.otherProject, 1), ""); denied.Code != "not_found" {
		t.Fatalf("another Project read the original table: %+v", denied)
	}
	price := table.Rows[1].Cells[2]
	partCell := table.Rows[1].Cells[0]
	part := partCell.Text
	if len([]rune(part)) != 2 || part == "A1" {
		t.Fatalf("original part needs an equal-width correction: %q", part)
	}
	study.call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
		"project": study.project, "id": "quote-price", "expectedRevision": 0,
		"statement": "The scanned quote has a USD 420.00 unit price.", "reason": "Price inspected on the original page",
		"citations": []map[string]any{{
			"documentId": "quote", "revision": 1, "page": 2, "firstLine": scanLine, "lastLine": scanLine,
			"firstColumn": price.FirstColumn, "lastColumn": price.LastColumn,
		}},
	}, "scanned-price-citation")
	lines := strings.Split(original.Text, "\n")
	line := scanLine - 1
	excerpt := lines[line]
	acceptQuote := func(materialRevision, expectedClaim int, statement, key string) {
		t.Helper()
		study.call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
			"project": study.project, "id": "quote-check", "expectedRevision": expectedClaim,
			"statement": statement, "reason": "Page checked against the original",
			"citations": []map[string]any{{
				"documentId": "quote", "revision": materialRevision, "page": 2, "firstLine": scanLine, "lastLine": scanLine,
				"firstColumn": partCell.FirstColumn, "lastColumn": partCell.LastColumn,
			}},
		}, key)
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
			"view": {"package:" + study.knowledgebase.ID + ":project-research"}, "target": {study.project + "/" + string(target)},
		}.Encode()}
		return link.String()
	}
	originalLink, correctedLink := sourceLink(1), sourceLink(2)
	acceptQuote(1, 0, originalStatement, fixtureCommandKey("quote-claim"))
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
	study.nativeCall("create", map[string]any{
		"title": "Supplier comparison", "format": "docx", "project": study.project, "contentJSON": string(content),
		"provenance": map[string]any{"sources": []string{}, "assumptions": []string{}, "units": "", "reproduction": ""},
	}, fixtureCommandKey("quote-report"), &report)
	method := map[string]string{"name": "Supplier quote review", "instructions": "Check the cited field against the original PDF and retain the reviewed report."}
	acceptReport := func(claimRevision, expectedWork int, key string) {
		t.Helper()
		study.call(testsupport.KnowledgebaseAcceptWorkV1Method, map[string]any{
			"project": study.project, "id": "quote-report", "expectedRevision": expectedWork, "title": "Supplier comparison", "method": method,
			"claims":   []map[string]any{{"id": "quote-check", "revision": claimRevision}},
			"artifact": map[string]string{"installationId": study.deliverablesID, "id": report.DocumentID, "revision": report.ID},
		}, key)
	}
	acceptReport(1, 0, fixtureCommandKey("accept-quote-report"))
	lines[line] = strings.Replace(excerpt, part, "A1", 1)
	corrected := strings.Join(lines, "\n")
	study.call(testsupport.KnowledgebaseCorrectPdfPageV1Method, map[string]any{
		"project": study.project, "id": "quote", "expectedRevision": 1, "page": 2, "text": corrected,
	}, fixtureCommandKey("quote-correction"))
	if next := readPage(2, 2); next.Text != corrected || next.Document.Pdf == nil || next.Document.Pdf.Render != basis["render"] {
		t.Fatalf("correction did not retain its exact original: %+v", next)
	}
	if before := readPage(1, 2); before.Text != original.Text {
		t.Fatalf("correction rewrote the inspected material: %+v", before)
	}
	var state testsupport.KnowledgebaseReadClaimV1Output
	recheck := study.call(testsupport.KnowledgebaseReadClaimV1Method, map[string]any{"id": "quote-check", "project": study.project}, "")
	if json.Unmarshal(recheck.Output, &state) != nil || state.State != "recheck" ||
		len(state.Evidence) != 1 || state.Evidence[0].Excerpt != part {
		t.Fatalf("accepted claim did not retain its original excerpt with recheck: %+v", recheck)
	}
	if after := readTable(2); len(after.Rows) != 2 || after.Rows[1].Cells[0].Text != "A1" ||
		after.Rows[1].Cells[2].Text != "420.00" || readTable(1).Rows[1].Cells[0].Text != part {
		t.Fatalf("table correction changed the wrong revision or cell: %+v", after)
	}
	priceReply := study.call(testsupport.KnowledgebaseReadClaimV1Method, map[string]any{"id": "quote-price", "project": study.project}, "")
	var priceState testsupport.KnowledgebaseReadClaimV1Output
	if json.Unmarshal(priceReply.Output, &priceState) != nil ||
		priceState.State != "current" || len(priceState.Evidence) != 1 || priceState.Evidence[0].Excerpt != "420.00" {
		t.Fatalf("a correction outside the cited span invalidated the price: %+v", priceReply)
	}
	var retained struct {
		Base64 string `json:"base64"`
	}
	study.nativeCall("download", map[string]any{"assetId": basis["revision"], "offset": 0}, "", &retained)
	if retained.Base64 != base64.StdEncoding.EncodeToString(source) {
		t.Fatal("correcting the extraction modified the original PDF")
	}
	const updatedStatement = "The quote identifies A1 at 420.00."
	acceptQuote(2, 1, updatedStatement, "accept-corrected-quote")
	var inspection struct {
		InspectionJSON string `json:"inspectionJSON"`
	}
	study.nativeCall("read", map[string]string{"id": report.DocumentID, "revision": report.ID}, "", &inspection)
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
	study.nativeCall("edit", map[string]string{"id": report.DocumentID, "expectedRevision": priorReport, "operationsJSON": string(change)}, fixtureCommandKey("update-quote-report"), &report)
	acceptReport(2, 1, "accept-updated-quote-report")
	study.nativeCall("read", map[string]string{"id": report.DocumentID, "revision": report.ID}, "", &inspection)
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
		study.nativeCall("export", map[string]string{"id": report.DocumentID, "revision": revision, "kind": "native"}, key, &exported)
		var chunk struct {
			Base64 string `json:"base64"`
		}
		study.nativeCall("download", map[string]any{"assetId": exported.ID, "offset": 0}, "", &chunk)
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
	var final testsupport.KnowledgebaseReadWorkV1Output
	output := study.call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{"id": "quote-report", "project": study.project}, "")
	if json.Unmarshal(output.Output, &final) != nil || final.State != "current" ||
		final.Artifact == nil || final.Artifact.Revision != report.ID || len(final.Claims) != 1 || len(final.Claims[0].Evidence) != 1 ||
		final.Claims[0].Evidence[0].Excerpt != "A1" {
		t.Fatalf("the updated report lost its accepted evidence: %+v", output)
	}
	historical := study.call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{
		"id": "quote-report", "project": study.project, "revision": 1,
	}, "")
	var archived testsupport.KnowledgebaseReadWorkV1Output
	if json.Unmarshal(historical.Output, &archived) != nil ||
		archived.State != "recheck" || archived.Artifact == nil || archived.Artifact.Revision != priorReport ||
		len(archived.Claims) != 1 || len(archived.Claims[0].Evidence) != 1 || archived.Claims[0].Evidence[0].Excerpt != part {
		t.Fatalf("the exact prior review did not retain its report and evidence: %+v", historical)
	}
}
