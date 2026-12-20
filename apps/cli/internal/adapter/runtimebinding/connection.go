package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

type Config struct {
	ProductRoot string
	RemoteToken string
}

type Connection struct {
	client    *runtimeclient.Client
	discovery protocol.DiscoverResponse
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

	connection := &Connection{
		client: binding,
	}
	discovery, err := connection.client.Discover(ctx)
	if err == nil {
		err = validateDiscovery(discovery)
	}
	if err != nil {
		return nil, errors.Join(classifyError(err), binding.Close())
	}
	connection.discovery = *discovery
	return connection, nil
}

func (r *Connection) commandOptions() protocol.CommandOptions {
	key := string(mutation.NewCommandID())
	return protocol.CommandOptions{
		IdempotencyKey:       key,
		IdempotencyNamespace: r.discovery.Scope,
	}
}

func (r *Connection) commandOptionsFor(commandID authoring.CommandID) (protocol.CommandOptions, error) {
	if commandID == "" {
		return r.commandOptions(), nil
	}
	return r.originalCommandOptions(commandID)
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
		return nil, fmt.Errorf("cannot reach the runtime, check that it is running and verify --runtime-url: %w", err)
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
	return o.connection.client.Close()
}
