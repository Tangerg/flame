package mcp

import (
	"context"
	"errors"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Connections owns the live connections. A successful begin reserves the
// server synchronously. Network work starts after the mutation is published
// and follows the pool's lifetime. Only an accepted sign-in reports an outcome.
type Connections interface {
	Statuses() map[mcpserver.Name]mcpserver.ConnectionStatus
	BeginReconnect(ctx context.Context, target mcpserver.Server, published <-chan struct{}) error
	// Keep an existing connection or attempt for the same configuration.
	EnsureConnection(ctx context.Context, target mcpserver.Server, published <-chan struct{}) error
	Refuse(ctx context.Context, name mcpserver.Name, failure mcpserver.ConnectionFailure) error
	Detach(name mcpserver.Name) error
	DetachAll() error
	ReserveDeletion(mcpserver.Name) (func(), error)
	Programs(context.Context) ([]Program, error)
	CheckLaunch(context.Context, mcpserver.Server) error
	BeginAuthorize(ctx context.Context, name mcpserver.Name, grant AuthorizationGrant, published <-chan struct{}, report func(error)) error
	AuthorizationURL(context.Context, mcpserver.Name, AuthorizationAttemptID) string
	// Probe fails only when it could not ask the server.
	Probe(ctx context.Context, server mcpserver.Server) (mcpserver.ConnectionStatus, error)
	Resources(ctx context.Context, server mcpserver.Server, cursor string) (ResourcePage, error)
	ReadResource(ctx context.Context, server mcpserver.Server, uri string) ([]ResourceContent, error)
}

// The Connector supplies the decision before Runtime publishes its live effects
// and completes the local launch authorization and acknowledgement.
type DirectorySettlement struct {
	Connector identity.InstallationID
	Name      mcpserver.Name
	Refusal   error
	Complete  func(context.Context) error
}

// Connector is the installed plugin that owns the directory of the servers and
// the sign-ins to them.
type Connector interface {
	Invalidate()
	Selected(context.Context, identity.InstallationID) (bool, error)
	LaunchDirectory(context.Context) (map[mcpserver.Name]ServerDefinition, error)
	List(context.Context, *mcpserver.Name) ([]ListedServer, error)
	Get(context.Context, mcpserver.Name) (mcpserver.Server, bool, error)
	Save(context.Context, mcpserver.Server, operation.WorkflowSubmission) (*DirectorySettlement, error)
	Remove(context.Context, mcpserver.Server, operation.WorkflowSubmission) (*DirectorySettlement, error)
	RecoverDirectoryChange(context.Context, operation.ReplayClaim) (*DirectorySettlement, error)
	AdmitProbe(context.Context) (identity.InstallationID, func() error, error)
	StartAuthorization(context.Context, mcpserver.Server, AuthorizationAttemptID, operation.WorkflowSubmission) (*AuthorizationStartSettlement, error)
	RecoverAuthorizationStart(context.Context, operation.ReplayClaim) (*AuthorizationStartSettlement, error)
	RestoreCommands(context.Context) error
	RunAuthorizationDelivery(context.Context)
	ReadAuthorization(context.Context, AuthorizationAttemptID) (AuthorizationAttempt, error)
}

type Coordinator struct {
	connector     Connector
	connections   Connections
	mutationMu    sync.Mutex
	invalidations invalidation.Publish

	tasks taskgroup.Group
}

type Config struct {
	Connector     Connector
	Connections   Connections
	Invalidations invalidation.Publish
}

func New(cfg Config) (*Coordinator, error) {
	if err := dependency.Require("mcp", dependency.Set{
		"connector":        cfg.Connector,
		"live connections": cfg.Connections,
		"invalidations":    cfg.Invalidations,
	}); err != nil {
		return nil, err
	}
	return &Coordinator{
		connector:     cfg.Connector,
		connections:   cfg.Connections,
		invalidations: cfg.Invalidations,
	}, nil
}

func (c *Coordinator) BeginShutdown() {
	c.tasks.Cancel()
}

func (c *Coordinator) AwaitShutdown(ctx context.Context) error {
	return c.tasks.Wait(ctx)
}

type mutationScope struct {
	coordinator *Coordinator
	requestCtx  context.Context
	ownerCtx    context.Context
	published   chan struct{}
	finish      func()
	locked      bool
}

func (c *Coordinator) beginMutation(ctx context.Context) (*mutationScope, error) {
	if ctx == nil {
		return nil, errors.New("mcp: mutation context is required")
	}
	ownerCtx, releaseOwner, ok := c.tasks.Attach(ctx)
	if !ok {
		return nil, errClosed
	}
	requestCtx, releaseRequest, ok := c.tasks.AttachLinked(ctx)
	if !ok {
		releaseOwner()
		return nil, errClosed
	}
	c.mutationMu.Lock()
	if err := requestCtx.Err(); err != nil {
		c.mutationMu.Unlock()
		releaseRequest()
		releaseOwner()
		return nil, err
	}
	return &mutationScope{
		coordinator: c,
		requestCtx:  requestCtx,
		ownerCtx:    ownerCtx,
		published:   make(chan struct{}),
		finish: func() {
			releaseRequest()
			releaseOwner()
		},
		locked: true,
	}, nil
}

func (m *mutationScope) unlock() {
	if m != nil && m.locked {
		m.locked = false
		m.coordinator.mutationMu.Unlock()
	}
}

func (m *mutationScope) close() {
	if m == nil || m.finish == nil {
		return
	}
	m.unlock()
	close(m.published)
	m.finish()
	m.finish = nil
}
