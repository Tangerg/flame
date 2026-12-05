package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/config"
	"github.com/Tangerg/flame/runtime/internal/delivery"

	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/frame/sdk/go/managed"
)

type InstanceConfig struct {
	UserHome             string
	DefaultWorkspacePath string
	DataDirectory        string
	ConfigDirectories    []string
	ServerInfo           protocol.ServerInfo
}

type Instance struct {
	application *runtimeApplication
	serverInfo  protocol.ServerInfo
	lifetime    *runtimeLifetime
	stores      *persistence.Bundle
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
	if err := host.start(ctx, cfg.serverInfo(), assembly.stores.ValidateDirectory); err != nil {
		return nil, config.Settings{}, errors.Join(err, host.Close())
	}
	host.stores = assembly.stores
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
	cfg.DataDirectory = directory.directory

	buildID, err := buildIDFromFile(executable)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	settings, err := config.Load(cfg.ConfigDirectories)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	stores, err := persistence.Open(ctx, persistence.Config{DataDirectory: cfg.DataDirectory, ValidateDirectory: directory.validate})
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, stores.Close())
		}
	}()

	assembly, err := composeConfig(settings, stores, buildID, deployment, preset)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	if err := seedConfiguredProvider(ctx, stores.Providers, settings); err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	if err := seedUtilityRole(ctx, stores.UtilityRole, settings); err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	processRunner, err := managed.NewDaemon(deployment.RunnerExecutable(), filepath.Join(cfg.DataDirectory, "runner"), runnerStartTimeout)
	if err != nil {
		return assemblyConfig{}, config.Settings{}, err
	}
	assembly.processRunner = processRunner
	assembly.closeProcessRunner = processRunner.Close
	assembly.initializeDistribution = true
	// Persistence and its Frame resources can finish only while this directory is leased.
	assembly.resources = append([]io.Closer{directory}, assembly.resources...)
	assembly.userHome = cfg.UserHome
	assembly.defaultWorkspacePath = cfg.DefaultWorkspacePath
	return assembly, settings, nil
}

func (h *Instance) start(ctx context.Context, serverInfo protocol.ServerInfo, validateDirectory func() error) error {
	if err := h.application.recoverStartup(ctx); err != nil {
		return err
	}
	handler, err := h.application.newDeliveryHandler(serverInfo)
	if err != nil {
		return err
	}
	if err := h.bindEndpoint(handler, h.application.delivery.IdempotencyStore, validateDirectory); err != nil {
		return err
	}
	if err := h.publishCallbacks(); err != nil {
		return err
	}
	// The delivery endpoint published the callback RPC, so background plugins can
	// now activate; only now may uncertain-execution revival query their sessions.
	if err := h.application.recoverUncertainExecutions(ctx); err != nil && !startupRecoveryDeferred(err) {
		return err
	}
	h.lifetime.workersDone = h.application.startWorkers(h.lifetime.context)
	h.serverInfo = serverInfo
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

func (i InstanceConfig) serverInfo() protocol.ServerInfo {
	info := i.ServerInfo
	info.InstanceID = delivery.NewInstanceID()
	if info.Name == "" {
		info.Name = identity.ProductName
	}
	if info.Version == "" {
		info.Version = BuildVersion()
	}
	info.Home = i.UserHome
	info.DefaultWorkspace = protocol.WorkspaceRef{Path: i.DefaultWorkspacePath}
	return info
}

func (i InstanceConfig) normalized() (InstanceConfig, error) {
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

func (i *Instance) ServerInfo() protocol.ServerInfo { return i.serverInfo }

func (i *Instance) CheckStorage(ctx context.Context) error { return i.stores.Ping(ctx) }

func (i *Instance) PluginControl() http.Handler { return i.application.pluginControl }

func (i *Instance) CheckPlugins(context.Context) error { return i.stores.Admission.RecoveryError() }

func startupRecoveryDeferred(err error) bool {
	return errors.Is(err, framehost.ErrRecoveryRequired) || errors.Is(err, errStartupRunRecoveryPending)
}
