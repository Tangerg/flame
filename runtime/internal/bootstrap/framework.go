package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	mcpadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	browseradapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	"github.com/Tangerg/frame/sdk/go"
	framebrowser "github.com/Tangerg/frame/sdk/go/browser"
	"github.com/Tangerg/frame/sdk/go/distribution"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/frame/sdk/go/managed"
	"github.com/Tangerg/frame/sdk/go/process"
)

const (
	maxInstallations          = 128
	pluginProcessCloseTimeout = 10 * time.Second
	browserRealmCapacity      = 64
	browserPendingCapacity    = 4096
	browserProofCapacity      = 4096
	browserMessageBytes       = 4 << 20
	browserPollInterval       = 100 * time.Millisecond
)

type frameworkComposition struct {
	definitions *plugins.FrameworkDefinitions
	host        framehost.Host
	owner       frame.Lifetime
	pool        *mcpadapter.Pool
	installed   *mcpadapter.Installed
	registry    *plugins.Registry
	external    *mcpadapter.ExternalConnector
	browser     *browseradapter.Service
	control     http.Handler
	commands    *plugins.Commands
	ready       <-chan struct{}
}

func (f *frameworkComposition) close(ctx context.Context) error {
	if f.pool != nil {
		f.pool.BeginShutdown()
	}
	// Installed transports can exit only after Frame releases their consumers.
	// The first Host observation can still be waiting for consumer exit proofs.
	observation, hostErr := f.host.Close(ctx)
	_, hostFailure := observation.ResourceState(hostErr)
	_, releaseErr := f.owner.BeginClose(frame.ErrClosed).WaitReleased(ctx)
	var poolErr error
	if f.pool != nil {
		poolErr = f.pool.Shutdown(ctx)
	}
	return errors.Join(hostFailure, releaseErr, poolErr)
}

func buildPluginPackages(cfg assemblyConfig, lifetime *runtimeLifetime) (*pluginpackage.Releases, error) {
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
		Retained: cfg.stores.RetainsPluginContent,
	})
	if err != nil {
		return nil, err
	}
	lifetime.resources = append(lifetime.resources, content.Close)
	return pluginpackage.New(content, filepath.Join(pluginsDirectory, "data"), cfg.stores.PluginReleases, cfg.deployment, delivery.Contract().HasUnaryQuery)
}

func buildBrowser(ctx context.Context, host framehost.Host, stores *persistence.Bundle, packages *pluginpackage.Releases, registry *plugins.Registry) (*framebrowser.Bridge, *browseradapter.Service, error) {
	source, err := browseradapter.NewSource(stores.Installations, packages)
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
	browser, err := browseradapter.New(browseradapter.Config{Bridge: bridge, Registry: registry, ControlEndpoint: runtimehttp.PluginControlPath, ProofCapacity: browserProofCapacity, PreparationCapacity: browserPendingCapacity, PollInterval: browserPollInterval})
	if err != nil {
		return nil, nil, err
	}
	return bridge, browser, nil
}

func startFrameworkHost(ctx context.Context, stores *persistence.Bundle, lifetime *runtimeLifetime, owner frame.Lifetime, permission *mcpadapter.CatalogPermission) (*frameworkComposition, error) {
	lifetime.frameworkCauses = owner.ObserveCloseCauses()
	host, err := framehost.New(ctx, framehost.Config{ReadAcceptedBinding: permission.Read, Authority: stores.Frame, Lifetime: owner, Limits: framehost.Limits{MaxInstallations: maxInstallations}})
	if err != nil {
		return nil, err
	}
	framework := &frameworkComposition{host: host, owner: owner}
	lifetime.resources = append(lifetime.resources, framework.close)
	return framework, nil
}

func buildMCPConnectors(stores *persistence.Bundle, config mcpadapter.InstalledConfig, publish invalidation.Publish) (*mcpadapter.Installed, *mcpadapter.ExternalConnector, error) {
	installed, err := mcpadapter.NewInstalled(config)
	if err != nil {
		return nil, nil, err
	}
	external, err := mcpadapter.NewExternalConnector(installed, stores.Installations, stores.ProviderSelections, stores.MCPServers, mcpadapter.ConnectorReceipts{
		Directory: delivery.EncodeMCPDirectoryReceipt, Authorization: delivery.EncodeMCPAuthorizationReceipt,
	}, publish)
	if err != nil {
		return nil, nil, err
	}
	return installed, external, nil
}

func buildFramework(ctx context.Context, cfg assemblyConfig, lifetime *runtimeLifetime, packages *pluginpackage.Releases, callbacks *pluginmcp.Callbacks, publish invalidation.Publish) (*frameworkComposition, error) {
	commands, err := plugins.NewCommands(cfg.stores.PluginCommands, cfg.stores.Admission)
	if err != nil {
		return nil, err
	}
	callers, err := pluginservices.NewCallerRestorer(commands, cfg.stores.ToolInvocations)
	if err != nil {
		return nil, err
	}
	source, err := mcpadapter.NewProcessSource(cfg.stores.Installations, packages, callbacks, callers)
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
	permission, err := mcpadapter.NewCatalogPermission(cfg.stores.Admission, cfg.stores)
	if err != nil {
		return nil, err
	}
	framework, err := startFrameworkHost(ctx, cfg.stores, lifetime, owner, permission)
	if err != nil {
		return nil, err
	}
	host := framework.host
	profile, err := managed.New(managed.Config{Supervisor: cfg.processRunner, Host: host, Source: programs, CloseTimeout: pluginProcessCloseTimeout, Protocol: source, MaxFrameBytes: process.MaxFrameBytes()})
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
	bridge, browser, err := buildBrowser(ctx, host, cfg.stores, packages, registry)
	if err != nil {
		return nil, err
	}
	framework.definitions, err = plugins.NewFrameworkDefinitions(host, profile.Profile())
	if err != nil {
		return nil, err
	}
	if err := restoreFramework(ctx, cfg.stores, framework.definitions); err != nil {
		return nil, err
	}
	recovery := &frameworkRecovery{stores: cfg.stores, process: profile, owner: owner, pending: true, ready: make(chan struct{})}
	if err := recovery.restore(ctx); err != nil && !errors.Is(err, framehost.ErrRecoveryRequired) {
		return nil, err
	}
	if cfg.initializeDistribution {
		if err := initializeFirstPartyPlugins(ctx, cfg.stores, framework.definitions, packages, cfg.deployment.PluginDirectory(), cfg.distribution); err != nil {
			return nil, err
		}
	}
	installed, external, err := buildMCPConnectors(cfg.stores, mcpadapter.InstalledConfig{
		Host: host, Source: source, Registry: registry, Lifetime: owner,
		Permission: permission, Ready: recovery.ready,
	}, publish)
	if err != nil {
		return nil, err
	}
	framework.installed = installed
	framework.registry = registry
	framework.external = external
	framework.browser = browser
	framework.control = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		bridge.Handler().ServeHTTP(writer, request)
		_ = recovery.restore(request.Context())
	})
	framework.commands = commands
	framework.ready = recovery.ready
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
	mu      sync.Mutex
	stores  *persistence.Bundle
	process *managed.Driver
	owner   frame.Lifetime
	pending bool
	ready   chan struct{}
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
	// Browser executions of an earlier authority epoch may stay unproven: their
	// Realms resume with cleanup-only credentials and cannot admit work, and a
	// reloaded or closed window never sends their original proofs. Their execution
	// protection still retains the release content they were planned from.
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
		r.pending = false
		close(r.ready)
	}
	return err
}
