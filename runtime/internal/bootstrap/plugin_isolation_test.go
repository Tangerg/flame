package bootstrap

import (
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/backendfixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestIsolatedPluginKeepsTheSameBoundaryAcrossReleaseChangesAndRestart(t *testing.T) {
	t.Setenv(backendfixture.HostEnvironment, "private")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	contract, methods, err := backendfixture.IsolationContract()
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
			"io.github.tangerg.flame/declaration.json": `{"protocol":"io.github.tangerg.flame/plugin/1",` + profile + `"managedBackends":[{"id":"inspect","runtime":"native","entry":"` + fixturePluginEntry + `","args":["isolation","--fixture"]}],"contributions":[{"id":"` + backendfixture.IsolationExport + `","server":"inspect","contract":"io.github.tangerg.flame/inspect.json"}]}`,
			"io.github.tangerg.flame/inspect.json":     contract.Identity().String(),
			"input.txt":                                "fixture",
		})
		authorPluginPackage(t, directory)
		return directory
	}

	ordinary := source("1.1.0", false)
	install := protocol.InstallPluginRequest{Source: ordinary, Isolated: true}
	r.mustFail(delivery.PluginsInstall, install, "reject-trusted-source", protocol.ErrInvalidParams)
	install.Source = source("1.0.0", true)
	receipt := r.must(delivery.PluginsInstall, install, "isolate").(*protocol.PluginReleaseRef)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: receipt.InstallationID, Enabled: true}, "enable-isolate")
	r.mustFail(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: receipt.InstallationID, Source: ordinary}, "reject-weaker-release", protocol.ErrInvalidParams)

	r = reopenPluginRuntime(t, r, &cfg)
	installation := r.pluginInstallation(receipt.InstallationID)
	if !installation.Selected.Isolated || installation.Selected.Digest != receipt.Digest {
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
	makeRequest := installedCapabilityRequests(t, installation, backendfixture.IsolationExport, contract.Identity().String())
	request := makeRequest(methods.Inspect.Method().Name(), backendfixture.IsolationProbe{Outside: outside, Network: listener.Addr().String()})
	if goruntime.GOOS != "darwin" {
		unavailable := installation.Realization.UnavailableBackends
		if len(unavailable) != 1 || unavailable[0] != "inspect" {
			t.Fatalf("catalog lost the unavailable backend: %v", unavailable)
		}
		r.mustFail(delivery.PluginsCall, request, "", protocol.ErrPluginUnavailable)
		return
	}
	observed := pluginOutput[backendfixture.IsolationResult](r, request, "")
	if !observed.ReleaseRead || !observed.ReleaseReadOnly || !observed.PrivateWritable || !observed.OutsideDenied ||
		!observed.NetworkDenied || !observed.ProcessDenied || !observed.EnvironmentSafe || !observed.NoHostCallback || observed.Revision != 0 {
		t.Fatalf("kernel isolation observations: %+v", observed)
	}
	if body, err := os.ReadFile(outside); err != nil || string(body) != "outside" {
		t.Fatalf("host file changed: %q, %v", body, err)
	}
	write := makeRequest(methods.Write.Method().Name(), backendfixture.IsolationWrite{LoseReply: true})
	const originalWrite = "isolated-write-lost-reply"
	lost := r.invoke(delivery.PluginsCall, write, originalWrite)
	if reply, ok := lost.Value.(*protocol.CallPluginResponse); lost.Failure == nil && (!ok || reply.Failure == nil) {
		t.Fatal("the isolated backend returned the deliberately lost acknowledgement")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	if recovered := r.mustPluginCall(write, originalWrite); recovered != "1" {
		t.Fatalf("the original isolated write receipt was lost: %+v", recovered)
	}
	if retained := pluginOutput[backendfixture.IsolationResult](r, request, ""); retained.Revision != 1 {
		t.Fatalf("replaying the original write advanced the private revision again: %+v", retained)
	}
	nextWrite := makeRequest(methods.Write.Method().Name(), backendfixture.IsolationWrite{})
	if next := r.mustPluginCall(nextWrite, "isolated-new-write"); next != "2" {
		t.Fatalf("the next isolated command did not advance the private revision: %+v", next)
	}
}
