package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginprocess "github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/sandbox"
)

// Realize reports what this host can use of a release. It reads no package
// files: every list asks for it, and each use proves what it reads.
func (r *Releases) Realize(ctx context.Context, release plugin.Release) (plugins.Realization, error) {
	intact, err := r.intact(ctx, release.Digest())
	if err != nil {
		return "", err
	}
	if !intact {
		return plugins.RealizationUnavailable, nil
	}
	if backend, serves := release.Backend(); serves && !r.hosts(backend, release.Isolated()) {
		return plugins.RealizationUnsupported, nil
	}
	return plugins.RealizationAvailable, nil
}

func (r *Releases) hosts(backend plugin.Backend, isolated bool) bool {
	if !backend.RunsOn(plugin.Target{OS: runtime.GOOS, Arch: runtime.GOARCH}) || isolated && !sandbox.Available() {
		return false
	}
	if backend.Runtime == plugin.Node {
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

// command is what runs a backend from its release directory.
func (r *Releases) command(backend plugin.Backend, directory, data string) (string, []string, error) {
	entry := filepath.Join(directory, filepath.FromSlash(backend.Entry))
	if backend.Runtime == plugin.Node {
		node, err := r.node()
		if err != nil {
			return "", nil, err
		}
		return node.Command(), node.Arguments(entry), nil
	}
	expand := strings.NewReplacer("${"+pluginprocess.RootVariable+"}", directory, "${"+pluginprocess.DataVariable+"}", data)
	args := make([]string, len(backend.Args))
	for index, arg := range backend.Args {
		args[index] = expand.Replace(arg)
	}
	return entry, args, nil
}

// placement tells a process which plugin it runs and where its files are.
func placement(release plugin.Release, directory, data string) []string {
	return []string{
		pluginprocess.NameVariable + "=" + release.Name(),
		pluginprocess.RootVariable + "=" + directory,
		pluginprocess.DataVariable + "=" + data,
	}
}

func environment(installation plugin.Installation, release plugin.Release, directory, data string) ([]string, error) {
	configured, err := installation.Environment(release)
	if err != nil {
		return nil, err
	}
	entries := placement(release, directory, data)
	pathed := false
	for key, value := range configured {
		pathed = pathed || strings.EqualFold(key, "PATH")
		entries = append(entries, key+"="+value)
	}
	if !pathed {
		entries = append(entries, "PATH="+os.Getenv("PATH"))
	}
	slices.Sort(entries)
	return entries, nil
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

func (r *Releases) dataRoot(id identity.InstallationID) string {
	return filepath.Join(r.dataDirectory, id.String())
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
