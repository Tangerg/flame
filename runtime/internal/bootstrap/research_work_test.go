package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
)

func TestResearchWorkWithdrawsEvidenceDuringAnArtifactRead(t *testing.T) {
	for _, method := range []string{testsupport.KnowledgebaseReadWorkV1Method, testsupport.KnowledgebaseReviewProjectV1Method} {
		t.Run(method, func(t *testing.T) { withdrawResearchEvidence(t, method) })
	}
}

func withdrawResearchEvidence(t *testing.T, method string) {
	contract, methods, err := researchartifact.Contract()
	if err != nil {
		t.Fatal(err)
	}
	pending, release := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	var pause, offline atomic.Bool
	read := testsupport.Must(methods.Read.ImplementQuery(func(ctx context.Context, request researchartifact.Request) ([]researchartifact.Evidence, error) {
		if offline.Load() {
			return nil, errors.New("archive is offline")
		}
		if pause.Swap(false) {
			close(pending)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		var result []researchartifact.Evidence
		for _, ref := range request.Revisions {
			result = append(result, researchartifact.Evidence{Available: true, Head: ref.Revision, AcceptedSHA256: strings.Repeat("a", 64)})
		}
		return result, nil
	}))
	extract := testsupport.Must(methods.ExtractPDF.ImplementQuery(func(context.Context, researchartifact.PDFRequest) (researchartifact.PDFExtraction, error) {
		return researchartifact.PDFExtraction{}, errors.New("unexpected PDF extraction")
	}))
	const name = "research-artifact"
	served := serveTestBackend(t, backend.Unit{
		Contributions: map[string]*plugincontract.Capability{name: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{name: {read, extract}}}, nil
		},
	})
	const descriptor = "io.github.tangerg.flame/contracts/artifact.json"
	files := testPackage(t, "example.archive", map[string]any{
		"backend":       served,
		"contributions": []any{map[string]any{"id": name, "contract": descriptor}},
	})
	files[descriptor] = contract.Identity().String()
	directory := poMCPPackage(t, files)
	authorPluginPackage(t, directory)
	study := openResearchFixture(t)
	archive := study.runtime.activate(directory, "research-archive")
	study.importSource("ledger", study.project, "Private quote", 0, fixtureCommandKey("import-ledger"))
	accept := func(statement string, expected int, key string) {
		t.Helper()
		study.call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
			"project": study.project, "id": "finding", "expectedRevision": expected, "statement": statement, "reason": "Checked the quote",
			"citations": []map[string]any{{"documentId": "ledger", "revision": 1, "page": 1, "firstLine": 1, "lastLine": 1}},
		}, fixtureCommandKey(key))
	}
	accept("Private finding", 0, "accept-ledger-claim")
	study.call(testsupport.KnowledgebaseAcceptWorkV1Method, map[string]any{
		"project": study.project, "id": "report", "expectedRevision": 0, "title": "Private report",
		"method":   map[string]string{"name": "Audit", "instructions": "Verify the quote"},
		"claims":   []map[string]any{{"id": "finding", "revision": 1}},
		"artifact": map[string]string{"installationId": archive.ID, "id": strings.Repeat("b", 64), "revision": strings.Repeat("c", 64)},
	}, fixtureCommandKey("accept-ledger-work"))

	input := map[string]any{"project": study.project}
	if method == testsupport.KnowledgebaseReadWorkV1Method {
		input["id"] = "report"
	} else {
		accept("Private revision", 1, "replace-ledger-claim")
		reviewed := study.call(method, input, "")
		var current testsupport.KnowledgebaseReviewProjectV1Output
		if err := json.Unmarshal(reviewed.Output, &current); err != nil {
			t.Fatal(err)
		}
		if len(current.Claims) != 1 || current.Claims[0].Revision.String() != "2" || current.Claims[0].State != "current" ||
			len(current.Works) != 1 || len(current.Works[0].Changes) != 1 || current.Works[0].Changes[0] != "claims" {
			t.Fatalf("a new conclusion did not invalidate the earlier acceptance: %s", reviewed.Output)
		}
		detail := study.call(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{"project": study.project, "id": "report"}, "")
		var saved testsupport.KnowledgebaseReadWorkV1Output
		if err := json.Unmarshal(detail.Output, &saved); err != nil {
			t.Fatal(err)
		}
		if saved.State != "recheck" || len(saved.Claims) != 1 || !saved.Claims[0].Superseded || saved.Claims[0].Revision.String() != "1" ||
			saved.Claims[0].State != "current" || saved.Claims[0].Statement == nil || *saved.Claims[0].Statement != "Private finding" {
			t.Fatalf("the new conclusion replaced the reviewed one or invalidated its unchanged source: %s", detail.Output)
		}

		offline.Store(true)
		partial := study.call(method, input, "")
		var review testsupport.KnowledgebaseReviewProjectV1Output
		if err := json.Unmarshal(partial.Output, &review); err != nil {
			t.Fatal(err)
		}
		if review.Unread.String() != "1" || len(review.Works) != 0 || len(review.Materials) != 1 || len(review.Claims) != 1 || review.Claims[0].State != "current" {
			t.Fatalf("provider failure lost independent research or appeared current: %s", partial.Output)
		}
		offline.Store(false)
	}
	request := study.knowledgeRequest(method, input)
	pause.Store(true)
	done := make(chan struct{})
	var result *protocol.PluginOutput
	var readErr error
	go func() {
		defer close(done)
		reply := study.runtime.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{})
		result, readErr = reply.Response[*protocol.PluginOutput](delivery.PluginsCall.String())
	}()
	waitForSignal(t, pending, "research artifact read")
	study.call(testsupport.KnowledgebaseMoveV1Method, map[string]any{
		"project": study.project, "targetProject": study.otherProject, "id": "ledger", "expectedRevision": 1,
	}, fixtureCommandKey("withdraw-ledger"))
	resume()
	waitForSignal(t, done, "work after material withdrawal")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if method == testsupport.KnowledgebaseReviewProjectV1Method {
		var review testsupport.KnowledgebaseReviewProjectV1Output
		if err := json.Unmarshal(result.Output, &review); err != nil {
			t.Fatal(err)
		}
		if review.Unread.String() != "0" || len(review.Materials) != 0 || len(review.Claims) != 1 || review.Claims[0].State != "unavailable" ||
			len(review.Works) != 1 || len(review.Works[0].Changes) != 1 || review.Works[0].Changes[0] != "withheld" ||
			review.Works[0].MethodName != nil || review.Works[0].DocumentTitle != nil || strings.Contains(string(result.Output), "Private") {
			t.Fatalf("a pending project review exposed withdrawn material: %s", result.Output)
		}
		return
	}
	var work testsupport.KnowledgebaseReadWorkV1Output
	if err := json.Unmarshal(result.Output, &work); err != nil {
		t.Fatal(err)
	}
	if work.State != "recheck" || work.Title != "" || work.Method != nil || work.Artifact != nil || work.Evidence != nil || len(work.Claims) != 1 ||
		work.Claims[0].State != "unavailable" || work.Claims[0].Statement != nil || work.Claims[0].Reason != nil || len(work.Claims[0].Evidence) != 0 {
		t.Fatalf("a pending artifact read exposed withdrawn material: %s", result.Output)
	}
}
