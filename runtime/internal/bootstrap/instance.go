package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
)

type InstanceConfig struct {
	UserHome             string
	DefaultWorkspacePath string
	DataDirectory        string
	ConfigDirectories    []string
	Build                string
}

type Instance struct {
	application *runtimeApplication
	lifetime    *runtimeLifetime
}

func OpenInstance(ctx context.Context, cfg InstanceConfig) (*Instance, config.Settings, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, config.Settings{}, err
	}
	assembly, settings, err := prepareInstance(ctx, cfg)
	if err != nil {
		return nil, config.Settings{}, err
	}
	lifetime := newRuntimeLifetime(context.Background(), assembly.resources)
	host, err := assemble(ctx, assembly, lifetime, buildToolEnvironment)
	if err != nil {
		return nil, config.Settings{}, err
	}
	if err := host.start(ctx, cfg.Build); err != nil {
		return nil, config.Settings{}, errors.Join(err, host.Close())
	}
	return host, settings, nil
}

func prepareInstance(ctx context.Context, cfg InstanceConfig) (_ assemblyConfig, _ config.Settings, err error) {
	deployment, executable, err := localruntime.CurrentDistribution()
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	preset, err := readDistributionPreset(deployment.PluginDirectory())
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	directory, err := openDataDirectory(ctx, cfg.DataDirectory)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, directory.Close())
		}
	}()
	for index, path := range cfg.ConfigDirectories {
		if path == cfg.DataDirectory {
			cfg.ConfigDirectories[index] = directory.directory
		}
	}
	cfg.DataDirectory = directory.directory

	buildID, err := buildIDFromFile(ctx, executable)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, fmt.Errorf("runtime: %w", err)
	}
	settings, err := config.Load(ctx, cfg.ConfigDirectories, cfg.DataDirectory)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	stores, err := persistence.Open(ctx, persistence.Config{ManagedSecrets: settings.ManagedSecrets, DataDirectory: cfg.DataDirectory, ValidateDirectory: directory.validate})
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, stores.Close())
		}
	}()

	assembly := composeConfig(settings, stores, buildID, deployment, preset)
	pluginLog, err := openPluginLog(cfg.DataDirectory)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	processRunner, err := managed.NewDaemon(deployment.RunnerExecutable(), filepath.Join(cfg.DataDirectory, "runner"), runnerStartTimeout, pluginLog)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, errors.Join(err, pluginLog.Close())
	}
	assembly.processRunner = processRunner
	assembly.closeProcessRunner = processRunner.Close
	assembly.initializeDistribution = true
	// Persistence and its Frame resources can finish only while this directory is leased.
	assembly.resources = append([]io.Closer{directory, pluginLog}, assembly.resources...)
	assembly.environment = os.Environ()
	assembly.userHome = cfg.UserHome
	assembly.defaultWorkspacePath = cfg.DefaultWorkspacePath
	return assembly, settings, nil
}

func (i *Instance) start(ctx context.Context, build string) error {
	if err := i.application.recoverStartup(ctx); err != nil {
		return err
	}
	if err := i.bindEndpoint(build); err != nil {
		return err
	}
	if err := i.Endpoint().RecoverCommands(ctx); err != nil {
		return err
	}
	if err := i.publishHostServices(); err != nil {
		return err
	}
	// Backend host units serve the delivery endpoint only from here on, so only
	// now may uncertain-execution revival query their backends.
	if err := i.recoverExecutions(ctx); err != nil {
		return err
	}
	i.startWorkers()
	return nil
}

const runnerStartTimeout = 10 * time.Second

const developmentVersion = "dev"

// unstampedModuleVersion is Go's build-info placeholder for a main module
// built from a working tree rather than a tagged module.
const unstampedModuleVersion = "(devel)"

func BuildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == unstampedModuleVersion {
		return developmentVersion
	}
	return info.Main.Version
}

func (i InstanceConfig) normalized() (InstanceConfig, error) {
	if i.Build == "" {
		i.Build = BuildVersion()
	}
	for _, path := range []struct {
		name  string
		value *string
	}{
		{name: "user home", value: &i.UserHome},
		{name: "default workspace path", value: &i.DefaultWorkspacePath},
		{name: "data directory", value: &i.DataDirectory},
	} {
		cleaned, err := absolutePath(path.name, *path.value)
		if err != nil {
			return InstanceConfig{}, err
		}
		*path.value = cleaned
	}
	if len(i.ConfigDirectories) == 0 {
		return InstanceConfig{}, errors.New("runtime: at least one config directory is required")
	}
	directories := make([]string, len(i.ConfigDirectories))
	for index, directory := range i.ConfigDirectories {
		cleaned, err := absolutePath("config directory", directory)
		if err != nil {
			return InstanceConfig{}, err
		}
		directories[index] = cleaned
	}
	i.ConfigDirectories = directories
	return i, nil
}

func absolutePath(name, value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("runtime: %s is required", name)
	}
	if !filepath.IsAbs(value) {
		return "", fmt.Errorf("runtime: %s must be absolute", name)
	}
	return filepath.Clean(value), nil
}

func (i *Instance) Endpoint() *delivery.Endpoint {
	return i.lifetime.delivery
}

func (i *Instance) PluginControl() http.Handler { return i.application.pluginControl }

// recoverExecutions leaves an execution whose source is not available yet to
// the recovery worker.
func (i *Instance) recoverExecutions(ctx context.Context) error {
	err := i.application.recoverUncertainExecutions(ctx)
	if errors.Is(err, framehost.ErrRecoveryRequired) || errors.Is(err, ownership.ErrRecoveryPending) {
		return nil
	}
	return err
}
