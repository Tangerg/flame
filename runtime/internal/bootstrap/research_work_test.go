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
	contract, methods, err := researchartifact.Contract()
	if err != nil {
		t.Fatal(err)
	}
	pending, release := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	var pause atomic.Bool
	read := testsupport.Must(methods.Read.ImplementQuery(func(ctx context.Context, request researchartifact.Request) (researchartifact.Evidence, error) {
		if pause.Swap(false) {
			close(pending)
			select {
			case <-release:
			case <-ctx.Done():
				return researchartifact.Evidence{}, ctx.Err()
			}
		}
		return researchartifact.Evidence{Available: true, Head: request.Revision, AcceptedSHA256: strings.Repeat("a", 64)}, nil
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
	study.call(testsupport.KnowledgebaseAcceptClaimV1Method, map[string]any{
		"project": study.project, "id": "finding", "expectedRevision": 0, "statement": "Private finding", "reason": "Checked the quote",
		"citations": []map[string]any{{"documentId": "ledger", "revision": 1, "page": 1, "firstLine": 1, "lastLine": 1}},
	}, fixtureCommandKey("accept-ledger-claim"))
	study.call(testsupport.KnowledgebaseAcceptWorkV1Method, map[string]any{
		"project": study.project, "id": "report", "expectedRevision": 0, "title": "Private report",
		"method":   map[string]string{"name": "Audit", "instructions": "Verify the quote"},
		"claims":   []map[string]any{{"id": "finding", "revision": 1}},
		"artifact": map[string]string{"installationId": archive.ID, "id": strings.Repeat("b", 64), "revision": strings.Repeat("c", 64)},
	}, fixtureCommandKey("accept-ledger-work"))

	request := study.knowledgeRequest(testsupport.KnowledgebaseReadWorkV1Method, map[string]any{"project": study.project, "id": "report"})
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
	var work testsupport.KnowledgebaseReadWorkV1Output
	if err := json.Unmarshal(result.Output, &work); err != nil {
		t.Fatal(err)
	}
	if work.State != "recheck" || work.Title != "" || work.Method != nil || work.Artifact != nil || work.Evidence != nil || len(work.Claims) != 1 ||
		work.Claims[0].State != "unavailable" || work.Claims[0].Statement != nil || work.Claims[0].Reason != nil || len(work.Claims[0].Evidence) != 0 {
		t.Fatalf("a pending artifact read exposed withdrawn material: %s", result.Output)
	}
}
