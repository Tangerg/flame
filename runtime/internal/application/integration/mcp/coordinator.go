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

type Attempt interface {
	Run() error
	Close()
}

// Connections owns the live connections of the servers.
type Connections interface {
	Statuses() []mcpserver.ConnectionStatus
	BeginReconnect(ctx context.Context, target mcpserver.Server) (Attempt, error)
	// A matching attempt keeps its ownership, so there is no new attempt to run.
	EnsureConnection(ctx context.Context, target mcpserver.Server) (Attempt, error)
	Refuse(ctx context.Context, name mcpserver.Name, failure mcpserver.ConnectionFailure) error
	Detach(name mcpserver.Name) error
	ConfirmDirectory()
	ReserveDeletion(mcpserver.Name) (func(), error)
	Programs(context.Context) ([]Program, error)
	CheckLaunch(context.Context, mcpserver.Server) error
	BeginAuthorize(ctx context.Context, name mcpserver.Name, grant AuthorizationGrant) (Attempt, error)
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
	List(context.Context) ([]mcpserver.Server, error)
	Get(context.Context, mcpserver.Name) (mcpserver.Server, bool, error)
	Save(context.Context, mcpserver.Server, operation.WorkflowSubmission) (*DirectorySettlement, error)
	Remove(context.Context, mcpserver.Server, operation.WorkflowSubmission) (*DirectorySettlement, error)
	RecoverDirectoryChange(context.Context, operation.ReplayClaim) (*DirectorySettlement, error)
	AdmitProbe(context.Context) (identity.InstallationID, func() error, error)
	StartAuthorization(context.Context, mcpserver.Server, AuthorizationAttemptID, operation.WorkflowSubmission) (*AuthorizationStartSettlement, error)
	RecoverAuthorizationStart(context.Context, operation.ReplayClaim) (*AuthorizationStartSettlement, error)
	RestoreCommands(context.Context) error
	RunAuthorizationDelivery(context.Context)
	CurrentAuthorizations(context.Context) (map[mcpserver.Name]AuthorizationAttemptID, error)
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
	m.finish()
	m.finish = nil
}
