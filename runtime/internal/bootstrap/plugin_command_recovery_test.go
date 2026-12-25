package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Losing a message between Runtime and a plugin changes nothing about what the
// command did, and every later reader learns the same end.
func TestPluginCommandEndsOnceWhenAMessageIsLost(t *testing.T) {
	for _, test := range []struct {
		lost  string
		facts int
	}{{"request", 0}, {"response", 1}} {
		t.Run(test.lost, func(t *testing.T) {
			source, evidence := probeFirstParty(t, "memory", messageFault{method: testsupport.MemoryAddV3Method, mode: test.lost})
			cfg := testRuntimeConfig(t)
			r := poMCPOpen(t, cfg)
			installed := poMCPActivate(r, source)
			server := new(installedServerKey(installed.ID, "memory"))
			r.poMCPTools(server, memoryToolsReady)
			request := memoryAddRequest(r, installed.ID, testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeUser, Content: "remember this once"})
			first := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("remember"))
			if _, err := os.Stat(evidence); err != nil {
				t.Fatalf("the probe lost no message: %v", err)
			}
			if refused := errors.Is(first.Failure, protocol.ErrPluginRefused); refused != (test.facts == 0) || !refused && first.Failure != nil {
				t.Fatalf("the lost %s left the command undecided: %+v, %v", test.lost, first.Value, first.Failure)
			}
			problem := func(result protocol.OperationResult) (data protocol.FailureData) {
				if result.Failure != nil {
					data = result.Failure.Problem()
				}
				return data
			}
			repeat := func(when string) {
				t.Helper()
				again := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("remember"))
				if !reflect.DeepEqual(problem(again), problem(first)) || !reflect.DeepEqual(again.Value, first.Value) {
					t.Fatalf("the command ended differently %s: %+v, %v", when, again.Value, again.Failure)
				}
				if page := readMemoryPage(r, installed.ID, testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser}); len(page.Rows) != test.facts {
					t.Fatalf("the plugin holds %d facts %s, want %d", len(page.Rows), when, test.facts)
				}
			}
			repeat("when it was repeated")
			stageCommandReplacement(t, r, installed, source)
			r.must(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), fixtureCommandKey("update"))
			r.poMCPTools(server, memoryToolsReady)
			repeat("after an update")
			r = reopenPluginRuntime(t, r, &cfg)
			r.poMCPTools(server, memoryToolsReady)
			repeat("after a restart")
		})
	}
}

// Runtime can stop before it records how a command ended. Its own record then
// proves only that the command was sent, and the plugin tells the rest.
func TestRuntimeAsksThePluginHowAnEarlierCommandEnded(t *testing.T) {
	const key = "remember-before-the-crash"
	open := func(t *testing.T) (*poMCPRuntime, *installedFixture, *assemblyConfig, protocol.CallPluginRequest) {
		cfg := testRuntimeConfig(t)
		r := poMCPOpen(t, cfg)
		installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
		r.poMCPTools(new(installedServerKey(installed.ID, "memory")), memoryToolsReady)
		request := memoryAddRequest(r, installed.ID, testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeUser, Content: "remember this once"})
		questionCrashDatabase(t, cfg.stores.DataDirectory, `CREATE TRIGGER lose_the_end BEFORE UPDATE OF phase ON plugin_commands BEGIN SELECT RAISE(ABORT, 'the end was not recorded'); END`)
		r.mustFail(delivery.PluginsCall, request, key, protocol.ErrDispatchUnconfirmed)
		questionCrashDatabase(t, cfg.stores.DataDirectory, `DROP TRIGGER lose_the_end`)
		return r, installed, &cfg, request
	}
	lookup := func(r *poMCPRuntime) *protocol.CommandLookup {
		r.t.Helper()
		found := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
		if found.Receipt == nil || found.Receipt.Source == nil || found.Receipt.Operation != testsupport.MemoryAddV3Method {
			r.t.Fatalf("the command lost its receipt: %+v", found)
		}
		return found
	}
	remembered := func(r *poMCPRuntime, request protocol.CallPluginRequest) {
		r.t.Helper()
		found := lookup(r)
		if found.Outcome != protocol.DecisionDone || found.Decision == nil || found.Receipt.Source.Release != request.Source.Release {
			r.t.Fatalf("the plugin did not tell how the command ended: %+v", found)
		}
		page := readMemoryPage(r, request.Source.InstallationID, testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser})
		if len(page.Rows) != 1 || generatedJSON(r.t, page.Rows[0]) != generatedJSON(r.t, mustMemoryAdd(r, request, key)) {
			r.t.Fatalf("the command did not take effect once: %+v", page.Rows)
		}
	}
	t.Run("an updated plugin", func(t *testing.T) {
		r, installed, cfg, request := open(t)
		stageCommandReplacement(t, r, installed, filepath.Join(firstPartyPackages, "memory"))
		r.must(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), fixtureCommandKey("update"))
		r = reopenPluginRuntime(t, r, cfg)
		r.poMCPTools(new(installedServerKey(installed.ID, "memory")), memoryToolsReady)
		remembered(r, request)
	})
	t.Run("a disabled plugin", func(t *testing.T) {
		r, installed, cfg, request := open(t)
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
		r = reopenPluginRuntime(t, r, cfg)
		if found := lookup(r); found.Outcome != protocol.DecisionUnconfirmed || found.Decision != nil {
			t.Fatalf("a disabled plugin told how the command ended: %+v", found)
		}
		r.mustFail(delivery.CommandsRetire, protocol.RetireCommandRequest{Key: key}, fixtureCommandKey("retire"), protocol.ErrDispatchUnconfirmed)
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-again"))
		r.poMCPTools(new(installedServerKey(installed.ID, "memory")), memoryToolsReady)
		remembered(r, request)
	})
	t.Run("a removed plugin", func(t *testing.T) {
		r, installed, _, _ := open(t)
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
		r.must(delivery.PluginsUninstall, r.retiredInstallation(installed.ID), fixtureCommandKey("uninstall"))
		for range 2 {
			found := lookup(r)
			if found.Outcome != protocol.DecisionFailed || found.Decision == nil || found.Decision.Failure == nil || found.Decision.Failure.Code != protocol.ErrOutcomeUnknown.Code() {
				t.Fatalf("the command of a removed plugin has no end: %+v", found)
			}
		}
	})
}

func rebuildPackage(t *testing.T, candidate string) {
	t.Helper()
	manifest := filepath.Join(candidate, "plugin.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, candidate)
}

func stageCommandReplacement(t *testing.T, r *poMCPRuntime, installed *installedFixture, source string) *installedFixture {
	t.Helper()
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := os.CopyFS(candidate, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	rebuildPackage(t, candidate)
	receipt := r.must(delivery.PluginsStage, r.stage(installed.ID, candidate), fixtureCommandKey("stage-candidate")).(*protocol.PluginInstallation)
	staged := r.pluginInstallation(installed.ID)
	if receipt.ID != installed.ID || staged.Staged == nil || staged.Staged.Digest != receipt.Staged.Digest || staged.Staged.Digest == installed.Selected.Digest {
		t.Fatal("fixture did not stage distinct bytes")
	}
	return staged
}

func TestObservedCommandNeverRetargetsToReplacementProvider(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "memory")
	first := poMCPActivate(r, source)
	server := func(id string) *string {
		return new(installedServerKey(id, "memory"))
	}
	r.poMCPTools(server(first.ID), memoryToolsReady)
	request := memoryAddRequest(r, first.ID, testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeUser, Content: "original provider's fact"})
	r.must(delivery.PluginsCall, request, fixtureCommandKey("original-command"))
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), "disable-before-uninstall")
	r.must(delivery.PluginsUninstall, r.retiredInstallation(first.ID), fixtureCommandKey("uninstall-observed"))
	second := r.installAndInspect(source, fixtureCommandKey("replacement-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(second.ID, true), fixtureCommandKey("replacement-enable"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(second.ID), memoryToolsReady)
	replay := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("original-command")})
	if !errors.Is(replay.Failure, protocol.ErrResultUnavailable) {
		t.Fatalf("old identity adopted replacement provider: %+v, %v", replay.Value, replay.Failure)
	}
	lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: fixtureCommandKey("original-command")}, "").(*protocol.CommandLookup)
	if lookup.State != "accepted" || lookup.Receipt == nil || !lookup.Receipt.MatchesPlugin(request.InvocationTarget) || lookup.Body == nil || lookup.Body.State != "redacted" || lookup.Decision != nil {
		t.Fatalf("withdrawn owner exposed or changed its receipt: %+v", lookup)
	}
	page := readMemoryPage(r, second.ID, testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser})
	if len(page.Rows) != 0 {
		t.Fatalf("old command mutated replacement owner: %+v", page.Rows)
	}
	created := mustMemoryAdd(r, memoryAddRequest(r, second.ID, testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeUser, Content: "original provider's fact"}), fixtureCommandKey("new-command"))
	page = readMemoryPage(r, second.ID, testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser})
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, created) {
		t.Fatalf("new command did not use replacement owner: %+v", page.Rows)
	}
}
