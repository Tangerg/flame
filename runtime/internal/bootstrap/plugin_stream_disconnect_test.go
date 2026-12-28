package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestInstalledStreamProcessExitRetainsOutputAndNeverRedispatchesOriginalCommand(t *testing.T) {
	for _, transport := range []string{"embedded", "http"} {
		t.Run(transport, func(t *testing.T) {
			checkInterruptedPluginStream(t, transport)
		})
	}
}

func checkInterruptedPluginStream(t *testing.T, transport string) {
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
	options := protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("original-stream")}
	var start *protocol.PluginStart
	var events iter.Seq2[protocol.PluginStreamEvent, error]
	if transport == "http" {
		discovery := r.must(delivery.RuntimeDescribe, struct{}{}, "").(*protocol.DiscoverResponse)
		remote := connectRunObserver(t, r.Instance, discovery.ServerInfo)
		start, events, err = remote.StreamPlugin(t.Context(), request, options)
	} else {
		first := r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, options)
		start, events, err = first.Stream[*protocol.PluginStart, protocol.PluginStreamEvent]("plugins.stream")
	}
	if err != nil {
		t.Fatalf("stream did not start: %v", err)
	}
	if start.InvocationTarget != request.InvocationTarget || start.Receipt == nil || start.Receipt.Source == nil || start.Receipt.Key != options.IdempotencyKey {
		t.Fatalf("stream admission: %+v", start)
	}
	receipt := start.Receipt.Clone()
	start.Receipt.Source.Release = "edited"
	start.Receipt.Key = fixtureCommandKey("different-command")
	chunks, finals := 0, 0
	for event, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case event.Chunk != nil:
			chunks++
			if finals != 0 || event.Chunk.Seq != "0" || string(event.Chunk.Data) != `"witnessed output"` {
				t.Fatalf("disconnect changed observed output: %+v", event)
			}
		case event.Result != nil:
			finals++
			d := event.Result.Decision
			if event.Result.Kind != "command" || d == nil || d.State != protocol.DecisionFailed || d.Failure == nil || d.Failure.Code != protocol.ErrOutcomeUnknown.Code() || d.Failure.Recovery != protocol.RecoverReview || len(d.Value) != 0 || !receipt.Equal(d.Receipt) {
				t.Fatalf("an interrupted command must keep its receipt and ask for a review: %+v", d)
			}
		}
	}
	if chunks != 1 || finals != 1 || starts.Load() != 1 {
		t.Fatalf("stream chunks=%d finals=%d starts=%d", chunks, finals, starts.Load())
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-interrupted"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(installed.ID), fixtureCommandKey("remove-interrupted"))
	evidence := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: receipt.Key}, "").(*protocol.CommandLookup)
	if evidence.State != "accepted" || evidence.Outcome != protocol.DecisionFailed || evidence.Receipt == nil || !receipt.Equal(*evidence.Receipt) || starts.Load() != 1 || receipts.Load() == 0 {
		t.Fatalf("the interrupted command changed its end: %+v, starts=%d receipts=%d", evidence, starts.Load(), receipts.Load())
	}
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
			request := installationCall(installed, "contributor", "example.records/read.v1", `{}`)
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
