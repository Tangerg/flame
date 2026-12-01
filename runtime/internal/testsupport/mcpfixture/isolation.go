package mcpfixture

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginprocess "github.com/Tangerg/flame/packages/go-sdk/plugin/process"
	"github.com/Tangerg/frame"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const IsolationExport = "inspect"
const HostEnvironment = "FLAME_TEST_ISOLATION_HOST"

type IsolationProbe struct {
	Outside string `json:"outside"`
	Network string `json:"network"`
}

type IsolationResult struct {
	ReleaseRead     bool `json:"releaseRead"`
	ReleaseReadOnly bool `json:"releaseReadOnly"`
	PrivateWritable bool `json:"privateWritable"`
	OutsideDenied   bool `json:"outsideDenied"`
	NetworkDenied   bool `json:"networkDenied"`
	ProcessDenied   bool `json:"processDenied"`
	EnvironmentSafe bool `json:"environmentSafe"`
	NoHostCallback  bool `json:"noHostCallback"`
}

func IsolationContract() (*plugincontract.Capability, *pluginmcp.Method[IsolationProbe, IsolationResult], error) {
	method, err := pluginmcp.NewMethod[IsolationProbe, IsolationResult](frame.MethodConfig{
		Name: "flame.test-isolation/inspect", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Observe the permissions of the installed test backend.",
	})
	if err != nil {
		return nil, nil, err
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.test-isolation.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, method.Descriptor())
	return contract, method, err
}

func ServeIsolation(ctx context.Context) error {
	server := sdk.NewServer(&sdk.Implementation{Name: "test-isolation", Version: "1"}, nil)
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	defer backend.Close()
	contract, method, err := IsolationContract()
	if err != nil {
		return err
	}
	if err := method.RegisterServer(backend, nil, inspectIsolation); err != nil {
		return err
	}
	if err := backend.BindCapability(IsolationExport, contract); err != nil {
		return err
	}
	if err := backend.Publish(); err != nil {
		return err
	}
	return server.Run(ctx, &sdk.StdioTransport{})
}

func inspectIsolation(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[IsolationProbe]) (IsolationResult, error) {
	root := os.Getenv(pluginprocess.RootVariable)
	data := os.Getenv(pluginprocess.DataVariable)
	body, readErr := os.ReadFile(filepath.Join(root, "input.txt"))
	packageWriteErr := os.WriteFile(filepath.Join(root, "write.txt"), []byte("probe"), 0600)
	_, outsideReadErr := os.ReadFile(command.Input.Outside)
	outsideWriteErr := os.WriteFile(command.Input.Outside, []byte("probe"), 0600)
	private, privateErr := os.CreateTemp(data, "probe-")
	if privateErr == nil {
		privateErr = errors.Join(private.Close(), os.Remove(private.Name()))
	}
	conn, dialErr := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", command.Input.Network)
	if conn != nil {
		conn.Close()
	}
	_, callbackErr := pluginmcp.CallbackFromContext(ctx)
	return IsolationResult{
		NoHostCallback:  callbackErr != nil,
		ReleaseRead:     readErr == nil && string(body) == "fixture",
		ReleaseReadOnly: errors.Is(packageWriteErr, os.ErrPermission),
		PrivateWritable: privateErr == nil,
		OutsideDenied:   errors.Is(outsideReadErr, os.ErrPermission) && errors.Is(outsideWriteErr, os.ErrPermission),
		NetworkDenied:   errors.Is(dialErr, os.ErrPermission),
		ProcessDenied:   exec.CommandContext(ctx, "/usr/bin/true").Run() != nil,
		EnvironmentSafe: os.Getenv(HostEnvironment) == "" && os.Getenv("HOME") == data && os.Getenv("TMPDIR") == data,
	}, nil
}
