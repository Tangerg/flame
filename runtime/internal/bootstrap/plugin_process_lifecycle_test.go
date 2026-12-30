//go:build darwin || linux

package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
)

func TestPluginShutdownReleasesOriginalBackendAfterRunnerReturns(t *testing.T) {
	source := poMCPPackage(t, backendPackage(t, echoBackend(t, "record")))
	authorPluginPackage(t, source)
	runnerDir := disttest.TempDirectory(t)
	cfg := testRuntimeConfigAt(t, disttest.TempDirectory(t), runnerDir)
	daemon := cfg.processRunner
	runtime := buildPluginProtocolRuntime(t, cfg)
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil && !errors.Is(err, frame.ErrProcessUnavailable) {
			t.Error(err)
		}
	})
	framework := runtime.framework
	installed := poMCPActivate(runtime, source)
	runtime.awaitTools(installed.ID, onlyTool("record"))

	use, instanceID := runtime.reserveConnectedBackend(installed.ID)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	defer func() {
		if _, err := use.Close(ctx); err != nil {
			t.Errorf("release the reserved backend use: %v", err)
		}
	}()
	if current := framework.Observations(); !slices.ContainsFunc(current, func(instance framehost.InstanceObservation) bool { return instance.ID == instanceID }) {
		t.Fatalf("reserved use did not retain the connected backend: %+v", current)
	}
	original, err := daemon.Identity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(runnerDir, "control.sock")
	parked := filepath.Join(runnerDir, "original.sock")
	if err := os.Rename(socket, parked); err != nil {
		t.Fatal(err)
	}
	restore := sync.OnceValue(func() error { return os.Rename(parked, socket) })
	defer func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	}()
	ownerDone := make(chan error, 1)
	go func() { ownerDone <- runtime.Close() }()
	// Keep the original runner unavailable past the former implicit Close deadline.
	observation, stopObservation := context.WithTimeout(ctx, 11*time.Second)
	defer stopObservation()
	if err := runtime.Shutdown(observation); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown observer while original runner was unreachable: %v", err)
	}
	select {
	case err := <-ownerDone:
		t.Fatalf("Runtime.Close returned before the original runner released its process: %v", err)
	default:
	}
	pending, err := cfg.stores.Frame().Attempt(ctx, instanceID)
	if err != nil || pending.State() != framehost.AttemptApproved {
		t.Fatalf("unproved exit lost original protection: %+v, %v", pending, err)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	online, err := daemon.Identity(ctx)
	if err != nil || online != original {
		t.Fatalf("runner identity changed: %+v, %v", online, err)
	}
	if err := framework.WaitInstanceRetired(ctx, instanceID); err != nil {
		t.Fatalf("retire original plugin backend: %v", err)
	}
	records, err := cfg.stores.Frame().Attempts(ctx)
	if err != nil || len(records) != 1 || records[0].Attempt.ID != pending.Attempt.ID || records[0].State() != framehost.AttemptReleased || !records[0].ExitProven() {
		t.Fatalf("launch attempts = %+v, %v; want the original backend with its exit proof", records, err)
	}
	select {
	case err := <-ownerDone:
		if !errors.Is(err, frame.ErrProcessUnavailable) || errors.Is(err, frame.ErrUnconfirmedRelease) {
			t.Fatalf("owner close after the process was released: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := runtime.Shutdown(ctx); !errors.Is(err, frame.ErrProcessUnavailable) || errors.Is(err, frame.ErrUnconfirmedRelease) {
		t.Fatalf("settled shutdown must preserve its original runner diagnostic: %v", err)
	}
}

func TestBlockedStdioPluginReleasesProcessOnShutdownDisableAndFailedStart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	marker := filepath.Join(t.TempDir(), "pid")
	source := poMCPPackage(t, backendPackage(t, fixtureBackend{Runtime: "native", Entry: fixturePluginEntry, Args: []string{"blocked", marker}}))
	authorPluginPackage(t, source)
	first := poMCPOpen(t, cfg)
	installed := poMCPActivate(first, source)
	if installed.Details.Backend == nil {
		t.Fatalf("stdio fixture was not admitted: %+v", installed.Selected)
	}
	firstPID := waitPluginPID(t, marker, 0, lifecycleWaitBudget(t))
	first.close()
	reopenTestStores(t, &cfg)
	assertPluginExited(t, firstPID, time.Now().Add(lifecycleWaitBudget(t)))
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	host, err := assemble(ctx, cfg, newRuntimeLifetime(t.Context(), cfg.resources), buildToolEnvironment)
	if err != nil {
		t.Fatalf("blocked stdio prevented construction: %v", err)
	}
	defer func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	}()
	api := bindTestEndpoint(t, host)
	restarted := &poMCPRuntime{t: t, Instance: host, api: api}
	defer restarted.close()
	restartedPID := waitPluginPID(t, marker, firstPID, lifecycleWaitBudget(t))
	restarted.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "")
	restarted.must(delivery.PluginsSetEnablement, restarted.enablement(installed.ID, false), fixtureCommandKey("disable"))
	assertPluginExited(t, restartedPID, time.Now().Add(lifecycleWaitBudget(t)))

	restarted.must(delivery.PluginsSetEnablement, restarted.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	stalledPID := waitPluginPID(t, marker, restartedPID, lifecycleWaitBudget(t))
	restarted.awaitBackend(installed.ID, protocol.BackendFailed)
	assertPluginExited(t, stalledPID, time.Now().Add(lifecycleWaitBudget(t)))
}

func waitPluginPID(t *testing.T, path string, previous int, wait time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		body, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(body)))
		if err == nil && pid > 0 && pid != previous {
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatal("plugin process did not start")
		}
		time.Sleep(time.Millisecond)
	}
}

func assertPluginExited(t *testing.T, pid int, deadline time.Time) {
	t.Helper()
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("plugin process %d survived retirement", pid)
		}
		time.Sleep(time.Millisecond)
	}
}
