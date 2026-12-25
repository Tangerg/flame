package mcp

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector"

	frame "github.com/Tangerg/frame/sdk/go"

	framehost "github.com/Tangerg/frame/runtime/host"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/samber/lo"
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
	LatestAuthorizations(context.Context, plugin.BindingChoice, string) (map[mcpserver.ServerName]mcpapp.AuthorizationAttemptID, error)
	AuthorizationConnectors(context.Context) ([]plugin.BindingChoice, error)
	RecordAuthorizationFinish(context.Context, mcpapp.AuthorizationFinish) error
	PendingAuthorizationFinishes(context.Context) ([]mcpapp.PendingAuthorizationFinish, error)
	CompleteAuthorizationFinish(context.Context, mcpapp.AuthorizationAttemptID) error
	OpenGrant(context.Context, identity.InstallationID, mcpserver.ServerName, string) (mcpapp.LaunchGrant, bool, error)
}

type ConnectorReceipts struct {
	Directory     func(mcpapp.DirectoryResult, error) ([]byte, error)
	Authorization func(mcpapp.AuthorizationAttempt, error) ([]byte, error)
}

type ExternalConnector struct {
	publish           invalidation.Publish
	authorizationMu   sync.Mutex
	recovered         map[plugin.BindingChoice]string
	host              framehost.Host
	backends          *backend.Backends
	installations     plugins.Store
	selections        plugins.SelectionStore
	vault             connectorStore
	receipts          ConnectorReceipts
	methods           connectormcp.Methods
	epoch             atomic.Pointer[string]
	authorizationWork chan struct{}
}

func NewExternalConnector(host framehost.Host, backends *backend.Backends, installations plugins.Store, selections plugins.SelectionStore, vault connectorStore, receipts ConnectorReceipts, publish invalidation.Publish) (*ExternalConnector, error) {
	if !host.Valid() || backends == nil || lo.IsNil(installations) || lo.IsNil(selections) || lo.IsNil(vault) || receipts.Directory == nil || receipts.Authorization == nil || publish == nil {
		return nil, errors.New("external mcp: backends, stores, receipts and invalidation publisher are required")
	}
	m, err := connectormcp.NewMethods()
	if err != nil {
		return nil, err
	}
	connector := &ExternalConnector{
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

func (c *ExternalConnector) RestoreCommands(ctx context.Context) error {
	return errors.Join(
		c.deliverAuthorizationFinishes(ctx),
		c.restoreDirectoryChanges(ctx),
		c.restoreAuthorizationStarts(ctx),
		c.restoreAuthorizationEpochs(ctx),
	)
}

type connectorUse struct {
	epoch  string
	source plugins.ContributionBinding
	lease  *backend.Lease
}

func (c *ExternalConnector) acquire(ctx context.Context) (*connectorUse, error) {
	b, found, err := plugins.SelectedContribution(ctx, c.host, c.installations, c.selections, c.methods.Contract)
	if err != nil || !found {
		return nil, err
	}
	return c.acquireBinding(ctx, b)
}

// The connector keeps its directory, attempts and receipts across releases, so
// whichever release its installation runs settles a retained command.
func (c *ExternalConnector) acquireOriginal(ctx context.Context, connector plugin.BindingChoice) (*connectorUse, error) {
	resolved, err := plugins.ResolveChoice(ctx, c.host, c.installations, c.methods.Contract, connector)
	if err != nil {
		return nil, err
	}
	if resolved.Availability != plugin.Available {
		return nil, plugin.ErrUnavailable
	}
	return c.acquireBinding(ctx, resolved.Binding)
}

func (c *ExternalConnector) acquireBinding(ctx context.Context, b plugins.ContributionBinding) (*connectorUse, error) {
	lease, err := c.backends.Borrow(ctx, b.ServerID())
	if err != nil {
		return nil, err
	}
	if _, err := plugins.OriginalActivation([]plugin.Activation{lease.Activation()}, b.ServerID(), b.Digest); err != nil {
		return nil, errors.Join(err, lease.Close())
	}
	return &connectorUse{epoch: *c.epoch.Load(), source: b, lease: lease}, nil
}

func (u *connectorUse) invocation(ctx context.Context) (framecall.Invocation, error) {
	return operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: u.source.InstallationID().String()})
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
	return backend.Invoke(ctx, u.lease, u.source.ContributionID, m, input)
}

func (c *ExternalConnector) entries(ctx context.Context, u *connectorUse, name string) (wire.Directory, error) {
	directory, err := connectorQuery(ctx, u, c.methods.List, wire.Selector{Name: name})
	if err != nil {
		return wire.Directory{}, err
	}
	seen := make(map[mcpserver.ServerName]struct{}, len(directory.Entries))
	for _, entry := range directory.Entries {
		identity, err := mcpserver.ParseServerName(entry.Name)
		if err != nil {
			return wire.Directory{}, errors.Join(mcpapp.ErrInvalidServerConfiguration, err)
		}
		if entry.Revision == "" || entry.LaunchGrant == "" || name != "" && entry.Name != name {
			return wire.Directory{}, mcpapp.ErrInvalidServerConfiguration
		}
		if _, duplicate := seen[identity]; duplicate {
			return wire.Directory{}, mcpapp.ErrInvalidServerConfiguration
		}
		seen[identity] = struct{}{}
	}
	return directory, nil
}

func (c *ExternalConnector) materialize(ctx context.Context, u *connectorUse, e wire.Entry) (mcpserver.Server, error) {
	name, err := mcpserver.ParseServerName(e.Name)
	if err != nil {
		return mcpserver.Server{}, err
	}
	grant, found, err := c.vault.OpenGrant(ctx, u.source.InstallationID(), name, e.LaunchGrant)
	if err != nil {
		return mcpserver.Server{}, err
	}
	if !found {
		return mcpserver.Server{}, fmt.Errorf("%w: external transport grant is unavailable", mcpapp.ErrInvalidServerConfiguration)
	}
	if grant.Proposal != nil {
		if err := c.verifyGrant(ctx, u, *grant.Proposal, e.LaunchGrant, e.Revision); err != nil {
			return mcpserver.Server{}, err
		}
	}
	source, err := mcpserver.ConnectorSource(u.source.InstallationID())
	if err != nil {
		return mcpserver.Server{}, err
	}
	ms, err := grant.Handshake(e.HandshakeSeconds)
	if err != nil {
		return mcpserver.Server{}, err
	}
	s := mcpserver.Server{
		DirectoryRevision: e.Revision, Name: name, Source: source, Connection: grant.Connection,
		Enabled: e.Enabled, Description: e.Description, HandshakeMS: ms,
	}
	if err := s.Validate(); err != nil {
		return mcpserver.Server{}, errors.Join(mcpapp.ErrInvalidServerConfiguration, err)
	}
	return s, nil
}

// A failed release is reported with the operation's own result. selected
// is false when no connector contribution is selected.
func (c *ExternalConnector) use(ctx context.Context, operate func(*connectorUse) error) (selected bool, err error) {
	u, err := c.acquire(ctx)
	if err != nil || u == nil {
		return false, err
	}
	defer func() { err = errors.Join(err, u.lease.Close()) }()
	return true, operate(u)
}

func (c *ExternalConnector) List(ctx context.Context) ([]mcpserver.Server, error) {
	var servers []mcpserver.Server
	if _, err := c.use(ctx, func(u *connectorUse) error {
		d, err := c.entries(ctx, u, "")
		if err != nil {
			return err
		}
		servers = make([]mcpserver.Server, 0, len(d.Entries))
		for _, e := range d.Entries {
			s, err := c.materialize(ctx, u, e)
			if err != nil {
				return err
			}
			servers = append(servers, s)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return servers, nil
}

func (c *ExternalConnector) Get(ctx context.Context, name mcpserver.ServerName) (mcpserver.Server, bool, error) {
	var server mcpserver.Server
	found := false
	_, err := c.use(ctx, func(u *connectorUse) error {
		e, ok, err := c.find(ctx, u, name)
		if err != nil || !ok {
			return err
		}
		server, err = c.materialize(ctx, u, e)
		found = err == nil
		return err
	})
	return server, found && err == nil, err
}

func (c *ExternalConnector) find(ctx context.Context, u *connectorUse, name mcpserver.ServerName) (wire.Entry, bool, error) {
	d, err := c.entries(ctx, u, name.String())
	if err != nil || len(d.Entries) == 0 {
		return wire.Entry{}, false, err
	}
	return d.Entries[0], true, nil
}

func (c *ExternalConnector) Affected(ctx context.Context, servers []mcpserver.ID) (bool, error) {
	if len(servers) == 0 {
		return false, nil
	}
	selection, configured, err := c.selections.Get(ctx, wire.Reference)
	if err != nil || !configured {
		return false, err
	}
	selected := selection.Snapshot().Choice.Installation
	for _, s := range servers {
		id, ok := s.Origin().Installation()
		if ok && id == selected {
			return true, nil
		}
	}
	return false, nil
}

func (c *ExternalConnector) recoverAuthorizationEpoch(ctx context.Context, u *connectorUse) error {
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
	decision, err := recovery.Call(ctx, wire.Recovery{Epoch: u.epoch})
	if err != nil {
		return err
	}
	if decision != wire.Applied {
		return mcpapp.ErrInvalidServerConfiguration
	}
	c.recovered[connector] = u.epoch
	c.publish.Notify(invalidation.ForMCP())
	return nil
}

func (c *ExternalConnector) Invalidate() { epoch := rand.Text(); c.epoch.Store(&epoch) }
