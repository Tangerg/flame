package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

const (
	waitingChildBackendEnv     = "FLAME_TEST_WAITING_CHILD_BACKEND"
	waitingChildRecoveryKey    = "recover-waiting-child-cancel"
	waitingChildRecoveryReason = "finish without the child"
)

func openWaitingChildCrashRuntime(t *testing.T, model chat.Model) (*Instance, *delivery.Handler, *persistence.Bundle) {
	t.Helper()
	address := os.Getenv(waitingChildBackendEnv)
	if address == "" {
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
	pkg := poMCPPackage(t, echoPackage(t, relayBackend(name, address)))
	authorPluginPackage(t, pkg)
	installed := poMCPActivate(r, pkg)
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: name}
	r.poMCPTools(&server, continuationMCPToolReady)
	return host, api, stores
}

func TestAcceptedChildCancellationSurvivesLossOfItsCapturedDeployment(t *testing.T) {
	upstream := newReplacedBackend(t, "subtree-original-source", "replacement_subtree_probe")
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	runnerDir := disttest.TempDirectory(t)
	runner := testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)

	path := filepath.Join(t.TempDir(), "original-cancellation.json")
	output, err := runCrashHelper(t, "TestWaitingChildCancellationRecoveryHelper", waitingChildCutEnv+"="+waitingChildBeforeControl, waitingChildMarkerEnv+"="+path,
		waitingChildBackendEnv+"="+upstream.address, acceptedCrashMCPRunnerEnv+"="+runnerDir)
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

	upstream.replaced.Store(true)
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

// replacedBackend serves an installed backend that lists the continuation
// probe until replaced is set, and a different Tool afterwards.
type replacedBackend struct {
	address  string
	replaced atomic.Bool
}

func newReplacedBackend(t *testing.T, name, replacement string) *replacedBackend {
	t.Helper()
	fixture := new(replacedBackend)
	original, restored := echoUnit(t, name, acceptedCrashMCPTool), echoUnit(t, name, replacement)
	fixture.address = listenTestBackend(t, func(ctx context.Context, connection net.Conn) {
		unit := original
		if fixture.replaced.Load() {
			unit = restored
		}
		_ = backend.ServeChannel(ctx, connection, unit)
	})
	return fixture
}
