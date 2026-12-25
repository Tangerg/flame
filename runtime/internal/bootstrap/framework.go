package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	mcpadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	browseradapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framebrowser "github.com/Tangerg/frame/runtime/browser"
	"github.com/Tangerg/frame/runtime/distribution"
	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
	frametransport "github.com/Tangerg/frame/runtime/transport"
	frame "github.com/Tangerg/frame/sdk/go"
	framewire "github.com/Tangerg/frame/sdk/go/wire"
)

const (
	pluginProcessCloseTimeout = 10 * time.Second
	windowExitTimeout         = 3 * time.Second
	browserRealmCapacity      = 64
	browserPendingCapacity    = 4096
	browserMessageBytes       = 4 << 20
)

type frameworkComposition struct {
	definitions *plugins.FrameworkDefinitions
	catalogs    plugins.Catalogs
	host        framehost.Host
	owner       frame.Lifetime
	pool        *mcpadapter.Pool
	backends    *backend.Backends
	hostUnits   *backend.Host
	registry    *plugins.Registry
	external    *mcpadapter.ExternalConnector
	browser     *browseradapter.Service
	control     http.Handler
	commands    *plugins.Commands
	recovery    *frameworkRecovery
}

func (f *frameworkComposition) close(ctx context.Context) error {
	if f.pool != nil {
		f.pool.BeginShutdown()
	}
	// Installed transports can exit only after Frame releases their consumers.
	// The first Host observation can still be waiting for consumer exit proofs.
	observation, hostErr := f.host.Close(ctx)
	_, hostFailure := observation.ResourceState(hostErr)
	closing := f.owner.BeginClose(frame.ErrClosed)
	windowsErr := f.awaitWindows(ctx, closing)
	_, releaseErr := closing.WaitReleased(ctx)
	var backendsErr, poolErr error
	if f.backends != nil {
		backendsErr = f.backends.Shutdown(ctx)
	}
	if f.pool != nil {
		poolErr = f.pool.Shutdown(ctx)
	}
	return errors.Join(hostFailure, windowsErr, releaseErr, backendsErr, poolErr)
}

// awaitWindows lets open windows prove their exits. One that stays silent is
// gone or asleep, and after this stop a sleeping window has to load again anyway.
func (f *frameworkComposition) awaitWindows(ctx context.Context, closing frame.Close) error {
	if f.browser == nil {
		return nil
	}
	exits, cancel := context.WithTimeout(ctx, windowExitTimeout)
	defer cancel()
	if _, err := closing.WaitReleased(exits); exits.Err() == nil {
		return err
	}
	return f.browser.EndDocuments(ctx)
}

func buildPluginPackages(cfg assemblyConfig, lifetime *runtimeLifetime, publish invalidation.Publish) (*pluginpackage.Releases, error) {
	pluginsDirectory := filepath.Join(cfg.stores.DataDirectory, "plugins")
	content, err := distribution.Open(distribution.Config{
		Directory: filepath.Join(pluginsDirectory, "frame"),
		Admission: cfg.stores.Admission,
		Trust: func(_ context.Context, source distribution.Source, _ distribution.Release) error {
			if !filepath.IsAbs(source.Location) {
				return errors.New("plugins: an explicitly selected local package is required")
			}
			return nil
		},
		Retained: cfg.stores.PluginReleases.RetainsContent,
	})
	if err != nil {
		return nil, err
	}
	lifetime.resources = append(lifetime.resources, content.Close)
	return pluginpackage.New(content, filepath.Join(pluginsDirectory, "data"), cfg.stores.PluginReleases, cfg.deployment, delivery.Contract().HasUnaryQuery, publish)
}

func buildBrowser(ctx context.Context, host framehost.Host, stores *persistence.Bundle, registry *plugins.Registry, publish invalidation.Publish) (*framebrowser.Bridge, *browseradapter.Service, error) {
	source, err := browseradapter.NewSource(stores.Installations)
	if err != nil {
		return nil, nil, err
	}
	bridge, err := framebrowser.NewBridge(ctx, framebrowser.BridgeConfig{Host: host, Source: source, PublicConfiguration: source.Configuration, MaxRealms: browserRealmCapacity, MaxPending: browserPendingCapacity, MaxMessageBytes: browserMessageBytes})
	if err != nil {
		return nil, nil, err
	}
	if err := host.RegisterDriver(bridge); err != nil {
		return nil, nil, err
	}
	browser, err := browseradapter.New(browseradapter.Config{Publish: publish, Bridge: bridge, Registry: registry, ControlEndpoint: runtimehttp.PluginControlPath, PreparationCapacity: browserPendingCapacity})
	if err != nil {
		return nil, nil, err
	}
	return bridge, browser, nil
}

func startFrameworkHost(ctx context.Context, stores *persistence.Bundle, lifetime *runtimeLifetime, owner frame.Lifetime, permission *backend.CatalogPermission) (*frameworkComposition, error) {
	lifetime.frameworkCauses = owner.ObserveCloseCauses()
	host, err := framehost.New(ctx, framehost.Config{ReadAcceptedBinding: permission.Read, Authority: stores.Frame, Lifetime: owner, Limits: framehost.Limits{MaxInstallations: plugin.MaxInstallations}, Log: slog.Default()})
	if err != nil {
		return nil, err
	}
	framework := &frameworkComposition{host: host, owner: owner}
	lifetime.resources = append(lifetime.resources, framework.close)
	return framework, nil
}

func buildFramework(ctx context.Context, cfg assemblyConfig, lifetime *runtimeLifetime, packages *pluginpackage.Releases, publish invalidation.Publish) (*frameworkComposition, error) {
	commands, err := plugins.NewCommands(cfg.stores.PluginCommands, cfg.stores.Transactor)
	if err != nil {
		return nil, err
	}
	callers, err := pluginservices.NewCallerRestorer(commands, cfg.stores.ToolInvocations)
	if err != nil {
		return nil, err
	}
	source, err := backend.NewPrograms(cfg.stores.Installations, packages)
	if err != nil {
		return nil, err
	}
	owner := frame.NewLifetime(context.WithoutCancel(lifetime.context))
	programs := managed.Source(source)
	var runnerPrograms *runnerProgramSource
	if cfg.closeProcessRunner != nil {
		runnerPrograms = &runnerProgramSource{source: source, owner: owner}
		programs = runnerPrograms
	}
	permission, err := backend.NewCatalogPermission(cfg.stores.Admission, cfg.stores)
	if err != nil {
		return nil, err
	}
	framework, err := startFrameworkHost(ctx, cfg.stores, lifetime, owner, permission)
	if err != nil {
		return nil, err
	}
	host := framework.host
	profile, err := managed.New(managed.Config{Supervisor: cfg.processRunner, Host: host, Source: programs, CloseTimeout: pluginProcessCloseTimeout, Protocol: frametransport.Stdio{}, MaxFrameBytes: framewire.MaxFrameBytes()})
	if err != nil {
		return nil, err
	}
	if runnerPrograms != nil {
		runnerPrograms.runner, err = ownProcessRunner(owner, profile, cfg.closeProcessRunner)
		if err != nil {
			return nil, err
		}
	}
	if err := host.RegisterDriver(profile); err != nil {
		return nil, err
	}
	registry, err := plugins.NewRegistry(host, cfg.stores.Installations, packages, cfg.stores.ProviderSelections, cfg.stores.PluginCompositions)
	if err != nil {
		return nil, err
	}
	bridge, browser, err := buildBrowser(ctx, host, cfg.stores, registry, publish)
	if err != nil {
		return nil, err
	}
	grants := backend.NewGrants()
	framework.hostUnits, err = backend.NewHost(cfg.stores.Installations, packages, grants, callers)
	if err != nil {
		return nil, err
	}
	framework.definitions, err = plugins.NewFrameworkDefinitions(host, framework.hostUnits.Setup)
	if err != nil {
		return nil, err
	}
	if err := restoreFramework(ctx, cfg.stores, framework.definitions); err != nil {
		return nil, err
	}
	recovery := &frameworkRecovery{stores: cfg.stores, process: profile, owner: owner, pending: true, ready: make(chan struct{})}
	bundled, err := readDistribution(ctx, cfg.deployment.PluginDirectory(), cfg.distribution)
	if err != nil {
		return nil, err
	}
	framework.catalogs = packages.Catalogs(cfg.releaseCatalog, cfg.pluginCatalogs, bundled)
	framework.backends, err = backend.NewBackends(backend.Config{
		Host: host, Plans: registry, Servers: registry, Installations: cfg.stores.Installations, Packages: packages,
		Permission: permission, Grants: grants, Lifetime: owner, Ready: recovery.ready,
		SelectionResources: pluginservices.SelectionResources, Publish: publish,
	})
	if err != nil {
		return nil, err
	}
	framework.external, err = mcpadapter.NewExternalConnector(host, framework.backends, cfg.stores.Installations, cfg.stores.ProviderSelections, cfg.stores.MCPServers, mcpadapter.ConnectorReceipts{
		Directory: delivery.EncodeMCPDirectoryReceipt, Authorization: delivery.EncodeMCPAuthorizationReceipt,
	}, publish)
	if err != nil {
		return nil, err
	}
	recovery.activate = func(ctx context.Context) error {
		if cfg.initializeDistribution {
			if err := bundled.Activate(ctx, framework.definitions, cfg.stores.Installations, packages, cfg.stores.ProviderSelections, cfg.stores.PluginCompositions); err != nil {
				return err
			}
		}
		servers, err := registry.Definitions(ctx)
		if err != nil {
			return fmt.Errorf("runtime: load installed MCP definitions: %w", err)
		}
		if err := framework.backends.Start(servers); err != nil {
			return fmt.Errorf("runtime: start installed backends: %w", err)
		}
		return nil
	}
	framework.registry = registry
	framework.browser = browser
	control := bridge.Handler()
	framework.control = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		control.ServeHTTP(writer, request)
		if err := browser.ObserveControl(context.WithoutCancel(request.Context())); err != nil {
			slog.ErrorContext(request.Context(), "observe browser retention", telemetry.Error(err))
		}
		if err := recovery.restore(request.Context()); err != nil && !errors.Is(err, framehost.ErrRecoveryRequired) {
			slog.ErrorContext(request.Context(), "recover installed backends", telemetry.Error(err))
		}
	})
	framework.commands = commands
	framework.recovery = recovery
	return framework, nil
}

func restoreFramework(ctx context.Context, stores *persistence.Bundle, definitions *plugins.FrameworkDefinitions) error {
	records, err := stores.Frame.Installations(ctx)
	if err != nil {
		return err
	}
	if err := stores.PluginUses.RecoverPrepared(ctx); err != nil {
		return err
	}
	if err := definitions.Restore(ctx, records, stores.PluginReleases); err != nil {
		return fmt.Errorf("plugins: restore original framework records: %w", err)
	}
	return nil
}

type frameworkRecovery struct {
	mu       sync.Mutex
	stores   *persistence.Bundle
	process  *managed.Driver
	owner    frame.Lifetime
	pending  bool
	activate func(context.Context) error
	ready    chan struct{}
}

func (r *frameworkRecovery) restore(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.pending {
		return nil
	}
	work, err := r.owner.Enter(ctx)
	if err != nil {
		return err
	}
	defer work.Finish()
	ctx = work.Context()
	if err := r.process.Recover(ctx); err != nil {
		r.stores.Admission.RequireRecovery(err)
		return errors.Join(framehost.ErrRecoveryRequired, err)
	}
	// Browser executions of an earlier process may stay unproven: their Realms
	// resume with cleanup-only credentials and cannot admit work, and a window
	// that crashed never sends their original proofs. Their execution protection
	// still retains the release content they were planned from.
	err = r.stores.Admission.Recover(ctx, func(ctx context.Context) error {
		attempts, err := r.stores.Frame.PendingAttempts(ctx)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(attempts, func(record framehost.AttemptRecord) bool {
			return record.Attempt.Profile == r.process.Profile()
		}) {
			return framehost.ErrRecoveryRequired
		}
		return nil
	})
	if err == nil {
		err = r.activate(ctx)
	}
	if err == nil {
		r.pending = false
		close(r.ready)
	}
	return err
}
