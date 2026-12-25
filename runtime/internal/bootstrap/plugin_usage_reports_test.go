package bootstrap

import (
	json "encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func usageReportsPackageWithBackendFixture(t *testing.T, fixture string) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "usage-reports")
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, "usagereports"))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(source, "backend")); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join("../testsupport/testdata", fixture)
	build := exec.CommandContext(t.Context(), "node", "../../../sdk/typescript/backend/testing/build.mjs", filepath.Join(source, "backend"), entry)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build usage reports fixture: %s: %v", output, err)
	}
	authorPluginPackage(t, source)
	return source
}

func TestUsageReportsAnswersACommandWhoseReplyWasLost(t *testing.T) {
	source := usageReportsPackageWithBackendFixture(t, "usage-reply-loss.ts")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	makeRequest := installedCapabilityRequests(t, installed, "usage-reports")
	list := makeRequest(testsupport.UsageReportsListV2Method, testsupport.UsageReportsListV2Input{})
	losesReply := func(request protocol.CallPluginRequest, operation, key string) {
		t.Helper()
		first := r.must(delivery.PluginsCall, request, key)
		if _, err := os.Stat(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "response-lost-"+operation)); err != nil {
			t.Fatalf("the backend did not exit before its reply: %v", err)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey(operation+"-disable"))
		r = reopenPluginRuntime(t, r, &cfg)
		evidence := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key, IncludeResult: new(false)}, "").(*protocol.CommandLookup)
		if evidence.Outcome != protocol.DecisionDone || evidence.Decision != nil || evidence.Body == nil ||
			evidence.Body.State != protocol.BodyNotRequested || r.installation(installed.ID).Enabled {
			t.Fatalf("withdrawn usage reports did not confirm %s without returning its private reply: %+v", request.Operation, evidence)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey(operation+"-enable"))
		waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
		if again := r.must(delivery.PluginsCall, request, key); generatedJSON(t, again) != generatedJSON(t, first) {
			t.Fatalf("%s answered %s after a restart, first %s", request.Operation, generatedJSON(t, again), generatedJSON(t, first))
		}
	}

	capture := makeRequest(testsupport.UsageReportsCaptureV1Method, testsupport.UsageReportsCaptureV1Input{Period: "daily"})
	losesReply(capture, "capture", fixtureCommandKey("original-lost-save"))
	saved := pluginOutput[testsupport.UsageReportsCaptureV1Output](r, capture, fixtureCommandKey("original-lost-save"))
	headers := pluginOutput[testsupport.UsageReportsListV2Output](r, list, "")
	if saved.Id == "" || len(headers.Reports) != 1 || headers.Reports[0].Id != saved.Id || headers.Reports[0].ObservedAt != saved.ObservedAt {
		t.Fatalf("receipt and saved accounting observation disagree: %+v, %+v", saved, headers.Reports)
	}

	remove := makeRequest(testsupport.UsageReportsDeleteV2Method, testsupport.UsageReportsDeleteV2Input{Id: saved.Id})
	losesReply(remove, "remove", fixtureCommandKey("original-lost-removal"))
	if remaining := pluginOutput[testsupport.UsageReportsListV2Output](r, list, ""); len(remaining.Reports) != 0 {
		t.Fatalf("lost deletion did not settle for %s: %+v", saved.Id, remaining)
	}
}

func TestUsageReportsSettlesCaptureInterruptedBeforePublication(t *testing.T) {
	source := usageReportsPackageWithBackendFixture(t, "usage-capture-interruption.ts")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	makeRequest := installedCapabilityRequests(t, installed, "usage-reports")
	list := makeRequest(testsupport.UsageReportsListV2Method, testsupport.UsageReportsListV2Input{})
	marker := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "interrupt-capture")
	reports := func() []*testsupport.UsageReportsHeader {
		t.Helper()
		return pluginOutput[testsupport.UsageReportsListV2Output](r, list, "").Reports
	}
	for _, scenario := range []struct {
		cutpoint string
		period   testsupport.UsageReportsCaptureV1InputPeriod
		code     string
	}{
		{"exit", "daily", "interrupted"},
		{"reject", "weekly", "accounting_unavailable"},
		{"cancel", "daily", "interrupted"},
	} {
		before := reports()
		if err := os.WriteFile(marker, []byte(scenario.cutpoint), 0o600); err != nil {
			t.Fatal(err)
		}
		request := makeRequest(testsupport.UsageReportsCaptureV1Method, testsupport.UsageReportsCaptureV1Input{Period: scenario.period})
		key := fixtureCommandKey("interrupted-" + scenario.cutpoint)
		if scenario.cutpoint == "exit" {
			if first := r.invoke(delivery.PluginsCall, request, key); first.Failure == nil {
				t.Fatalf("capture survived the loss of its backend: %+v", first.Value)
			}
			r = reopenPluginRuntime(t, r, &cfg)
			waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
		} else {
			first := r.pluginRefusal(request, key)
			if first.Code != scenario.code {
				t.Fatalf("%s: original refusal = %+v, want %s", scenario.cutpoint, first, scenario.code)
			}
		}
		recovered := r.pluginRefusal(request, key)
		if recovered.Code != scenario.code {
			t.Fatalf("%s: recovered refusal = %+v, want %s", scenario.cutpoint, recovered, scenario.code)
		}
		if after := reports(); after == nil || !reflect.DeepEqual(after, before) {
			t.Fatalf("%s: interrupted command changed the archive: %+v", scenario.cutpoint, after)
		}
		fresh := pluginOutput[testsupport.UsageReportsCaptureV1Output](r, request, fixtureCommandKey("fresh-"+scenario.cutpoint))
		if after := reports(); fresh.Id == "" || len(after) != len(before)+1 || after[0].Id != fresh.Id || !reflect.DeepEqual(after[1:], before) {
			t.Fatalf("%s: new capture did not add exactly one report: %+v", scenario.cutpoint, after)
		}
	}
}

func TestUsageReportsInstalledCaptureKeepsCoreFactsAcrossLaterWorkAndRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "usagereports"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	makeRequest := installedCapabilityRequests(t, installed, "usage-reports")
	list := makeRequest(testsupport.UsageReportsListV2Method, testsupport.UsageReportsListV2Input{})
	run := func(key string) {
		t.Helper()
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Accounting evidence"}}, fixtureCommandKey(key+"-session")).(*protocol.SessionInfo)
		r.runText(session.ID, "Produce one retained model attempt.", key)
	}
	run(fixtureCommandKey("before-capture"))
	capture := makeRequest(testsupport.UsageReportsCaptureV1Method, testsupport.UsageReportsCaptureV1Input{Period: "daily"})
	captured := r.mustPluginCall(capture, fixtureCommandKey("save-report"))
	var header testsupport.UsageReportsCaptureV1Output
	if err := json.Unmarshal([]byte(captured), &header); err != nil {
		t.Fatal(err)
	}
	get := makeRequest(testsupport.UsageReportsGetV2Method, testsupport.UsageReportsGetV2Input{Id: header.Id})
	original := r.mustPluginCall(get, "")
	var saved testsupport.UsageReportsGetV2Output
	if err := json.Unmarshal([]byte(original), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Summary == nil || saved.Summary.Totals == nil || saved.Summary.Totals.Coverage == nil || generatedInteger(t, saved.Summary.Totals.Coverage.Possible) == 0 || saved.Since == nil || saved.Summary.From == nil || saved.ObservedAt != saved.Summary.ObservedAt || *saved.Since != *saved.Summary.From {
		t.Fatalf("capture lost core evidence or range: %+v", saved)
	}
	run(fixtureCommandKey("after-capture"))
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	if restored := r.mustPluginCall(get, ""); restored != original {
		t.Fatalf("saved evidence changed after later work and restart: %s", restored)
	}
	if replay := r.mustPluginCall(capture, fixtureCommandKey("save-report")); replay != captured {
		t.Fatal("replay did not return the original capture identity")
	}
	remove := makeRequest(testsupport.UsageReportsDeleteV2Method, testsupport.UsageReportsDeleteV2Input{Id: header.Id})
	r.mustPluginCall(remove, fixtureCommandKey("remove-report"))
	if replay := r.mustPluginCall(capture, fixtureCommandKey("save-report")); replay != captured {
		t.Fatal("deletion changed the original capture receipt")
	}
	remaining := pluginOutput[testsupport.UsageReportsListV2Output](r, list, "")
	if remaining.Reports == nil || len(remaining.Reports) != 0 {
		t.Fatalf("capture replay recreated removed evidence: %+v", remaining)
	}
	current := r.must(delivery.UsageReport, protocol.UsageReportRequest{}, "").(*protocol.UsageReport)
	if uint64(current.Totals.Coverage.Possible) <= generatedInteger(t, saved.Summary.Totals.Coverage.Possible) {
		t.Fatal("archive deletion changed or replaced the core accounting ledger")
	}
}
