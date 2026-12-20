package bootstrap

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type researchFixture struct {
	deliverablesFixture
	config                assemblyConfig
	provider              *knowledgeProvider
	knowledgebase         *protocol.PluginInstallation
	project, otherProject string
	knowledgeRequest      func(string, any) protocol.CallPluginRequest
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
	if _, err := selectModelRole(r.t.Context(), r.Endpoint(), protocol.RoleEmbedding, protocol.ModelChoice{Provider: "openai", Model: "text-embedding-3-small"}, "research-embedding"); err != nil {
		r.t.Fatal(err)
	}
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
	return &researchFixture{
		deliverablesFixture: bindDeliverables(r, deliverables),
		config:              cfg, provider: kb, knowledgebase: installed, project: first.ID, otherProject: second.ID,
		knowledgeRequest: knowledgebaseRequests(t, installed),
	}
}

func (study *researchFixture) call(method string, input any, key string) *protocol.CallPluginResponse {
	study.runtime.t.Helper()
	return study.runtime.must(delivery.PluginsCall, study.knowledgeRequest(method, input), key).(*protocol.CallPluginResponse)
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
