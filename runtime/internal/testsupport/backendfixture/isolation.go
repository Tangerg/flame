package backendfixture

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginprocess "github.com/Tangerg/flame/sdk/go/plugin/process"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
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
	Inspect frame.TypedMethod[IsolationProbe, IsolationResult]
	Write   frame.TypedMethod[IsolationWrite, int]
}

func IsolationContract() (*plugincontract.Capability, IsolationMethods, error) {
	inspect, inspectErr := frame.NewTypedMethod[IsolationProbe, IsolationResult](frame.MethodConfig{
		Name: "flame.test-isolation/inspect", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Observe the permissions of the installed test backend.",
	})
	write, writeErr := frame.NewTypedMethod[IsolationWrite, int](frame.MethodConfig{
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
	writeMethod := methods.Write.Method().Name()
	write, err := methods.Write.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input IsolationWrite) (int, error) {
		revision, err := pluginstorage.Command(ctx, db, writeMethod, invocation.CommandID(), invocation.Input(), nil,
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
		if err == nil && input.LoseReply {
			os.Exit(24)
		}
		return revision, err
	})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "inspect",
		Contributions: map[string]*plugincontract.Capability{IsolationExport: contract},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			hosted := setup.Runtime != nil || setup.Host != nil
			inspect, err := methods.Inspect.ImplementQuery(func(ctx context.Context, probe IsolationProbe) (IsolationResult, error) {
				result := inspectIsolation(ctx, probe)
				result.NoHostCallback = !hosted
				err := db.RunReadSnapshot(ctx, func(ctx context.Context) error {
					return db.Executor(ctx).QueryRowContext(ctx, `SELECT revision FROM probe WHERE id=1`).Scan(&result.Revision)
				})
				return result, err
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{IsolationExport: {inspect, write}},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	})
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
	return IsolationResult{
		ReleaseRead:     readErr == nil && string(body) == "fixture",
		ReleaseReadOnly: errors.Is(packageWriteErr, os.ErrPermission),
		PrivateWritable: privateErr == nil,
		OutsideDenied:   errors.Is(outsideReadErr, os.ErrPermission) && errors.Is(outsideWriteErr, os.ErrPermission),
		NetworkDenied:   errors.Is(dialErr, os.ErrPermission),
		ProcessDenied:   exec.CommandContext(ctx, "/usr/bin/true").Run() != nil,
		EnvironmentSafe: os.Getenv(HostEnvironment) == "" && os.Getenv("HOME") == data && os.Getenv("TMPDIR") == data,
	}
}
