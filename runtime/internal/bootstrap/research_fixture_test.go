package bootstrap

import (
	json "encoding/json/v2"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

type researchFixture struct {
	runtime                         *poMCPRuntime
	config                          assemblyConfig
	provider                        *knowledgeProvider
	knowledgebase                   *protocol.PluginInstallation
	project, otherProject           string
	analysisID, deliverablesID      string
	knowledgeRequest, nativeRequest func(string, any) protocol.CallPluginRequest
}

func configureKnowledgeProviders(r *poMCPRuntime, baseURL, token string) {
	r.t.Helper()
	activateModelProviders(r)
	if _, err := r.application.delivery.Models.ListProviders(r.t.Context()); err != nil {
		r.t.Fatal(err)
	}
	for _, name := range []string{"openai", "openai-compatible"} {
		r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: name,
			BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &baseURL},
			APIKey:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &token},
		}, "research-provider-"+name)
	}
	r.must(delivery.ModelsSetEmbeddingRole, protocol.EmbeddingRole{Provider: "openai", Model: "text-embedding-3-small"}, "research-embedding")
}

func openResearchFixture(t *testing.T) *researchFixture {
	t.Helper()
	kb := &knowledgeProvider{
		t: t, toolArguments: `{"id":"limit-work","revision":1}`,
		referenced: map[string]string{}, retrieved: map[string]string{},
	}
	provider := httptest.NewServer(kb)
	t.Cleanup(provider.Close)
	cfg := testRuntimeConfig(t)
	cfg.distribution.WorkspaceTools = workspaceToolsReadOnly
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai-compatible", "knowledge-model")
	r := poMCPOpen(t, cfg)
	configureKnowledgeProviders(r, provider.URL+"/v1", "local-research-fixture")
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
	first := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Payments research"}, "research-new").(*protocol.Project)
	second := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Independent work"}, "research-other").(*protocol.Project)
	contribution := slices.IndexFunc(deliverables.Selected.Contributions, func(value protocol.PluginContribution) bool {
		return value.ID == "deliverables"
	})
	if contribution < 0 {
		t.Fatal("deliverables capability is missing")
	}
	return &researchFixture{
		runtime: r, config: cfg, provider: kb, knowledgebase: installed, project: first.ID, otherProject: second.ID,
		analysisID: analysis.ID, deliverablesID: deliverables.ID,
		knowledgeRequest: knowledgebaseRequests(t, installed),
		nativeRequest:    installedCapabilityRequests(t, deliverables, "deliverables", deliverables.Selected.Contributions[contribution].Contract),
	}
}

func (study *researchFixture) call(method string, input any, key string) *protocol.CallPluginResponse {
	study.runtime.t.Helper()
	return study.runtime.must(delivery.PluginsCall, study.knowledgeRequest(method, input), key).(*protocol.CallPluginResponse)
}

func (study *researchFixture) nativeCall(method string, input any, key string, out any) {
	t := study.runtime.t
	t.Helper()
	request := study.nativeRequest("flame.deliverables/"+method+".v1", input)
	response := study.runtime.must(delivery.PluginsCall, request, key).(*protocol.CallPluginResponse)
	if response.Failure != nil {
		t.Fatal(response.Failure)
	}
	if err := json.Unmarshal([]byte(response.Output), out); err != nil {
		t.Fatalf("%s output: %v", method, err)
	}
}

func (study *researchFixture) importSource(id, project, text string, expected int, key string) {
	t := study.runtime.t
	t.Helper()
	result := study.call(testsupport.KnowledgebaseImportV1Method, map[string]any{
		"content":          map[string]any{"id": id, "title": "Payment guide", "source": id + ".txt", "project": project, "text": text},
		"expectedRevision": expected,
	}, key)
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
}
