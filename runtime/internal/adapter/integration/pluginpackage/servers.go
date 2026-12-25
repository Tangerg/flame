package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginprocess "github.com/Tangerg/flame/sdk/go/plugin/process"
	pluginsqlite "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sandbox"

	"github.com/Tangerg/frame/sdk/go"
)

func (r *Releases) Server(installation plugin.Installation, release plugin.Release, local mcpserver.ServerName) (mcpserver.Server, bool, error) {
	declared, found := release.Server(local)
	if !found {
		return mcpserver.Server{}, false, nil
	}
	dir, err := r.Root(release.Digest())
	if err != nil {
		return mcpserver.Server{}, false, fmt.Errorf("pluginpackage: release directory: %w", err)
	}
	server, err := r.descriptorServer(installation, release, declared, dir, r.dataRoot(installation.ID()))
	return server, err == nil, err
}

func (r *Releases) prepareData(id identity.InstallationID) (err error) {
	host, err := os.OpenRoot(filepath.Dir(r.dataDirectory))
	if err != nil {
		return fmt.Errorf("pluginpackage: open plugin host directory: %w", err)
	}
	defer func() { err = errors.Join(err, host.Close()) }()
	namespaceName := filepath.Base(r.dataDirectory)
	if err := host.Mkdir(namespaceName, filesystem.PrivateDirectoryMode); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("pluginpackage: create data namespace: %w", err)
	}
	info, err := host.Lstat(namespaceName)
	if err != nil {
		return fmt.Errorf("pluginpackage: inspect data namespace: %w", err)
	}
	if !info.IsDir() {
		return errors.New("pluginpackage: data namespace is not a directory")
	}
	namespace, err := host.OpenRoot(namespaceName)
	if err != nil {
		return fmt.Errorf("pluginpackage: open data namespace: %w", err)
	}
	defer func() { err = errors.Join(err, namespace.Close()) }()
	if err := namespace.Mkdir(id.String(), filesystem.PrivateDirectoryMode); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("pluginpackage: create installation data directory: %w", err)
	}
	return unchangedDataRoot(r.dataRoot(id))
}

func (r *Releases) Definitions(ctx context.Context, installation plugin.Installation, release plugin.Release) ([]mcpserver.Server, error) {
	dir, err := r.Root(release.Digest())
	if err != nil {
		return nil, fmt.Errorf("pluginpackage: release directory: %w", err)
	}
	data := r.dataRoot(installation.ID())
	servers := release.Servers()
	result := make([]mcpserver.Server, 0, len(servers))
	for _, declared := range servers {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		server, err := r.descriptorServer(installation, release, declared, dir, data)
		if errors.Is(err, plugin.ErrUnavailable) {
			// Management still lists a package when its interpreter is unavailable.
			server, err = declaredServer(installation, release, declared)
		}
		if err != nil {
			return nil, err
		}
		result = append(result, server)
	}
	return result, nil
}

// Realize reports what this host can use of an installation. It reads no
// package files: every list asks for it, and each use proves what it reads.
func (r *Releases) Realize(ctx context.Context, installation plugin.Installation, release plugin.Release) (plugins.Realization, error) {
	intact, err := r.intact(ctx, release.Digest())
	if err != nil {
		return plugins.Realization{}, err
	}
	if !intact {
		return plugins.Realization{Release: plugins.ReleaseUnavailable}, nil
	}
	host := plugin.Target{OS: runtime.GOOS, Arch: runtime.GOARCH}
	result := plugins.Realization{Release: plugins.ReleaseAvailable}
	for _, declared := range release.Servers() {
		if !declared.RunsOn(host) || installation.ServerEnabled(declared.Name) && !r.hosts(declared, release.Isolated()) {
			result.UnavailableBackends = append(result.UnavailableBackends, declared.Name)
		}
	}
	return result, nil
}

func (r *Releases) hosts(declared plugin.Server, isolated bool) bool {
	if isolated && !sandbox.Available() {
		return false
	}
	if declared.Runtime == plugin.Node {
		_, err := r.node()
		return err == nil
	}
	return true
}

// node selects the installed interpreter without reading its bytes.
func (r *Releases) node() (localruntime.Node, error) {
	node, err := r.deployment.Node()
	if err == nil {
		err = node.Inspect()
	}
	if err != nil {
		return localruntime.Node{}, errors.Join(plugin.ErrUnavailable, err)
	}
	return node, nil
}

func declaredServer(installation plugin.Installation, release plugin.Release, declared plugin.Server) (mcpserver.Server, error) {
	source, err := installation.ServerSource(release, declared.Name)
	if err != nil {
		return mcpserver.Server{}, err
	}
	return mcpserver.Server{Source: source, Name: declared.Name, Connection: mcpserver.StdioConnection{}, Enabled: installation.ServerEnabled(declared.Name), OnDemand: declared.OnDemand || release.Isolated(), Description: release.Label().Description}, nil
}

func (r *Releases) dataRoot(id identity.InstallationID) string {
	return filepath.Join(r.dataDirectory, id.String())
}

func (r *Releases) RetainedReceipt(ctx context.Context, snapshot plugin.Snapshot, record plugin.CommandBinding) (pluginsdk.Receipt, error) {
	server, ok := snapshot.Selected.Server(record.Server)
	if !ok || server.ReceiptDatabase == "" || snapshot.Selected.Isolated() || snapshot.Installation.ServerEnabled(record.Server) ||
		snapshot.Installation.ID() != record.Provider.InstallationID || snapshot.Selected.Digest() != record.Provider.Digest {
		return pluginsdk.Receipt{}, plugin.ErrUnavailable
	}
	data := r.dataRoot(record.Provider.InstallationID)
	if err := unchangedDataRoot(data); err != nil {
		return pluginsdk.Receipt{}, err
	}
	return pluginsqlite.RetainedReceipt(ctx, filepath.Join(data, server.ReceiptDatabase), pluginsdk.CommandID(record.ID), record.Method, record.Input)
}

func unchangedDataRoot(data string) error {
	resolved, err := filepath.EvalSymlinks(data)
	if err != nil {
		return fmt.Errorf("pluginpackage: resolve installation data directory: %w", err)
	}
	if resolved != data {
		return errors.New("pluginpackage: data authority changed")
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		return fmt.Errorf("pluginpackage: open installation data directory: %w", err)
	}
	return root.Close()
}

func (r *Releases) descriptorServer(installation plugin.Installation, release plugin.Release, declared plugin.Server, dir, data string) (mcpserver.Server, error) {
	server, err := declaredServer(installation, release, declared)
	if err != nil {
		return mcpserver.Server{}, err
	}
	server.Connection, err = r.process(installation, release, declared, dir, data)
	if err != nil {
		return mcpserver.Server{}, err
	}
	if err := server.Validate(); err != nil {
		return mcpserver.Server{}, fmt.Errorf("pluginpackage: realize server %q: %w", declared.Name, err)
	}
	return server, nil
}

func (r *Releases) process(installation plugin.Installation, release plugin.Release, declared plugin.Server, dir, data string) (mcpserver.StdioConnection, error) {
	env, err := installation.ServerEnvironment(release, declared.Name)
	if err != nil {
		return mcpserver.StdioConnection{}, err
	}
	env[pluginprocess.RootVariable] = dir
	env[pluginprocess.DataVariable] = data
	if declared.ReceiptDatabase != "" {
		env[pluginprocess.ReceiptDatabaseVariable] = filepath.Join(data, declared.ReceiptDatabase)
	}
	hasPath := false
	for key := range env {
		if strings.EqualFold(key, "PATH") {
			hasPath = true
			break
		}
	}
	if !hasPath {
		env["PATH"] = os.Getenv("PATH")
	}
	entry := filepath.Join(dir, filepath.FromSlash(declared.Entry))
	process := mcpserver.StdioConnection{Dir: dir, Env: mcpserver.PlainSlots(env), Command: entry}
	if declared.Runtime == plugin.Node {
		node, err := r.deployment.Node()
		if err != nil {
			return mcpserver.StdioConnection{}, fmt.Errorf("%w: select node: %w", plugin.ErrUnavailable, err)
		}
		process.Command = node.Command()
		process.Args = node.Arguments(entry)
		process.ExecutionEnvironment = node.Identity()
	} else if len(declared.Args) > 0 {
		expand := strings.NewReplacer("${"+pluginprocess.RootVariable+"}", dir, "${"+pluginprocess.DataVariable+"}", data)
		process.Args = make([]string, len(declared.Args))
		for i, arg := range declared.Args {
			process.Args[i] = expand.Replace(arg)
		}
	}
	return process, nil
}
