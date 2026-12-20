package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestInstalledStreamProcessExitRetainsOutputAndNeverRedispatchesOriginalCommand(t *testing.T) {
	binary := fixturePath("call-contributor")
	output, err := exec.CommandContext(t.Context(), binary, "describe-stream-drop", "").CombinedOutput()
	if err != nil {
		t.Fatalf("describe public stream contract: %s, %v", output, err)
	}
	contract, err := plugincontract.ParseCapability(output)
	if err != nil {
		t.Fatal(err)
	}
	var starts, receipts atomic.Int32
	trace := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var event struct {
			Phase string `json:"phase"`
		}
		if err := json.UnmarshalRead(request.Body, &event); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch event.Phase {
		case "started":
			starts.Add(1)
		case "receipt":
			receipts.Add(1)
		default:
			t.Errorf("unknown stream evidence: %s", event.Phase)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer trace.Close()
	r := poMCPOpen(t, testRuntimeConfig(t))
	defer r.close()
	installed := installCallContributor(t, r, binary, "stream-drop", trace.URL, contract)
	request := installationCall(installed, "contributor", contract.Descriptor().Methods[0].Name, `{}`)
	keyless := r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, protocol.CommandOptions{})
	if keyless.Events != nil || !errors.Is(keyless.Failure, protocol.ErrInvalidParams) || starts.Load() != 0 {
		t.Fatalf("opened a command stream without its caller identity: %+v, starts=%d", keyless, starts.Load())
	}
	invoke := func() protocol.OperationResult {
		return r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("original-stream")})
	}
	first := invoke()
	if first.Failure != nil {
		t.Fatalf("stream did not start: %v", first.Failure)
	}

	start := first.Value.(*protocol.PluginStart)
	if start.InvocationTarget != request.InvocationTarget || start.Receipt == nil || start.Receipt.Key != fixtureCommandKey("original-stream") {
		t.Fatalf("stream admission: %+v", start)
	}
	chunks, finals := 0, 0
	for raw, err := range first.Events {
		if err != nil {
			t.Fatal(err)
		}
		event := raw.(protocol.PluginStreamEvent)
		switch {
		case event.Chunk != nil:
			chunks++
			if finals != 0 || event.Chunk.Seq != "0" || string(event.Chunk.Data) != `"witnessed output"` {
				t.Fatalf("disconnect changed observed output: %+v", event)
			}
		case event.Result != nil:
			finals++
			d := event.Result.Decision
			if event.Result.Kind != "command" || d == nil || d.State != protocol.DecisionUnconfirmed || d.Failure == nil || d.Failure.Code != protocol.ErrDispatchUnconfirmed.Error() || d.Failure.Recovery != protocol.RecoverLookup || len(d.Value) != 0 || !reflect.DeepEqual(start.Receipt, &d.Receipt) {
				t.Fatalf("process exit must retain the original receipt and require verification: %+v", d)
			}
		}
	}
	if chunks != 1 || finals != 1 || starts.Load() != 1 {
		t.Fatalf("stream chunks=%d finals=%d starts=%d", chunks, finals, starts.Load())
	}
	refused := r.Endpoint().Invoke(t.Context(), delivery.PluginsUninstall, r.uninstall(installed.ID), protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("uninstall-unknown")})
	if !errors.Is(refused.Failure, protocol.ErrEffectUnresolved) {
		t.Fatalf("unknown original command released its source dependency: %v", refused.Failure)
	}
	server := installedServerKey(installed.ID, "contributor")
	r.must(delivery.MCPServersReconnect, r.serverTarget(server), "reconnect-original-source")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)

	evidence := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: start.Receipt.Key}, "").(*protocol.CommandLookup)
	unknown := evidence.State == "accepted" && evidence.Outcome == "unconfirmed" && reflect.DeepEqual(evidence.Receipt, start.Receipt)
	if !unknown || starts.Load() != 1 || receipts.Load() == 0 {
		t.Fatalf("original unknown stream was resubmitted or settled: unknown=%v starts=%d receipts=%d", unknown, starts.Load(), receipts.Load())
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("stop-unconfirmed"))
	r.mustFail(delivery.PluginsUninstall, r.uninstall(installed.ID), "remove-disabled-unconfirmed", protocol.ErrEffectUnresolved)
}

func TestInstalledQueryReleasesPluginOnAbandonmentAndBeforeResult(t *testing.T) {
	binary := fixturePath("stream-query")
	output, err := exec.CommandContext(t.Context(), binary, "describe").Output()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.ParseCapability(output)
	if err != nil {
		t.Fatal(err)
	}
	for _, stop := range []string{"chunk", "result"} {
		t.Run(string(stop), func(t *testing.T) {
			r := poMCPOpen(t, testRuntimeConfig(t))
			defer r.close()
			installed := installCallContributor(t, r, binary, "stream-query", "", contract)
			request := installationCall(installed, "contributor", contract.Descriptor().Methods[0].Name, `{}`)
			stream := r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, protocol.CommandOptions{})
			if stream.Failure != nil {
				t.Fatal(stream.Failure)
			}
			uninstall := func() {
				r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-stream"))
				r.must(delivery.PluginsUninstall, r.retiredInstallation(installed.ID), fixtureCommandKey("uninstall-stream"))
			}
			var observed bool
			for raw, err := range stream.Events {
				if err != nil {
					t.Fatal(err)
				}
				if event := raw.(protocol.PluginStreamEvent); stop == "chunk" && event.Chunk != nil || stop == "result" && event.Result != nil && event.Result.Kind == "query" && event.Result.Value != nil {
					observed = true
					if stop == "result" {
						uninstall()
						return
					}
					break
				}
			}
			if !observed {
				t.Fatalf("query ended without %s", stop)
			}
			uninstall()
		})
	}
}
