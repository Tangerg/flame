package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/httpguard"
)

type Config struct {
	OpenWorkbench func(settings.Runtime, string) (*workbench.Store, error)
	ProductRoot   string
	RemoteToken   string
}

type Connection struct {
	client        *runtimeclient.Client
	loopback      bool
	discovery     protocol.DiscoverResponse
	policy        mutation.ReplayPolicy
	mu            sync.Mutex
	openWorkbench func() (*workbench.Store, error)
	authoring     *workbench.Store
}

func openConnection(ctx context.Context, cfg Config, target settings.Runtime) (*Connection, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	token := cfg.RemoteToken
	if token == "" && target.Endpoint == localruntime.DefaultOrigin {
		data, err := localruntime.DataDirectoryUnder(cfg.ProductRoot)
		if err != nil {
			return nil, err
		}
		local, err := localruntime.ReadToken(data.LocalTokenPath())
		switch {
		case err == nil:
			token = local.Value()
		case !errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("read local Runtime token: %w", err)
		}
	}
	binding, err := runtimeclient.Connect(ctx, runtimeclient.RemoteConfig{Endpoint: target.Endpoint, Token: token})
	if err != nil {
		return nil, classifyError(err)
	}

	endpoint, err := httpguard.ParseEndpoint(target.Endpoint)
	if err != nil {
		return nil, errors.Join(err, binding.Close())
	}
	connection := &Connection{client: binding, loopback: endpoint.Loopback()}
	discovery, err := connection.client.Discover(ctx)
	if err == nil {
		err = validateDiscovery(discovery)
	}
	if err != nil {
		return nil, errors.Join(classifyError(err), binding.Close())
	}
	if cfg.OpenWorkbench == nil {
		return nil, errors.Join(errors.New("runtime workbench is not configured"), binding.Close())
	}
	connection.policy, err = mutation.NewReplayPolicy(discovery.ServerCapabilities, time.Now)
	if err != nil {
		return nil, errors.Join(err, binding.Close())
	}
	connection.openWorkbench = func() (*workbench.Store, error) { return cfg.OpenWorkbench(target, discovery.Scope) }
	connection.discovery = *discovery
	return connection, nil
}

func (r *Connection) CommandStore() (*workbench.Store, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.openWorkbench == nil {
		return nil, conversation.ErrDisconnected
	}
	if r.authoring == nil {
		store, err := r.openWorkbench()
		if err != nil {
			return nil, err
		}
		if store == nil {
			return nil, workbench.ErrUnavailable
		}
		r.authoring = store
	}
	return r.authoring, nil
}

func (r *Connection) originalCommandOptions(commandID authoring.CommandID) (protocol.CommandOptions, error) {
	if err := commandID.Validate(); err != nil {
		return protocol.CommandOptions{}, err
	}
	return protocol.CommandOptions{
		IdempotencyKey:       string(commandID),
		IdempotencyNamespace: r.discovery.Scope,
	}, nil
}

func validateDiscovery(discovery *protocol.DiscoverResponse) error {
	if discovery == nil {
		return fmt.Errorf("%w: discovery response is nil", conversation.ErrIncompatibleRuntime)
	}
	if discovery.Revision != protocol.Version {
		return fmt.Errorf(
			"%w: runtime serves %s, CLI requires %s",
			conversation.ErrIncompatibleRuntime,
			discovery.Revision, protocol.Version,
		)
	}
	for _, method := range []string{"sessions.watch", "runtime.watch", "shells.watch"} {
		if !slices.Contains(discovery.Methods, method) {
			return fmt.Errorf("%w: runtime does not offer %s", conversation.ErrIncompatibleRuntime, method)
		}
	}
	return nil
}

type Owner struct {
	mu         sync.Mutex
	config     Config
	connection *Connection
	target     settings.Runtime
	closing    bool
}

func NewOwner(config Config) *Owner {
	return &Owner{config: config}
}

func (o *Owner) Connection(ctx context.Context, target settings.Runtime) (*Connection, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closing {
		return nil, conversation.ErrDisconnected
	}
	if o.connection != nil {
		if target != o.target {
			return nil, errors.New("runtime target cannot change during a CLI process")
		}
		return o.connection, nil
	}
	opened, err := openConnection(ctx, o.config, target)
	if errors.Is(err, conversation.ErrDisconnected) {
		reason := err
		if request, ok := errors.AsType[*url.Error](err); ok {
			reason = request.Err
		}
		return nil, fmt.Errorf("%w at %s, check that it is running and verify --runtime-url: %w",
			conversation.ErrDisconnected, target.Endpoint, reason)
	}
	refusal, refused := errors.AsType[*runtimeclient.TransportError](err)
	if refused && refusal.Problem == nil || errors.Is(err, protocol.ErrInvalidResponse) {
		return nil, fmt.Errorf("%s does not answer like a Flame Runtime, verify --runtime-url: %w", target.Endpoint, err)
	}
	if err != nil {
		return nil, err
	}
	o.connection = opened
	o.target = target
	return opened, nil
}

func (r *Connection) requireFeature(name string) error {
	if r.SupportsFeature(name) {
		return nil
	}
	return fmt.Errorf("%w: runtime capability %q is unavailable", conversation.ErrIncompatibleRuntime, name)
}

func (o *Owner) Close() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closing {
		return nil
	}
	o.closing = true
	if o.connection == nil {
		return nil
	}
	connection := o.connection
	err := connection.client.Close()
	connection.mu.Lock()
	defer connection.mu.Unlock()
	connection.openWorkbench = nil
	if connection.authoring != nil {
		err = errors.Join(err, connection.authoring.Close())
	}
	return err
}
