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
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/frame/sdk/go"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const IsolationExport = "inspect"
const HostEnvironment = "FLAME_TEST_ISOLATION_HOST"

type IsolationProbe struct {
	Outside string `json:"outside"`
	Network string `json:"network"`
}

type IsolationResult struct {
	Revision        int  `json:"revision"`
	ReleaseRead     bool `json:"releaseRead"`
	ReleaseReadOnly bool `json:"releaseReadOnly"`
	PrivateWritable bool `json:"privateWritable"`
	OutsideDenied   bool `json:"outsideDenied"`
	NetworkDenied   bool `json:"networkDenied"`
	ProcessDenied   bool `json:"processDenied"`
	EnvironmentSafe bool `json:"environmentSafe"`
	NoHostCallback  bool `json:"noHostCallback"`
}

type IsolationWrite struct {
	LoseReply bool `json:"loseReply,omitzero"`
}

type IsolationMethods struct {
	Inspect *pluginmcp.Method[IsolationProbe, IsolationResult]
	Write   *pluginmcp.Method[IsolationWrite, int]
}

func IsolationContract() (*plugincontract.Capability, IsolationMethods, error) {
	inspect, inspectErr := pluginmcp.NewMethod[IsolationProbe, IsolationResult](frame.MethodConfig{
		Name: "flame.test-isolation/inspect", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Observe the permissions of the installed test backend.",
	})
	write, writeErr := pluginmcp.NewMethod[IsolationWrite, int](frame.MethodConfig{
		Name: "flame.test-isolation/write", Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Advance the installation's private revision.",
	})
	if err := errors.Join(inspectErr, writeErr); err != nil {
		return nil, IsolationMethods{}, err
	}
	contract, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.test-isolation.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, inspect.Descriptor(), write.Descriptor())
	return contract, IsolationMethods{Inspect: inspect, Write: write}, err
}

func ServeIsolation(ctx context.Context) error {
	server := sdk.NewServer(&sdk.Implementation{Name: "test-isolation", Version: "1"}, nil)
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return err
	}
	defer backend.Close()
	contract, methods, err := IsolationContract()
	if err != nil {
		return err
	}
	db, err := framesqlite.OpenSchema(ctx, filepath.Join(os.Getenv(pluginprocess.DataVariable), "isolation.db"), []string{
		pluginstorage.CommandsSchema,
		`CREATE TABLE IF NOT EXISTS probe (id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL)`,
		`INSERT INTO probe(id,revision) VALUES(1,0) ON CONFLICT(id) DO NOTHING`,
	})
	if err != nil {
		return err
	}
	defer db.Close()
	inspect := func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[IsolationProbe]) (IsolationResult, error) {
		result := inspectIsolation(ctx, command.Input)
		err := db.RunReadSnapshot(ctx, func(ctx context.Context) error {
			return db.Executor(ctx).QueryRowContext(ctx, `SELECT revision FROM probe WHERE id=1`).Scan(&result.Revision)
		})
		return result, err
	}
	write := func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[IsolationWrite]) (int, error) {
		admitted, err := command.RequestInput()
		if err != nil {
			return 0, err
		}
		revision, err := pluginstorage.Command(ctx, db, methods.Write.Name(), string(command.ID), admitted, nil,
			func(ctx context.Context, _ IsolationWrite) (pluginstorage.CommandPlan[int], error) {
				var revision int
				if err := db.Executor(ctx).QueryRowContext(ctx, `SELECT revision FROM probe WHERE id=1`).Scan(&revision); err != nil {
					return pluginstorage.CommandPlan[int]{}, err
				}
				return pluginstorage.NewCommandPlan(revision+1, func(ctx context.Context) error {
					_, err := db.Executor(ctx).ExecContext(ctx, `UPDATE probe SET revision=? WHERE id=1`, revision+1)
					return err
				})
			})
		if err == nil && command.Input.LoseReply {
			os.Exit(24)
		}
		return revision, err
	}
	if err := errors.Join(
		methods.Inspect.RegisterServer(backend, nil, inspect),
		methods.Write.RegisterServer(backend, nil, write),
		pluginstorage.RegisterReceipts(backend, db),
	); err != nil {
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

func inspectIsolation(ctx context.Context, input IsolationProbe) IsolationResult {
	root := os.Getenv(pluginprocess.RootVariable)
	data := os.Getenv(pluginprocess.DataVariable)
	body, readErr := os.ReadFile(filepath.Join(root, "input.txt"))
	packageWriteErr := os.WriteFile(filepath.Join(root, "write.txt"), []byte("probe"), 0600)
	_, outsideReadErr := os.ReadFile(input.Outside)
	outsideWriteErr := os.WriteFile(input.Outside, []byte("probe"), 0600)
	private, privateErr := os.CreateTemp(data, "probe-")
	if privateErr == nil {
		privateErr = errors.Join(private.Close(), os.Remove(private.Name()))
	}
	conn, dialErr := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", input.Network)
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
	}
}
