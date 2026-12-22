package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginprocess "github.com/Tangerg/flame/sdk/go/plugin/process"
	pluginsqlite "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sandbox"

	"github.com/Tangerg/frame/runtime/distribution"
	"github.com/Tangerg/frame/sdk/go"
)

func (r *Releases) Prepare(ctx context.Context, installation plugin.Installation, release plugin.Release) error {
	if !installation.Enabled() {
		return nil
	}
	lease, err := r.content.Acquire(ctx, release.Digest())
	if err != nil {
		return fmt.Errorf("pluginpackage: prepare release %s: %w", release.Digest(), err)
	}
	if err := lease.Close(); err != nil {
		return fmt.Errorf("pluginpackage: close release %s: %w", release.Digest(), err)
	}
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	for _, server := range release.Servers() {
		if installation.ServerEnabled(server.Name) {
			return r.prepareData(installation.ID())
		}
	}
	return nil
}

func (r *Releases) Server(ctx context.Context, installation plugin.Installation, release plugin.Release, local mcpserver.ServerName, reach plugins.Reach) (_ mcpserver.Server, _ bool, err error) {
	declared, found := release.Server(local)
	if !found {
		return mcpserver.Server{}, false, nil
	}
	dir, err := r.Root(release.Digest())
	if err != nil {
		return mcpserver.Server{}, false, fmt.Errorf("pluginpackage: release directory: %w", err)
	}
	data := r.dataRoot(installation.ID())
	server, err := r.descriptorServer(installation, release, declared, dir, data)
	if err != nil || reach == plugins.Declared || !server.Enabled {
		return server, err == nil, err
	}
	if reach != plugins.Dispatchable {
		return mcpserver.Server{}, false, fmt.Errorf("pluginpackage: unknown server reach %d", reach)
	}
	lease, err := r.content.Acquire(ctx, release.Digest())
	if err != nil {
		if cause := frame.ContextError(ctx); cause != nil {
			return mcpserver.Server{}, false, errors.Join(err, cause)
		}
		return mcpserver.Server{}, false, fmt.Errorf("%w: verify release %s: %w", plugin.ErrUnavailable, release.Digest(), err)
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if _, err := selectedVariant(lease.Snapshot().Manifest, declared.Name); err != nil {
		return mcpserver.Server{}, false, err
	}
	if err := r.realizeBackend(ctx, declared, data, release.Isolated()); err != nil {
		return mcpserver.Server{}, false, fmt.Errorf("%w: server %q backend: %w", plugin.ErrUnavailable, declared.Name, err)
	}
	return server, true, nil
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

func (r *Releases) Realize(ctx context.Context, installation plugin.Installation, release plugin.Release) (_ plugins.Realization, err error) {
	lease, err := r.content.Acquire(ctx, release.Digest())
	switch {
	case err == nil:
	case errors.Is(err, distribution.ErrIntegrity), errors.Is(err, frame.ErrInvalid), errors.Is(err, fs.ErrNotExist):
		return plugins.Realization{Release: plugins.ReleaseUnavailable}, nil
	default:
		return plugins.Realization{}, fmt.Errorf("pluginpackage: acquire release %s: %w", release.Digest(), err)
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	result := plugins.Realization{Release: plugins.ReleaseAvailable}
	data := r.dataRoot(installation.ID())
	for _, declared := range release.Servers() {
		if err := frame.ContextError(ctx); err != nil {
			return plugins.Realization{}, err
		}
		if _, err := selectedVariant(lease.Snapshot().Manifest, declared.Name); err != nil {
			result.UnavailableBackends = append(result.UnavailableBackends, declared.Name)
			continue
		}
		if !installation.ServerEnabled(declared.Name) {
			continue
		}
		if err := r.realizeBackend(ctx, declared, data, release.Isolated()); err != nil {
			if cause := frame.ContextError(ctx); cause != nil {
				return plugins.Realization{}, cause
			}
			result.UnavailableBackends = append(result.UnavailableBackends, declared.Name)
		}
	}
	return result, nil
}

func declaredServer(installation plugin.Installation, release plugin.Release, declared plugin.Server) (mcpserver.Server, error) {
	source, err := installation.ServerSource(release, declared.Name)
	if err != nil {
		return mcpserver.Server{}, err
	}
	return mcpserver.Server{Source: source, Name: declared.Name, Connection: mcpserver.StdioConnection{}, Enabled: installation.ServerEnabled(declared.Name), OnDemand: declared.OnDemand || release.Isolated(), Description: release.Description()}, nil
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

func (r *Releases) realizeBackend(ctx context.Context, declared plugin.Server, data string, isolated bool) error {
	if isolated && !sandbox.Available() {
		return fmt.Errorf("%w: isolated backends require macOS Seatbelt", sandbox.ErrUnavailable)
	}
	if declared.Runtime == plugin.Node {
		node, err := r.deployment.Node()
		if err != nil {
			return err
		}
		if err := node.Verify(ctx); err != nil {
			return err
		}
	}
	return unchangedDataRoot(data)
}
