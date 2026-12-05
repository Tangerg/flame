package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/mcpfixture"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestIsolatedPluginKeepsTheSameBoundaryAcrossReleaseChangesAndRestart(t *testing.T) {
	t.Setenv(mcpfixture.HostEnvironment, "private")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	contract, methods, err := mcpfixture.IsolationContract()
	if err != nil {
		t.Fatal(err)
	}
	source := func(version string, isolated bool) string {
		profile := ""
		if isolated {
			profile = `"isolated": true,`
		}
		directory := poMCPPackage(t, map[string]string{
			"plugin.json": `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"isolation-probe","version":"` + version + `","extensions":{"io.github.tangerg.flame":{"declaration":"io.github.tangerg.flame/declaration.json"}}}`,
			"mcp.json":    `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{"inspect":{"type":"stdio","command":"` + fixturePluginCommand + `","args":["isolation","--fixture"]}}}`,
			"io.github.tangerg.flame/declaration.json": `{"protocol":"io.github.tangerg.flame/plugin/1",` + profile + `"contributions":[{"id":"inspect","server":"inspect","export":"` + mcpfixture.IsolationExport + `","contract":"io.github.tangerg.flame/inspect.json"}]}`,
			"io.github.tangerg.flame/inspect.json":     contract.Identity().String(),
			"input.txt":                                "fixture",
		})
		authorPluginPackage(t, directory)
		return directory
	}

	ordinary := source("1.1.0", false)
	install := protocol.InstallPluginRequest{Source: ordinary, Isolated: true}
	assertRefusal := func(method delivery.Name, input any, key string, want error) {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), method, input, protocol.CallMetadata{
			RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: key,
		})
		if !errors.Is(result.Failure, want) {
			t.Fatalf("%s failure = %v, want %v", method, result.Failure, want)
		}
	}
	assertRefusal(delivery.PluginsInstall, install, "reject-trusted-source", protocol.ErrInvalidParams)
	install.Source = source("1.0.0", true)
	receipt := r.must(delivery.PluginsInstall, install, "isolate").(*protocol.PluginReleaseRef)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: receipt.InstallationID, Enabled: true}, "enable-isolate")
	assertRefusal(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: receipt.InstallationID, Source: ordinary}, "reject-weaker-release", protocol.ErrInvalidParams)

	r = reopenPluginRuntime(t, r, &cfg)
	if installation := r.pluginInstallation(receipt.InstallationID); !installation.Selected.Isolated || installation.Selected.Digest != receipt.Digest {
		t.Fatalf("reopened release lost its isolation: %+v", installation.Selected)
	}
	requireDisconnectedBackend(t, r, receipt.InstallationID)
	outside := filepath.Join(t.TempDir(), "sentinel")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	input, err := json.Marshal(mcpfixture.IsolationProbe{Outside: outside, Network: listener.Addr().String()})
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: receipt.InstallationID, Digest: receipt.Digest, Contribution: "inspect",
			Contract: contract.Identity().String(), Method: methods.Inspect.Name(),
			Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: receipt.InstallationID},
		},
		Input: string(input),
	}
	if goruntime.GOOS != "darwin" {
		unavailable := r.pluginInstallation(receipt.InstallationID).Realization.UnavailableBackends
		if len(unavailable) != 1 || unavailable[0] != "inspect" {
			t.Fatalf("catalog lost the unavailable backend: %v", unavailable)
		}
		assertRefusal(delivery.PluginsCall, request, "", protocol.ErrPluginUnavailable)
		return
	}
	inspect := func() mcpfixture.IsolationResult {
		t.Helper()
		result := r.must(delivery.PluginsCall, request, "").(*protocol.CallPluginResponse)
		var observed mcpfixture.IsolationResult
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		if err := json.Unmarshal([]byte(result.Output), &observed); err != nil {
			t.Fatal(err)
		}
		return observed
	}
	observed := inspect()
	if !observed.ReleaseRead || !observed.ReleaseReadOnly || !observed.PrivateWritable || !observed.OutsideDenied ||
		!observed.NetworkDenied || !observed.ProcessDenied || !observed.EnvironmentSafe || !observed.NoHostCallback || observed.Revision != 0 {
		t.Fatalf("kernel isolation observations: %+v", observed)
	}
	if body, err := os.ReadFile(outside); err != nil || string(body) != "outside" {
		t.Fatalf("host file changed: %q, %v", body, err)
	}
	write := request
	write.Route.Method = methods.Write.Name()
	write.Input = `{"loseReply":true}`
	const originalWrite = "isolated-write-lost-reply"
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, write, protocol.CallMetadata{
		RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: originalWrite,
	})
	if reply, ok := lost.Value.(*protocol.CallPluginResponse); lost.Failure == nil && (!ok || reply.Failure == nil) {
		t.Fatal("the isolated backend returned the deliberately lost acknowledgement")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	if recovered := r.must(delivery.PluginsCall, write, originalWrite).(*protocol.CallPluginResponse); recovered.Failure != nil || recovered.Output != "1" {
		t.Fatalf("the original isolated write receipt was lost: %+v", recovered)
	}
	if retained := inspect(); retained.Revision != 1 {
		t.Fatalf("replaying the original write advanced the private revision again: %+v", retained)
	}
	write.Input = `{}`
	if next := r.must(delivery.PluginsCall, write, "isolated-new-write").(*protocol.CallPluginResponse); next.Failure != nil || next.Output != "2" {
		t.Fatalf("the next isolated command did not advance the private revision: %+v", next)
	}
}
