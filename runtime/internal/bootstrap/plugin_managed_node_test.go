package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func TestManagedNodeInstalledOperationAndOrdinaryToolUseTheirCallingHost(t *testing.T) {
	source := t.TempDir()
	buildNodeFixture(t, "managed-backend.ts", source)
	method, err := frame.NewTypedMethod[protocol.UsageReportRequest, framevalue.JSON](frame.MethodConfig{Name: "fixture.usage", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read core accounting through the calling host."})
	if err != nil {
		t.Fatal(err)
	}
	type receipt struct {
		Name  string `json:"name"`
		Saved int    `json:"saved"`
	}
	record, err := frame.NewTypedMethod[string, receipt](frame.MethodConfig{Name: "fixture.record", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Record an entry and return its name and ordinal."})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.fixture.usage", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, method.Method(), record.Method())
	if err != nil {
		t.Fatal(err)
	}
	descriptor, err := json.Marshal(contract.Descriptor())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"plugin.json":                              `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"managed-probe","version":"1.0.0","extensions":{"io.github.tangerg.flame":{"declaration":"io.github.tangerg.flame/declaration.json"}}}`,
		"io.github.tangerg.flame/contract.json":    string(descriptor),
		"io.github.tangerg.flame/declaration.json": `{"protocol":"` + plugincontract.Protocol + `","backend":{"runtime":"node","entry":"start.mjs"},"contributions":[{"id":"probe","contract":"io.github.tangerg.flame/contract.json"}]}`,
	} {
		path := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	authorPluginPackage(t, source)
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	var toolName string
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("auxiliary"), nil
		}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == toolName {
					return completedTextResponse("observed"), nil
				}
			}
		}
		call := loadToolsCall("managed-probe-call", toolName)
		if slices.ContainsFunc(request.Tools, func(tool toolcontract.Definition) bool { return tool.Name == toolName }) {
			call.Name, call.Arguments = toolName, `{}`
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})
	cfg.modelProviders = scriptedProviders{model: model}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	if installed.Details.Backend == nil {
		t.Fatalf("managed declaration did not admit: %+v", installed)
	}
	toolName = r.awaitTools(installed.ID, toolCount(1))[0].Name
	request := installationCall(installed, "probe", method.Method().Name(), `{"from":"2025-01-01T00:00:00Z"}`)
	summary := pluginOutput[protocol.UsageReport](r, request, "")
	if summary.ObservedAt.IsZero() || summary.From == nil {
		t.Fatalf("managed operation did not reach Core: %+v", summary)
	}
	store := func(name string) protocol.CallPluginRequest {
		return installationCall(installed, "probe", record.Method().Name(), generatedJSON(t, name).String())
	}
	for i, name := range []string{"plain", "prepared", "external"} {
		result := pluginOutput[receipt](r, store(name), fixtureCommandKey(name))
		if result.Name != name || result.Saved != i+1 {
			t.Errorf("command %q returned %+v", name, result)
		}
	}
	for _, name := range []string{"missing", "wrong"} {
		r.pluginRefusal(store(name), fixtureCommandKey(name))
	}
	if final := pluginOutput[receipt](r, store("next"), fixtureCommandKey("next")); final.Saved != 4 || final.Name != "next" {
		t.Fatalf("a rejected reply committed its write: %+v", final)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Managed Tool"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Read accounting with the managed tool.", fixtureCommandKey("run"))
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(r.t, r.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.ItemPage)
	data, err := json.Marshal(items)
	host := r.must(delivery.RuntimeDescribe, struct{}{}, "").(*protocol.DiscoverResponse)
	if err != nil || !strings.Contains(string(data), "captured-tool-owner:"+host.ServerInfo.InstanceID+":") {
		t.Fatalf("ordinary managed Tool did not retain its call-scoped grant: %s: %v", data, err)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	r.close()
}
