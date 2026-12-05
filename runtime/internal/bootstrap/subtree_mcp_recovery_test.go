package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/scope/core/chat"
)

const (
	waitingChildMCPEnv         = "FLAME_TEST_WAITING_CHILD_MCP_URL"
	waitingChildRecoveryKey    = "recover-waiting-child-cancel"
	waitingChildRecoveryReason = "finish without the child"
)

func openWaitingChildCrashRuntime(t *testing.T, model chat.Model) (*Instance, *delivery.Handler, *persistence.Bundle) {
	t.Helper()
	upstream := os.Getenv(waitingChildMCPEnv)
	if upstream == "" {
		return openProtocolRuntimeWithStores(t, model)
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), os.Getenv(acceptedCrashMCPRunnerEnv))
	cfg := protocolRuntimeConfigWithRunner(t, stores, model, runner)
	host, api := buildProtocolRuntime(t, cfg, home)
	r := &poMCPRuntime{t: t, Instance: host, api: api}
	const name = "subtree-original-source"
	pkg := poMCPPackage(t, map[string]string{
		"plugin.json": poMCPManifest,
		"mcp.json":    `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{"` + name + `":` + testMCPServerJSON(t, upstream) + `}}`,
	})
	authorPluginPackage(t, pkg)
	installed := poMCPActivate(r, pkg)
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: name}
	r.poMCPTools(&server, continuationMCPToolReady)
	return host, api, stores
}

func TestAcceptedChildCancellationSurvivesLossOfItsCapturedDeployment(t *testing.T) {
	upstream := newHeldMCPReconnect(t, "replacement_subtree_probe")
	defer upstream.release()
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	runnerDir := disttest.TempDirectory(t)
	runner := testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)

	path := filepath.Join(t.TempDir(), "original-cancellation.json")
	crashCtx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	child := exec.CommandContext(crashCtx, os.Args[0], "-test.run=^TestWaitingChildCancellationRecoveryHelper$")
	child.Env = testsupport.CrashHelperEnvironment(t, waitingChildCutEnv+"="+waitingChildBeforeControl, waitingChildMarkerEnv+"="+path,
		waitingChildMCPEnv+"="+upstream.url, acceptedCrashMCPRunnerEnv+"="+runnerDir)
	output, err := child.CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != commandCrashExit {
		t.Fatalf("cancellation did not commit before the native control: %v\n%s", err, output)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER waiting_child_cancel_crash")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var marker waitingChildCancellationMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		t.Fatal(err)
	}

	upstream.cold.Store(true)
	upstream.release()
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	cfg := protocolRuntimeConfigWithRunner(t, stores, singleWaitingChildModel(nil, nil), runner)
	host, api := buildProtocolRuntime(t, cfg, home)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := delivery.WithRequestMeta(t.Context(), waitingChildCancellationMeta())
	parent, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: marker.RootID})
	if err != nil || parent.Outcome == nil || parent.Outcome.Type != runoutcome.Lost {
		t.Fatalf("parent without its original deployment: %+v, %v", parent, err)
	}
	canceled, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: marker.ChildID})
	if err != nil || canceled.Outcome == nil || canceled.Outcome.Type != runoutcome.Canceled || canceled.Outcome.Detail != waitingChildRecoveryReason {
		t.Fatalf("the committed child cancellation changed: %+v, %v", canceled, err)
	}
	request := protocol.CancelRunRequest{RunID: marker.ChildID, Reason: waitingChildRecoveryReason}
	options := protocol.CallMetadata{RequestMeta: waitingChildCancellationMeta(), IdempotencyKey: waitingChildRecoveryKey}
	replayed, err := host.Endpoint().Call[protocol.CancelRunRequest, *protocol.CancelRunResponse](ctx, delivery.RunsCancel, request, options)
	if err != nil || replayed.Type != protocol.CancelRunChild || replayed.RootRun == nil || replayed.RootRun.ID != marker.RootID ||
		replayed.RootRun.ActiveSegmentID != marker.SegmentID || replayed.RootRun.Status != protocol.RunStatusRunning ||
		replayed.Run.ID != marker.ChildID || replayed.Run.Outcome == nil || replayed.Run.Outcome.Type != runoutcome.Canceled {
		t.Fatalf("cancellation replay changed the original acknowledgement: %+v, %v", replayed, err)
	}
}
