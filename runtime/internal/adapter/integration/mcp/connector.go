package mcp

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type connectorStore interface {
	PrepareDirectoryChange(context.Context, mcpapp.PendingDirectoryChange, *mcpserver.Server) (mcpapp.PendingDirectoryChange, error)
	PendingDirectoryChange(context.Context, operation.ReplayClaim) (mcpapp.PendingDirectoryChange, bool, error)
	PendingDirectoryChanges(context.Context) ([]mcpapp.PendingDirectoryChange, error)
	CompleteDirectoryChange(context.Context, mcpapp.PendingDirectoryChange, bool, []byte) error
	PrepareAuthorizationStart(context.Context, mcpapp.PendingAuthorizationStart) error
	PendingAuthorizationStart(context.Context, operation.ReplayClaim) (mcpapp.PendingAuthorizationStart, bool, error)
	PendingAuthorizationStarts(context.Context) ([]mcpapp.PendingAuthorizationStart, error)
	CompleteAuthorizationStart(context.Context, mcpapp.PendingAuthorizationStart, bool, []byte) error
	AuthorizationRoute(context.Context, mcpapp.AuthorizationAttemptID) (mcpapp.AuthorizationRoute, bool, error)
	LatestAuthorizations(context.Context, plugin.BindingChoice, string, *mcpserver.Name) (map[mcpserver.Name]mcpapp.AuthorizationAttemptID, error)
	AuthorizationConnectors(context.Context) ([]plugin.BindingChoice, error)
	RecordAuthorizationFinish(context.Context, mcpapp.AuthorizationFinish) error
	PendingAuthorizationFinishes(context.Context) ([]mcpapp.PendingAuthorizationFinish, error)
	CompleteAuthorizationFinish(context.Context, mcpapp.AuthorizationAttemptID) error
	OpenGrant(context.Context, identity.InstallationID, mcpserver.Name, string) (mcpapp.LaunchGrant, bool, error)
}

type ConnectorReceipts struct {
	Directory     func(mcpapp.DirectoryResult, error) ([]byte, error)
	Authorization func(mcpapp.AuthorizationAttempt, error) ([]byte, error)
}

// Connector reaches the plugin that keeps the servers which the user connected.
type Connector struct {
	publish           invalidation.Publish
	authorizationMu   sync.Mutex
	recovered         map[plugin.BindingChoice]string
	host              framehost.Host
	backends          *backendadapter.Backends
	installations     plugins.Store
	selections        plugins.SelectionStore
	vault             connectorStore
	receipts          ConnectorReceipts
	methods           connectormcp.Methods
	epoch             atomic.Pointer[string]
	authorizationWork chan struct{}
}

func NewConnector(host framehost.Host, backends *backendadapter.Backends, installations plugins.Store, selections plugins.SelectionStore, vault connectorStore, receipts ConnectorReceipts, publish invalidation.Publish) (*Connector, error) {
	if !host.Valid() {
		return nil, errors.New("mcp: the connector requires a Frame host")
	}
	if err := dependency.Require("mcp: connector", dependency.Set{
		"backends":               backends,
		"installation store":     installations,
		"selection store":        selections,
		"vault":                  vault,
		"directory receipts":     receipts.Directory,
		"authorization receipts": receipts.Authorization,
		"invalidations":          publish,
	}); err != nil {
		return nil, err
	}
	m, err := connectormcp.NewMethods()
	if err != nil {
		return nil, err
	}
	connector := &Connector{
		recovered:         make(map[plugin.BindingChoice]string),
		host:              host,
		backends:          backends,
		installations:     installations,
		selections:        selections,
		vault:             vault,
		methods:           m,
		receipts:          receipts,
		publish:           publish,
		authorizationWork: make(chan struct{}, 1),
	}
	connector.Invalidate()
	return connector, nil
}

func (c *Connector) RestoreCommands(ctx context.Context) error {
	return errors.Join(
		c.deliverAuthorizationFinishes(ctx),
		c.restoreDirectoryChanges(ctx),
		c.restoreAuthorizationStarts(ctx),
		c.restoreAuthorizationEpochs(ctx),
	)
}

type connectorUse struct {
	epoch  string
	source plugin.ContributionSource
	lease  *backendadapter.Lease
}

func (c *Connector) resolve(ctx context.Context) (plugins.RoleResolution, error) {
	return plugins.ResolveRole(ctx, c.host, c.installations, c.selections, c.methods.Contract, mcpconnector.Reference)
}

func (c *Connector) acquire(ctx context.Context) (*connectorUse, error) {
	resolved, err := c.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return c.open(ctx, resolved)
}

// The connector keeps its directory, attempts and receipts across releases, so
// whichever release its installation runs settles a retained command.
func (c *Connector) acquireOriginal(ctx context.Context, connector plugin.BindingChoice) (*connectorUse, error) {
	resolved, err := plugins.ResolveChoice(ctx, c.host, c.installations, c.methods.Contract, connector)
	if err != nil {
		return nil, err
	}
	return c.open(ctx, resolved)
}

func (c *Connector) open(ctx context.Context, resolved plugins.RoleResolution) (*connectorUse, error) {
	chosen, err := resolved.Required()
	if err != nil {
		return nil, err
	}
	source, lease, err := c.backends.BorrowContribution(ctx, chosen)
	if err != nil {
		return nil, err
	}
	return &connectorUse{epoch: *c.epoch.Load(), source: source, lease: lease}, nil
}

func (u *connectorUse) invocation(ctx context.Context) (framecall.Invocation, error) {
	return operation.Capture(ctx, plugin.InstallationTarget(u.source.Installation))
}

func connectorQuery[P, R any](ctx context.Context, u *connectorUse, m frame.TypedMethod[P, R], input P) (R, error) {
	var zero R
	if operation.Identity(ctx) == "" {
		ctx = operation.Start(ctx, extension.Automatic, m.Method().Name(), "")
	}
	invocation, err := u.invocation(ctx)
	if err != nil {
		return zero, err
	}
	if ctx, err = framecall.WithInvocation(ctx, invocation); err != nil {
		return zero, err
	}
	return backendadapter.Invoke(ctx, u.lease, u.source.Contribution, m, input)
}

func (c *Connector) entries(ctx context.Context, u *connectorUse, name string) (map[mcpserver.Name]mcpconnector.Entry, error) {
	directory, err := connectorQuery(ctx, u, c.methods.List, mcpconnector.Selector{Name: name})
	if err != nil {
		return nil, err
	}
	entries := make(map[mcpserver.Name]mcpconnector.Entry, len(directory.Entries))
	for _, entry := range directory.Entries {
		serverName, err := mcpserver.ParseName(entry.Name)
		if err != nil {
			return nil, errors.Join(mcpapp.ErrInvalidServerConfiguration, err)
		}
		if entry.Revision == "" || entry.LaunchGrant == "" || name != "" && entry.Name != name {
			return nil, mcpapp.ErrInvalidServerConfiguration
		}
		if _, duplicate := entries[serverName]; duplicate {
			return nil, mcpapp.ErrInvalidServerConfiguration
		}
		entries[serverName] = entry
	}
	return entries, nil
}

func (c *Connector) materialize(ctx context.Context, u *connectorUse, name mcpserver.Name, revision string, settings mcpconnector.Settings) (mcpserver.Server, error) {
	grant, found, err := c.vault.OpenGrant(ctx, u.source.Installation, name, settings.LaunchGrant)
	if err != nil {
		return mcpserver.Server{}, err
	}
	if !found {
		return mcpserver.Server{}, fmt.Errorf("%w: %s has no launch grant", mcpapp.ErrInvalidServerConfiguration, name)
	}
	if grant.Proposal != nil {
		if err := c.verifyGrant(ctx, u, *grant.Proposal, settings.LaunchGrant, revision); err != nil {
			return mcpserver.Server{}, err
		}
	}
	s := mcpserver.Server{
		DirectoryRevision: revision, Name: name, Connector: u.source.Installation, Connection: grant.Connection,
		Enabled: settings.Enabled, Description: settings.Description, HandshakeMS: settings.HandshakeMS,
	}
	if err := s.Validate(); err != nil {
		return mcpserver.Server{}, errors.Join(mcpapp.ErrInvalidServerConfiguration, err)
	}
	return s, nil
}

// use reads from the connector. Without one there are no servers to read. A
// failed release is reported with the operation's own result.
func (c *Connector) use(ctx context.Context, operate func(*connectorUse) error) (err error) {
	resolved, err := c.resolve(ctx)
	if err != nil || resolved.Availability != plugin.Available {
		return err
	}
	u, err := c.open(ctx, resolved)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, u.lease.Close()) }()
	return operate(u)
}

func (c *Connector) LaunchDirectory(ctx context.Context) (map[mcpserver.Name]mcpapp.ServerDefinition, error) {
	var definitions map[mcpserver.Name]mcpapp.ServerDefinition
	err := c.use(ctx, func(u *connectorUse) error {
		entries, err := c.entries(ctx, u, "")
		if err != nil {
			return err
		}
		definitions = make(map[mcpserver.Name]mcpapp.ServerDefinition, len(entries))
		for name, entry := range entries {
			server, err := c.materialize(ctx, u, name, entry.Revision, entry.Settings)
			definitions[name] = mcpapp.ServerDefinition{Server: server, Err: err}
		}
		return nil
	})
	return definitions, err
}

func (c *Connector) List(ctx context.Context, only *mcpserver.Name) ([]mcpapp.ListedServer, error) {
	var servers []mcpapp.ListedServer
	err := c.use(ctx, func(u *connectorUse) error {
		var selector string
		if only != nil {
			selector = only.String()
		}
		entries, err := c.entries(ctx, u, selector)
		if err != nil || len(entries) == 0 {
			return err
		}
		latest, err := c.vault.LatestAuthorizations(ctx, u.source.Choice(), u.epoch, only)
		if err != nil {
			return err
		}
		servers = make([]mcpapp.ListedServer, 0, len(entries))
		for name, entry := range entries {
			server, err := c.materialize(ctx, u, name, entry.Revision, entry.Settings)
			if err != nil {
				return err
			}
			listed := mcpapp.ListedServer{Server: server}
			if id, ok := latest[name]; ok {
				attempt, err := c.readAuthorization(ctx, u, id, name, u.epoch)
				if err != nil && !errors.Is(err, mcpapp.ErrAuthorizationAttemptNotFound) {
					return err
				}
				if attempt.Status == mcpapp.AuthorizationAttemptPending {
					listed.CurrentAttemptID = id
				}
			}
			servers = append(servers, listed)
		}
		return nil
	})
	return servers, err
}

func (c *Connector) Get(ctx context.Context, name mcpserver.Name) (mcpserver.Server, bool, error) {
	var server mcpserver.Server
	found := false
	err := c.use(ctx, func(u *connectorUse) error {
		e, ok, err := c.find(ctx, u, name)
		if err != nil || !ok {
			return err
		}
		server, err = c.materialize(ctx, u, name, e.Revision, e.Settings)
		found = err == nil
		return err
	})
	return server, found && err == nil, err
}

func (c *Connector) find(ctx context.Context, u *connectorUse, name mcpserver.Name) (mcpconnector.Entry, bool, error) {
	entries, err := c.entries(ctx, u, name.String())
	entry, found := entries[name]
	return entry, found, err
}

// Selected reports whether the user chose this plugin to keep the servers.
func (c *Connector) Selected(ctx context.Context, installation identity.InstallationID) (bool, error) {
	selection, configured, err := c.selections.Get(ctx, mcpconnector.Reference)
	return configured && selection.Snapshot().Choice.Installation == installation, err
}

func (c *Connector) recoverAuthorizationEpoch(ctx context.Context, u *connectorUse) error {
	c.authorizationMu.Lock()
	defer c.authorizationMu.Unlock()
	connector := u.source.Choice()
	if c.recovered[connector] == u.epoch {
		return nil
	}
	// A recorded outcome must reach its owner before the epoch is retired.
	if err := c.deliverAuthorizationFinishesLocked(ctx, u); err != nil {
		return err
	}
	invocation, err := u.invocation(operation.Start(ctx, extension.Automatic, c.methods.Recover.Method().Name(), u.epoch))
	if err != nil {
		return err
	}
	recovery, err := bindConnectorCommand(u, connector, invocation, c.methods.Recover)
	if err != nil {
		return err
	}
	decision, err := recovery.Call(ctx, mcpconnector.Recovery{Epoch: u.epoch})
	if err != nil {
		return err
	}
	if decision != mcpconnector.Applied {
		return mcpapp.ErrInvalidServerConfiguration
	}
	c.recovered[connector] = u.epoch
	c.publish.Notify(invalidation.ForMCP())
	return nil
}

func (c *Connector) Invalidate() { epoch := rand.Text(); c.epoch.Store(&epoch) }
