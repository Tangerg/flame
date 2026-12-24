package arch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicBindingsCompileForAnExternalModule(t *testing.T) {
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := moduleRoot(t)
	version, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.GoVersion}}", runtimeModulePath).Output()
	if err != nil {
		t.Fatalf("read Runtime Go version: %v", err)
	}
	goDirective := "go " + strings.TrimSpace(string(version)) + "\n"
	goMod := "module example.com/runtimeconsumer\n\n" + goDirective
	source := `package runtimeconsumer

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime"
	flameruntime "github.com/Tangerg/flame/runtime"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/frame/sdk/go"
	sqlitebase "github.com/Tangerg/frame/runtime/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var _ = flameruntime.Open
var _ *flameruntime.Runtime
var _ = runtimeclient.NewFrame
var _ = localruntime.ReadToken
var _ = flamemodel.NewWithReasoningEffort
var _ protocol.SessionEvent
var _ = protocol.DecodeRequest
var _ = backend.Serve
var _ backend.Unit
var _ = pluginsdk.CallTextEmbedding
var _ = pluginsdk.ServeTools
var _ = pluginsdk.ReadToolReceipt
var _ = pluginsdk.DecodeReply[string]
var _ = frame.NewTypedMethod[struct{}, string]
var _ = frame.NewTypedStreamingMethod[struct{}, uint64, bool]
var _ frame.MethodDescriptor
var _ = framevalue.EncodeJSON[struct{}]
var _ = plugincontract.AdmitPoint
var _ = runtimeclient.ResolvePointValues[struct{}]

func TestLocalContractAdmission(t *testing.T) {
	lookup, err := frame.NewMethod[struct{}, string](frame.MethodConfig{Name: "records/read", Kind: frame.Query, Target: extension.ScopeInstallation})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "example.com/records", Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, lookup)
	if err != nil {
		t.Fatal(err)
	}
	method, found := contract.Method("records/read")
	if !found {
		t.Fatal("required method unavailable")
	}
	input, err := framevalue.EncodeJSON(struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if err := method.ValidateInput(input); err != nil {
		t.Fatal(err)
	}
	output, err := framevalue.EncodeJSON(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := method.ValidateOutput(output); err == nil {
		t.Fatal("invalid output admitted")
	}
}

func consume(ctx context.Context, runtime *flameruntime.Runtime, request protocol.StartRunRequest, key string, observe func(protocol.SessionEvent) error) error {
	discovery, err := runtime.Discover(ctx)
	if err != nil {
		return err
	}
	started, err := runtime.StartRun(ctx, request, protocol.CommandOptions{
		IdempotencyNamespace: discovery.Scope, IdempotencyKey: key,
	})
	if err != nil {
		return err
	}
	start, events, err := runtime.WatchSession(ctx, protocol.WatchSessionRequest{
		GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: started.SessionID},
	})
	if err != nil {
		return err
	}
	if start.View == nil || start.View.Info.ID != started.SessionID {
		return errors.New("missing initial session view")
	}
	for event, err := range events {
		if err != nil {
			return err
		}
		if err := observe(event); err != nil {
			return err
		}
	}
	return runtime.Close()
}

func TestPublicToolCollaboratorsHaveNoFeatureDependency(t *testing.T) {
	want := pluginsdk.ToolContext{SessionID: "ses_tools", CWD: t.TempDir(), EmbeddingSpace: "captured-space"}
	ctx, err := pluginsdk.WithToolContext(t.Context(), want)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := pluginsdk.ToolContextFromContext(ctx)
	if err != nil || actual != want {
		t.Fatalf("public Tool context = %+v, %v", actual, err)
	}
	method, err := pluginsdk.TextEmbeddingMethod()
	if err != nil {
		t.Fatal(err)
	}
	definition := method.Method()
	if definition.Kind() != frame.Command || definition.Target() != "call" {
		t.Fatalf("public embedding contract = %+v", definition.Descriptor())
	}
}

func TestPublicSQLiteReceiptsKeepTheBusinessOwner(t *testing.T) {
	schema := []string{pluginstorage.CommandsSchema, "CREATE TABLE IF NOT EXISTS records (value TEXT NOT NULL)"}
	db, err := sqlitebase.OpenSchema(t.Context(), filepath.Join(t.TempDir(), "private.db"), schema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	input, err := framevalue.EncodeJSON(struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for range 2 {
		value, err := pluginstorage.Command(t.Context(), db, "records.update", "original", input, nil, func(_ context.Context, _ struct{}) (pluginstorage.CommandPlan[bool], error) {
			calls++
			return pluginstorage.NewCommandPlan(true, func(ctx context.Context) error {
				_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO records VALUES ('owned')")
				return err
			})
		})
		if err != nil || !value {
			t.Fatalf("owned command = %v, %v", value, err)
		}
	}
	receipt, err := pluginstorage.ReadReceipt(t.Context(), db, pluginsdk.ReceiptRequest{ID: "original", Method: "records.update", InputDigest: input.Digest()})
	if err != nil || !receipt.HasReply() {
		t.Fatalf("public owner read = %+v, %v", receipt, err)
	}
	value, err := pluginsdk.DecodeReply[bool](receipt.Reply)
	if err != nil || !value {
		t.Fatalf("original owner value = %v, %v", value, err)
	}
	command, err := pluginstorage.CommandTool(db, pluginsdk.ToolConfig{Name: "update_record", Title: "Update a record", Description: "Update a record in the database."}, "records.update", nil, func(context.Context, struct{}) (pluginstorage.CommandPlan[bool], error) {
		calls++
		return pluginstorage.NewCommandPlan(true, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	tools, err := pluginsdk.ServeTools("Manage records.", []toolcontract.Tool{command}, pluginstorage.Receipts(db))
	if err != nil {
		t.Fatal(err)
	}
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		t.Fatal(err)
	}
	projected, err := methods.Receipt.Query(t.Context(), tools, pluginsdk.ReceiptRequest{ID: "original", Method: "update_record", InputDigest: input.Digest()})
	if err != nil || projected.Result == nil || projected.Result.FailureKind != "" || string(projected.Result.Output.Details) != "true" {
		t.Fatalf("public Tool projection = %+v, %v", projected, err)
	}
	changed, err := framevalue.EncodeJSON(map[string]bool{"changed": true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pluginstorage.Command(t.Context(), db, "records.update", "original", changed, nil, func(context.Context, map[string]bool) (pluginstorage.CommandPlan[bool], error) {
		calls++
		return pluginstorage.NewCommandPlan(false, nil)
	})
	if !errors.Is(err, frame.ErrConflict) {
		t.Fatalf("changed identity lacks public conflict category: %v", err)
	}
	var count int
	if err := db.Read(t.Context(), func(reader sqlitebase.Reader) error {
		return reader.QueryRowContext(t.Context(), "SELECT count(*) FROM records").Scan(&count)
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || count != 1 {
		t.Fatalf("receipt repeated business mutation: calls=%d records=%d", calls, count)
	}
}
`
	writeConsumerFile(t, filepath.Join(directory, "go.mod"), goMod)
	writeConsumerFile(t, filepath.Join(directory, "consumer_test.go"), source)
	checksums, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatalf("read Runtime dependency checksums: %v", err)
	}
	writeConsumerFile(t, filepath.Join(directory, "go.sum"), string(checksums))

	workspace := goDirective + fmt.Sprintf("\nuse (\n%q\n%q\n)\n", filepath.ToSlash(directory), filepath.ToSlash(root))
	writeConsumerFile(t, filepath.Join(directory, "go.work"), workspace)
	dependencies := exec.CommandContext(t.Context(), "go", "list", "-deps", runtimeModulePath)
	dependencies.Dir = directory
	dependencies.Env = append(os.Environ(), "GOWORK="+filepath.Join(directory, "go.work"), "GOPROXY=off", "GONOPROXY=none", "GONOSUMDB=github.com/Tangerg/flame", "GOTOOLCHAIN=auto")
	output, err := dependencies.CombinedOutput()
	if err != nil {
		t.Fatalf("load external Runtime build closure: %v\n%s", err, output)
	}
	for _, dependency := range strings.Fields(string(output)) {
		if strings.HasPrefix(dependency, "github.com/Tangerg/flame/plugins/") {
			t.Fatalf("public Runtime builds a private feature implementation: %s", dependency)
		}
	}
	command := exec.CommandContext(t.Context(), "go", "test", "./...")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK="+filepath.Join(directory, "go.work"), "GOPROXY=off", "GONOPROXY=none", "GONOSUMDB=github.com/Tangerg/flame", "GOTOOLCHAIN=auto")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile external Runtime consumer: %v\n%s", err, output)
	}
}

func writeConsumerFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write external consumer fixture %s: %v", path, err)
	}
}

const runtimeModulePath = "github.com/Tangerg/flame/runtime"

func moduleRoot(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		data, err := os.ReadFile(filepath.Join(directory, "go.mod"))
		if err == nil && strings.Contains(string(data), "module "+runtimeModulePath+"\n") {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("Runtime module root not found")
		}
		directory = parent
	}
}
