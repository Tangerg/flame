package integration

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"

	"github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

// fixtureMode selects the TypeScript fixture backend's behavior; the backend
// rejects any mode outside this vocabulary.
type fixtureMode string

const (
	echoMode          fixtureMode = "echo"
	emptyRefusalMode  fixtureMode = "empty-refusal"
	invalidOutputMode fixtureMode = "invalid"
	hostMode          fixtureMode = "host"
	mutatedFinalMode  fixtureMode = "mutated-final"
	missingFinalMode  fixtureMode = "missing"
	lateChunkMode     fixtureMode = "late"
	waitMode          fixtureMode = "wait"
)

type typescriptInput struct {
	Mode  fixtureMode    `json:"mode"`
	Value jsontext.Value `json:"value"`
}
type typescriptOutput struct {
	Value  jsontext.Value `json:"value"`
	Source string         `json:"source"`
}
type typescriptHostInput struct {
	Value jsontext.Value `json:"value"`
}

type typescriptDiagnostics struct {
	sync.Mutex
	text strings.Builder
}

func (d *typescriptDiagnostics) Write(value []byte) (int, error) {
	d.Lock()
	defer d.Unlock()
	return d.text.Write(value)
}

func (d *typescriptDiagnostics) String() string { d.Lock(); defer d.Unlock(); return d.text.String() }

func TestTypeScriptBackendImplementsPublishedGoContract(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate conformance source")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	distribution := t.TempDir()
	prepare := exec.CommandContext(t.Context(), "node", filepath.Join(root, "tooling/node-companion.mjs"), "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", distribution, "--offline")
	if output, err := prepare.CombinedOutput(); err != nil {
		t.Fatalf("prepare companion: %s: %v", output, err)
	}
	deployment, err := localruntime.DistributionAt(distribution)
	if err != nil {
		t.Fatal(err)
	}
	node, err := deployment.Node()
	if err != nil {
		t.Fatal(err)
	}
	if err := node.Verify(t.Context()); err != nil {
		t.Fatal(err)
	}
	packageDirectory := filepath.Join(distribution, "package with 空格")
	build := exec.CommandContext(t.Context(), "node", filepath.Join(root, "packages/backend-sdk/testing/build.mjs"), packageDirectory)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build backend: %s: %v", output, err)
	}
	read, err := pluginmcp.NewMethod[typescriptInput, typescriptOutput](frame.MethodConfig{Name: "fixture.read", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read exact original input."})
	if err != nil {
		t.Fatal(err)
	}
	write, err := pluginmcp.NewMethod[typescriptInput, typescriptOutput](frame.MethodConfig{Name: "fixture.write", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Commit one original outcome."})
	if err != nil {
		t.Fatal(err)
	}
	queryStream, err := pluginmcp.NewStreamingMethod[typescriptInput, jsontext.Value, typescriptOutput](frame.MethodConfig{Name: "fixture.query-stream", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read exact chunks and final."})
	if err != nil {
		t.Fatal(err)
	}
	commandStream, err := pluginmcp.NewStreamingMethod[typescriptInput, jsontext.Value, typescriptOutput](frame.MethodConfig{Name: "fixture.command-stream", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Commit streamed final."})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.test.typescript", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, read.Descriptor(), write.Descriptor(), queryStream.Descriptor(), commandStream.Descriptor())
	if err != nil {
		t.Fatal(err)
	}
	hostMethod, err := pluginmcp.NewMethod[typescriptHostInput, typescriptHostInput](frame.MethodConfig{Name: "fixture.host", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read through the original calling owner."})
	if err != nil {
		t.Fatal(err)
	}
	writeFixtureDescriptors(t, packageDirectory, map[string]any{"contract.json": contract.Descriptor(), "host.json": hostMethod.Descriptor()})
	connect := func(t *testing.T) (*sdk.ClientSession, *typescriptDiagnostics) {
		t.Helper()
		command := exec.Command(node.Command(), node.Arguments(filepath.Join(packageDirectory, "start.mjs"))...)
		command.Env = []string{"PATH="}
		diagnostics := new(typescriptDiagnostics)
		command.Stderr = diagnostics
		client := sdk.NewClient(&sdk.Implementation{Name: "go.conformance"}, nil)
		if err := pluginmcp.RegisterClient(client); err != nil {
			t.Fatal(err)
		}
		session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: command}, nil)
		if err != nil {
			t.Fatalf("connect: %v; stderr: %s", err, diagnostics.String())
		}
		t.Cleanup(func() {
			if err := session.Close(); err != nil {
				t.Error(err)
			}
		})
		return session, diagnostics
	}
	t.Run("failed activation", func(t *testing.T) {
		session, _ := connect(t)
		capability, err := pluginmcp.ResolveCapability(t.Context(), session, "fixture", contract)
		if err != nil {
			t.Fatal(err)
		}
		binding, err := write.Bind(capability)
		if err != nil {
			t.Fatal(err)
		}
		contribution := pluginmcp.SetupContribution{ID: "failed-start", Export: "fixture", Requires: []pluginmcp.SetupDependency{}}
		if err := pluginmcp.SetUp(t.Context(), session, []pluginmcp.SetupContribution{contribution}, sdk.ParamsBase{}); err != nil {
			t.Fatal(err)
		}
		if err := pluginmcp.Activate(t.Context(), session); err == nil {
			t.Fatal("failed startup was accepted")
		}
		if receipt, err := os.ReadFile(filepath.Join(packageDirectory, "failed-start.txt")); err != nil || string(receipt) != "released" {
			t.Errorf("failed activation left its resource open: %q, %v", receipt, err)
		}
		if _, err := binding.CallCommand(t.Context(), "failed-activation", typescriptInput{Mode: echoMode, Value: jsontext.Value(`true`)}); err == nil {
			t.Error("failed activation admitted a business command")
		}
	})
	session, diagnostics := connect(t)
	bound, err := pluginmcp.ResolveCapability(t.Context(), session, "fixture", contract)
	if err != nil {
		t.Fatalf("resolve: %v; stderr: %s", err, diagnostics.String())
	}
	readBinding, err := read.Bind(bound)
	if err != nil {
		t.Fatal(err)
	}
	input := typescriptInput{Mode: echoMode, Value: jsontext.Value(`{"wide":9007199254740993,"decimal":1.0,"exponent":1e+25}`)}
	exact, err := framevalue.ParseJSON(input.Value)
	if err != nil {
		t.Fatal(err)
	}
	input.Value = exact.Bytes()
	writeBinding, err := write.Bind(bound)
	if err != nil {
		t.Fatal(err)
	}
	const commandBeforeActivation = "before-activation"
	refusesInactiveCommand := func(stage string) {
		t.Helper()
		if _, err := writeBinding.CallCommand(t.Context(), commandBeforeActivation, input); err == nil {
			t.Errorf("%s admitted a command before activation", stage)
		}
	}
	refusesInactiveCommand("discovery")
	if err := pluginmcp.SetUp(t.Context(), session, []pluginmcp.SetupContribution{{ID: "fixture", Export: "fixture", Requires: []pluginmcp.SetupDependency{}}}, sdk.ParamsBase{}); err != nil {
		t.Fatalf("setup: %v; stderr: %s", err, diagnostics.String())
	}
	refusesInactiveCommand("completed setup")
	if err := pluginmcp.Activate(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	activated := typescriptInput{Mode: echoMode, Value: jsontext.Value(`"admitted after activation"`)}
	if result, err := writeBinding.CallCommand(t.Context(), commandBeforeActivation, activated); err != nil || string(result.Value) != string(activated.Value) {
		t.Fatalf("inactive requests consumed the command identity: %+v, %v", result, err)
	}
	output, err := readBinding.Call(t.Context(), input)
	if err != nil || string(output.Value) != string(input.Value) {
		t.Fatalf("exact round trip: %s, %v", output.Value, err)
	}
	original, err := framevalue.EncodeJSON(input)
	if err != nil || output.Source != original.String() {
		t.Fatalf("original evidence changed: %s, %v", output.Source, err)
	}
	_, err = readBinding.Call(t.Context(), typescriptInput{Mode: emptyRefusalMode, Value: input.Value})
	if refusal, ok := errors.AsType[*framecall.Refusal](err); !ok || refusal.Code != "fixture_refused" || refusal.Message != "" {
		t.Fatalf("empty-message business refusal lost its category: %v", err)
	}
	input.Mode = invalidOutputMode
	if _, err := writeBinding.CallCommand(t.Context(), "original", input); err == nil {
		t.Fatal("committed invalid output became success")
	}
	recovered, found, err := writeBinding.ReadReceipt(t.Context(), "original", input)
	if err != nil || !found || string(recovered.Value) != string(input.Value) {
		t.Fatalf("original receipt: %s, %v, %v", recovered.Value, found, err)
	}
	host := pluginmcp.NewCallbacks()
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := host.AdmitSession(session); err != nil {
		t.Fatal(err)
	}
	invocation := framecall.Invocation{
		ID: "调用-😀", Origin: extension.Model, Parent: "父调用",
		Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "original-target/café/工作区/😀"},
	}
	ctx, err := pluginmcp.WithInvocation(t.Context(), invocation)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := pluginmcp.NewCallback(hostMethod, nil, func(calling context.Context, command pluginmcp.Command[typescriptHostInput]) (typescriptHostInput, error) {
		actual, err := pluginmcp.InvocationFromContext(calling)
		if err != nil || actual != invocation {
			t.Errorf("callback lost original invocation: %+v, %v", actual, err)
		}
		if string(command.Input.Value) == `"empty-refusal"` {
			return typescriptHostInput{}, &framecall.Refusal{Code: "fixture_refused"}
		}
		return command.Input, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ref, release, err := host.Open(ctx, session, pluginmcp.CallbackLimits{MaxRequestBytes: 1 << 20, MaxResponseBytes: 1 << 20}, receiver)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	metadata, err := pluginmcp.CallbackMetadata(ref)
	if err != nil {
		t.Fatal(err)
	}
	input.Mode = hostMode
	output, err = readBinding.CallWithMetadata(ctx, input, metadata)
	if err != nil || string(output.Value) != string(input.Value) {
		t.Fatalf("host callback: %s, %v", output.Value, err)
	}
	_, err = readBinding.CallWithMetadata(ctx, typescriptInput{Mode: hostMode, Value: jsontext.Value(`"empty-refusal"`)}, metadata)
	if refusal, ok := errors.AsType[*framecall.Refusal](err); !ok || refusal.Code != "fixture_refused" || refusal.Message != "" {
		t.Fatalf("host refusal changed across Go and TypeScript: %v", err)
	}
	if err := metadata.Set(pluginmcp.InvocationMetadataKey, invocation); err != nil {
		t.Fatal(err)
	}
	arguments, err := framevalue.EncodeJSON(typescriptHostInput{Value: input.Value})
	if err != nil {
		t.Fatal(err)
	}
	toolResult, err := session.CallTool(ctx, &sdk.CallToolParams{Meta: metadata.Meta, Name: "host_echo", Arguments: arguments.Bytes()})
	if err != nil || toolResult.IsError {
		t.Fatalf("ordinary Tool callback: %+v: %v", toolResult, err)
	}
	toolReceipt, err := plugin.ReadToolReceipt(ctx, session, invocation.ID, "host_echo", arguments)
	if err != nil || toolReceipt == nil {
		t.Fatalf("original Tool receipt: %+v: %v", toolReceipt, err)
	}
	if text, found := toolReceipt.Text(); !found || text != arguments.String() {
		t.Fatalf("Tool receipt changed original exact evidence: %+v", toolReceipt)
	}
	for _, message := range []string{"conformance module loaded", "default console dependency loaded", "named console dependency loaded"} {
		if !strings.Contains(diagnostics.String(), message) {
			t.Fatalf("module initialization logging did not reach stderr: %s", message)
		}
	}
	queryBinding, err := bound.Method(queryStream.Descriptor().Name)
	if err != nil {
		t.Fatal(err)
	}
	limits := pluginmcp.CallbackLimits{MaxRequestBytes: 1 << 20, MaxResponseBytes: 1 << 20}
	for _, mode := range []fixtureMode{echoMode, mutatedFinalMode, missingFinalMode, lateChunkMode} {
		input.Mode = mode
		original, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		chunks, finals, failures := 0, 0, 0
		for frame, err := range queryStream.StreamWithMetadata(t.Context(), queryBinding, host, limits, "", input, sdk.ParamsBase{}) {
			if err != nil {
				failures++
				continue
			}
			if chunk, ok := frame.Chunk(); ok {
				chunks++
				if string(chunk) != string(input.Value) {
					t.Fatalf("stream rounded exact chunk: %s", chunk)
				}
			}
			if result, ok := frame.Result(); ok {
				finals++
				if result.Source != original.String() {
					t.Fatalf("stream %s changed its admitted final result: %+v", mode, result)
				}
			}
		}
		complete := mode == echoMode || mode == mutatedFinalMode
		if chunks != 1 || complete && (finals != 1 || failures != 0) || !complete && (finals != 0 || failures != 1) {
			t.Fatalf("stream %s: chunks=%d finals=%d failures=%d", mode, chunks, finals, failures)
		}
	}
	commandBinding, err := bound.Method(commandStream.Descriptor().Name)
	if err != nil {
		t.Fatal(err)
	}
	input.Mode = lateChunkMode
	for _, err := range commandStream.StreamWithMetadata(t.Context(), commandBinding, host, limits, "stream-original", input, sdk.ParamsBase{}) {
		if err == nil {
			continue
		}
	}
	originalStream, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	settled, found, err := commandBinding.ReadReceipt(t.Context(), "stream-original", originalStream)
	if err != nil || !found || !strings.Contains(settled.String(), "9007199254740993") {
		t.Fatalf("interrupted command stream lost its original final receipt: %s, %v, %v", settled, found, err)
	}
	input.Mode = waitMode
	for frame, err := range queryStream.StreamWithMetadata(t.Context(), queryBinding, host, limits, "", input, sdk.ParamsBase{}) {
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := frame.Chunk(); ok {
			break
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(packageDirectory, "canceled.txt")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("withdrawn stream did not cancel and close its source")
		}
		time.Sleep(time.Millisecond)
	}
}

// writeFixtureDescriptors gives the TypeScript fixture the Go-published
// descriptors it must implement.
func writeFixtureDescriptors(t *testing.T, directory string, descriptors map[string]any) {
	t.Helper()
	for name, value := range descriptors {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
