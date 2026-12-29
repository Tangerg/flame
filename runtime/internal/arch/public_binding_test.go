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
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/plugin/backendtest"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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
var _ = pluginsdk.EmbedTexts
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
	view, events, err := runtime.WatchSession(ctx, protocol.WatchSessionRequest{
		GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: started.SessionID},
	})
	if err != nil {
		return err
	}
	if view.Info.ID != started.SessionID {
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
	want := pluginsdk.Execution{SessionID: "ses_tools", CWD: t.TempDir(), Workspace: t.TempDir()}
	ctx, err := pluginsdk.WithExecution(t.Context(), want)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := pluginsdk.ExecutionFrom(ctx)
	if err != nil || actual != want {
		t.Fatalf("public execution = %+v, %v", actual, err)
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

type change struct{ Value string }

func TestPublicBackendAnswersARepeatedCommandFromItsStore(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "private.db")
	const schema = "CREATE TABLE IF NOT EXISTS records (value TEXT NOT NULL)"
	method, err := frame.NewTypedMethod[change, bool](frame.MethodConfig{Name: "records/update", Kind: frame.Command, Target: extension.ScopeInstallation})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "example.com/records", Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, method.Method())
	if err != nil {
		t.Fatal(err)
	}
	unit := backend.Unit{Contributions: map[string]*plugincontract.Capability{"records": contract}, Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
		db, err := pluginstorage.Open(ctx, setup, path, schema)
		if err != nil {
			return backend.Prepared{}, err
		}
		write := func(_ context.Context, input change) (pluginstorage.CommandPlan[bool], error) {
			return pluginstorage.NewCommandPlan(true, func(ctx context.Context) error {
				_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO records VALUES (?)", input.Value)
				return err
			})
		}
		update, err := pluginstorage.CommandImplementation(db, method, nil, write)
		if err != nil {
			return backend.Prepared{}, err
		}
		tool, err := pluginstorage.CommandTool(db, pluginsdk.ToolConfig{Name: "update_record", Title: "Update a record", Description: "Update a record in the database."}, "records/update", nil, write)
		if err != nil {
			return backend.Prepared{}, err
		}
		return backend.Prepared{
			Contributions: map[string][]frame.Implementation{"records": {update}},
			ToolSummary:   "Manage records.", Tools: []pluginsdk.Tool{tool}, Receipts: pluginstorage.Receipts(db),
		}, nil
	}}
	setup, stop := backendtest.NewSetup(t)
	served, err := unit.Open(ctx, setup)
	if err != nil {
		t.Fatal(err)
	}
	records := served.Exports["records"]
	for range 2 {
		if done, err := method.Command(ctx, records, "original", change{"owned"}); err != nil || !done {
			t.Fatalf("command = %v, %v", done, err)
		}
	}
	if _, err := method.Command(ctx, records, "original", change{"another"}); !errors.Is(err, frame.ErrConflict) {
		t.Fatalf("a changed input reused the identity of a command: %v", err)
	}
	input, err := framevalue.EncodeJSON(change{"owned"})
	if err != nil {
		t.Fatal(err)
	}
	receipts, err := pluginsdk.ReceiptMethod()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := receipts.Query(ctx, served.Exports[process.ReceiptsExport], pluginsdk.ReceiptRequest{ID: "original", Method: "records/update", InputDigest: input.Digest()})
	if err != nil {
		t.Fatal(err)
	}
	if done, err := pluginsdk.DecodeReply[bool](receipt.Reply); err != nil || !done {
		t.Fatalf("receipt = %v, %v", done, err)
	}
	stop()
	setup, _ = backendtest.NewSetup(t)
	db, err := pluginstorage.Open(ctx, setup, path, schema)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, "SELECT count(*) FROM records").Scan(&count)
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("a repeated command wrote %d records", count)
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
