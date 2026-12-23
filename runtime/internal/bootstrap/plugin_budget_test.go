package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

func TestInstalledPluginMaximumReplySurvivesOriginalKeyLookup(t *testing.T) {
	ctx := t.Context()
	type input struct {
		Size   int    `json:"size"`
		Reject bool   `json:"reject"`
		Data   string `json:"data"`
	}
	const name = "records"
	method, err := frame.NewTypedMethod[input, string](frame.MethodConfig{
		Name: "example.records/store.v1", Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Store a record and return a printable receipt.",
	})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "example.records/storage.v1", Composition: plugincontract.Selection, Scope: extension.ScopeInstallation,
	}, method.Method())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.OpenSchema(ctx, filepath.Join(t.TempDir(), "records.db"), []string{pluginstorage.CommandsSchema})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	escaped := func(size int) string { return strings.Repeat("\\", size/2) + strings.Repeat("x", size%2) }
	code := strings.Repeat("\\", frame.MaxNameBytes)
	command, err := pluginstorage.CommandImplementation(db, method, nil, func(_ context.Context, in input) (pluginstorage.CommandPlan[string], error) {
		if in.Reject {
			return pluginstorage.CommandPlan[string]{}, &frame.Refusal{Code: code, Message: escaped(in.Size - 2)}
		}
		return pluginstorage.NewCommandPlan(escaped(in.Size-2), nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	server := serveTestBackend(t, backend.Unit{
		Name: name, Contributions: map[string]*plugincontract.Capability{name: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{name: {command}}, Receipts: pluginstorage.Receipts(db)}, nil
		},
	})
	const descriptor = "io.github.tangerg.flame/contracts/records.json"
	files := testPackage(t, "example.records", map[string]any{
		"managedBackends": []any{server},
		"contributions":   []any{map[string]any{"id": name, "server": name, "contract": descriptor}},
	})
	files[descriptor] = contract.Identity().String()
	directory := poMCPPackage(t, files)
	authorPluginPackage(t, directory)
	r := poMCPOpen(t, testRuntimeConfig(t))
	defer r.close()
	installed := poMCPActivate(r, directory)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	discovery := r.must(delivery.RuntimeDescribe, struct{}{}, "").(*protocol.DiscoverResponse)
	client := connectRunObserver(t, r.Instance, discovery.ServerInfo)
	request := installationCall(installed, name, method.Method().Name(), "{}")
	doc, err := client.GetPluginContract(ctx, protocol.GetPluginContractRequest{Source: request.Source})
	if err != nil || len(doc.Signatures) != 1 {
		t.Fatalf("discover storage method: %v, %v", doc, err)
	}
	budget := doc.Signatures[0].Operation.Budget
	t.Logf("advertised encoded input %d B, success and refusal message %d B", budget.RequestBytes, budget.ResponseBytes)
	for _, reject := range []bool{false, true} {
		in := input{Size: budget.ResponseBytes, Reject: reject}
		base := len(generatedJSON(t, in).Bytes())
		if budget.ResponseBytes < 2 || budget.RequestBytes < base {
			t.Fatalf("unusable method budget: %+v", budget)
		}
		in.Data = escaped(budget.RequestBytes - base)
		request.Input = generatedJSON(t, in).Bytes()
		if len(request.Input) != budget.RequestBytes {
			t.Fatalf("request input size %d", len(request.Input))
		}
		key := strings.Repeat("s", protocol.MaximumIdempotencyKeyCharacters)
		if reject {
			key = strings.Repeat("r", protocol.MaximumIdempotencyKeyCharacters)
		}
		check := func(output *protocol.PluginOutput, err error) {
			t.Helper()
			if reject {
				failure, ok := errors.AsType[protocol.Failure](err)
				if !ok || !errors.Is(err, protocol.ErrPluginRefused) {
					t.Fatalf("refusal: %T, %v", err, err)
				}
				got := failure.Problem().Plugin
				if got == nil || got.Code != code || got.Message != escaped(in.Size-2) {
					t.Fatal("refusal changed in transit")
				}
				return
			}
			var decoded string
			if err != nil || output == nil || len(output.Output) != in.Size || json.Unmarshal(output.Output, &decoded) != nil || decoded != escaped(in.Size-2) {
				t.Fatalf("command response missing or truncated: %v", err)
			}
		}
		check(client.CallPlugin(ctx, request, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: key}))
		lookup, err := client.GetCommand(ctx, protocol.GetCommandRequest{Key: key})
		if err != nil {
			t.Fatal(err)
		}
		check(lookup.PluginOutput(discovery.Scope, "plugins.call", key, request.InvocationTarget))
	}
}
