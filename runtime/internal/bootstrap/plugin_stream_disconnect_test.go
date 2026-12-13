package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestInstalledStreamProcessExitRetainsOutputAndNeverRedispatchesOriginalCommand(t *testing.T) {
	binary := buildCallContributor(t)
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
	request := protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID,
			Digest:         installed.Selected.Digest,
			Contribution:   "contributor",
			Contract:       contract.Identity().String(),
			Method:         contract.Descriptor().Methods[0].Name,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: `{}`,
	}
	keyless := r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, protocol.CallMetadata{})
	if keyless.Events != nil || !errors.Is(keyless.Failure, protocol.ErrInvalidParams) || starts.Load() != 0 {
		t.Fatalf("opened a command stream without its caller identity: %+v, starts=%d", keyless, starts.Load())
	}
	invoke := func() protocol.OperationResult {
		return r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, protocol.CallMetadata{IdempotencyKey: "original-stream", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	}
	first := invoke()
	if first.Failure != nil {
		t.Fatalf("stream did not start: %v", first.Failure)
	}
	chunks, finals, failures := 0, 0, 0
	for raw, err := range first.Events {
		if err != nil {
			failures++
			continue
		}
		event := raw.(protocol.PluginStreamEvent)
		switch event.Kind {
		case protocol.PluginStreamChunk:
			chunks++
			if event.Value != `"witnessed output"` {
				t.Fatalf("disconnect changed observed output: %+v", event)
			}
		case protocol.PluginStreamResult:
			finals++
		case protocol.PluginStreamFailure:
			t.Fatalf("process exit became a definite business refusal: %+v", event)
		}
	}
	if chunks != 1 || finals != 0 || failures != 1 || starts.Load() != 1 {
		t.Fatalf("process exit replayed or completed output: chunks=%d finals=%d failures=%d starts=%d", chunks, finals, failures, starts.Load())
	}
	refused := r.Endpoint().Invoke(t.Context(), delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, protocol.CallMetadata{IdempotencyKey: "uninstall-unknown", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if !errors.Is(refused.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("unknown original command released its source dependency: %v", refused.Failure)
	}
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "contributor"}
	r.must(delivery.MCPServersReconnect, protocol.MCPServerRequest{Server: server}, "reconnect-original-source")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	retry := invoke()
	unknown := retry.Failure != nil
	if retry.Events != nil {
		for value, err := range retry.Events {
			if err != nil {
				unknown = true
				continue
			}
			t.Fatalf("missing original receipt replayed or synthesized stream evidence: %+v", value)
		}
	}
	if !unknown || starts.Load() != 1 || receipts.Load() == 0 {
		t.Fatalf("original unknown stream was resubmitted or settled: unknown=%v starts=%d receipts=%d", unknown, starts.Load(), receipts.Load())
	}
}

func TestInstalledQueryReleasesPluginOnAbandonmentAndBeforeResult(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "stream-query")
	if output, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./testdata/stream-query").CombinedOutput(); err != nil {
		t.Fatalf("build query contributor: %s, %v", output, err)
	}
	output, err := exec.CommandContext(t.Context(), binary, "describe").Output()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.ParseCapability(output)
	if err != nil {
		t.Fatal(err)
	}
	for _, stop := range []protocol.PluginStreamKind{protocol.PluginStreamChunk, protocol.PluginStreamResult} {
		t.Run(string(stop), func(t *testing.T) {
			r := poMCPOpen(t, testRuntimeConfig(t))
			defer r.close()
			installed := installCallContributor(t, r, binary, "stream-query", "", contract)
			request := protocol.CallPluginRequest{
				Route: protocol.PluginCallRoute{
					InstallationID: installed.ID,
					Digest:         installed.Selected.Digest,
					Contribution:   "contributor",
					Contract:       contract.Identity().String(),
					Method:         contract.Descriptor().Methods[0].Name,
					Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
				},
				Input: `{}`,
			}
			stream := r.Endpoint().Invoke(t.Context(), delivery.PluginsStream, request, protocol.CallMetadata{})
			if stream.Failure != nil {
				t.Fatal(stream.Failure)
			}
			uninstall := func() {
				r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-stream")
			}
			var observed bool
			for raw, err := range stream.Events {
				if err != nil {
					t.Fatal(err)
				}
				if event := raw.(protocol.PluginStreamEvent); event.Kind == stop {
					observed = true
					if stop == protocol.PluginStreamResult {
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
