package mcp

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	"github.com/samber/lo"
)

type toolCatalog interface {
	MCPTools() []ToolView
}

type Attempt interface {
	Run() error
	Close()
}

// Realizer owns the live connections of the servers of one origin.
type Realizer interface {
	Statuses() []mcpserver.ConnectionStatus
	BeginReconnect(ctx context.Context, target mcpserver.Server) (Attempt, error)
}

// Connections realizes external servers, which alone need authorization,
// probing and a directory.
type Connections interface {
	Realizer
	// A matching attempt keeps its ownership, so there is no new attempt to run.
	EnsureConnection(ctx context.Context, target mcpserver.Server) (Attempt, error)
	Refuse(ctx context.Context, name mcpserver.ID, failure mcpserver.ConnectionFailure) error
	Detach(name mcpserver.ID) error
	ConfirmExternalDirectory()
	ReserveDeletion(mcpserver.ID) (func(), error)
	Programs(context.Context) ([]Program, error)
	CheckLaunch(context.Context, mcpserver.Server) error
	BeginAuthorize(ctx context.Context, name mcpserver.ID, grant AuthorizationGrant) (Attempt, error)
	AuthorizationURL(context.Context, mcpserver.ID, AuthorizationAttemptID) string
	// Probe fails only when it could not ask the server.
	Probe(ctx context.Context, server mcpserver.Server) (mcpserver.ConnectionStatus, error)
}

type registry interface {
	Definitions(ctx context.Context) ([]mcpserver.Server, error)
	Definition(ctx context.Context, name mcpserver.ID) (mcpserver.Server, bool, error)
}

// The Connector supplies the decision before Runtime publishes its live effects
// and completes the local launch authorization and acknowledgement.
type DirectorySettlement struct {
	Source   mcpserver.Source
	Name     mcpserver.ServerName
	Refusal  error
	Complete func(context.Context) error
}

func (s DirectorySettlement) ServerID() mcpserver.ID { return s.Source.ID(s.Name) }

type directoryStore interface {
	Save(context.Context, mcpserver.Server, operation.WorkflowSubmission) (*DirectorySettlement, error)
	Remove(context.Context, mcpserver.Server, operation.WorkflowSubmission) (*DirectorySettlement, error)
	RecoverDirectoryChange(context.Context, operation.ReplayClaim) (*DirectorySettlement, error)
}

type exposureStore interface {
	ListExposure(ctx context.Context) (tool.ExposurePolicy, error)
	SetToolExposure(ctx context.Context, ref tool.Ref, previous string, choice tool.ExposureChoice) error
}

type ExternalWorkflow interface {
	Invalidate()
	Affected(context.Context, []mcpserver.ID) (bool, error)
	List(context.Context) ([]mcpserver.Server, error)
	AdmitProbe(context.Context) (mcpserver.Source, func() error, error)
	StartAuthorization(context.Context, mcpserver.Server, AuthorizationAttemptID, operation.WorkflowSubmission) (*AuthorizationStartSettlement, error)
	RecoverAuthorizationStart(context.Context, operation.ReplayClaim) (*AuthorizationStartSettlement, error)
	RestoreCommands(context.Context) error
	RunAuthorizationDelivery(context.Context)
	CurrentAuthorizations(context.Context) (map[mcpserver.ServerName]AuthorizationAttemptID, error)
	ReadAuthorization(context.Context, AuthorizationAttemptID) (AuthorizationAttempt, error)
}

type Coordinator struct {
	registry      registry
	directory     directoryStore
	exposureStore exposureStore
	toolCatalog   toolCatalog
	connections   Connections
	backends      Realizer
	mutationMu    sync.Mutex
	external      ExternalWorkflow
	invalidations invalidation.Publish

	tasks taskgroup.Group
}

type Config struct {
	External      ExternalWorkflow
	Registry      registry
	Directory     directoryStore
	ExposureStore exposureStore
	ToolCatalog   toolCatalog
	Connections   Connections
	// Backends realizes installed backends, which follow the installed plugins.
	Backends      Realizer
	Invalidations invalidation.Publish
}

func New(cfg Config) (*Coordinator, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"registry", cfg.Registry}, {"directory", cfg.Directory}, {"exposure store", cfg.ExposureStore},
		{"external workflow", cfg.External},
		{"live connections", cfg.Connections}, {"backends", cfg.Backends}, {"tool catalog", cfg.ToolCatalog},
		{"invalidations", cfg.Invalidations},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("mcp: %s is required", required.name)
		}
	}
	return &Coordinator{
		external:      cfg.External,
		registry:      cfg.Registry,
		directory:     cfg.Directory,
		exposureStore: cfg.ExposureStore,
		toolCatalog:   cfg.ToolCatalog,
		connections:   cfg.Connections,
		backends:      cfg.Backends,
		invalidations: cfg.Invalidations,
	}, nil
}

func (c *Coordinator) realizer(id mcpserver.ID) Realizer {
	if id.Origin().Kind() == mcpserver.OriginInstallation {
		return c.backends
	}
	return c.connections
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
