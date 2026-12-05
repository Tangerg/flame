package bootstrap

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
)

func TestManualScheduleDoesNotCaptureWorkWithoutItsRuntimeStore(t *testing.T) {
	source := filepath.Join(disttest.TempDirectory(t), "schedules-manual")
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, "schedules"))); err != nil {
		t.Fatal(err)
	}
	declaration := filepath.Join(source, "io.github.tangerg.flame", "declaration.json")
	content, err := os.ReadFile(declaration)
	if err != nil {
		t.Fatal(err)
	}
	background := []byte("\"background\": true")
	if bytes.Count(content, background) != 1 {
		t.Fatal("the Schedules release has no unique background contribution")
	}
	if err := os.WriteFile(declaration, bytes.Replace(content, background, []byte("\"background\": false"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)

	cfg := testRuntimeConfig(t)
	var unavailable atomic.Bool
	var withheld atomic.Int64
	method := runtimehttp.Contract().Headers.Method
	r := poMCPOpenWithCallbackRPC(t, cfg, func(rpc http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			if unavailable.Load() && request.Header.Get(method) == "runtime.discover" {
				withheld.Add(1)
				http.Error(w, "Runtime discovery is unavailable", http.StatusServiceUnavailable)
				return
			}
			rpc.ServeHTTP(w, request)
		})
	})
	installed := poMCPActivate(r, source)
	server := &protocol.MCPServerID{
		Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID},
		Name:   "schedules",
	}
	r.poMCPTools(server, scheduleToolsReady)
	definition := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesDraft{
		Title: "Manual schedule", Instructions: "Run once in the verified Runtime.",
		Cron: "0 * * * *", TimeZone: "UTC",
	}), "create-manual-schedule")
	request := scheduleRunRequest(r, definition.Id)

	unavailable.Store(true)
	command := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{
		IdempotencyKey: "trigger-without-runtime-discovery",
		RequestMeta:    protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	if withheld.Load() != 1 || command.Failure == nil && command.Value.(*protocol.CallPluginResponse).Failure == nil {
		t.Fatalf("manual dispatch accepted without Runtime discovery: calls=%d result=%+v", withheld.Load(), command)
	}

	db, err := persistencefixture.OpenExistingSQL(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var captured, bound int
	if err := db.QueryRowContext(t.Context(), "SELECT (SELECT COUNT(*) FROM manual_firings), (SELECT COUNT(*) FROM runtime_target)").Scan(&captured, &bound); err != nil {
		t.Fatal(err)
	}
	if captured != 0 || bound != 0 {
		t.Fatalf("unverified Runtime left captured work or a binding: captures=%d bindings=%d", captured, bound)
	}

	unavailable.Store(false)
	accepted := readScheduleRun(r, request, "trigger-with-verified-runtime")
	var namespace, runID string
	if err := db.QueryRowContext(t.Context(), "SELECT namespace, run_id FROM runtime_target CROSS JOIN manual_firings").Scan(&namespace, &runID); err != nil {
		t.Fatal(err)
	}
	if namespace != cfg.stores.Idempotency.Namespace().String() || runID != accepted.RunId {
		t.Fatalf("capture disagrees with its accepted Run: namespace=%q run=%q receipt=%+v", namespace, runID, accepted)
	}
}
