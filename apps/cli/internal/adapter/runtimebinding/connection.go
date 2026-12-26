package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// TokenVariable is the environment variable with the token of the Runtime.
const TokenVariable = "FLAME_RUNTIME_TOKEN"

type Config struct {
	OpenJournal func(settings.Runtime, mutation.ReplayPolicy) (*journal.Journal, error)
	ProductRoot string
	RemoteToken string
}

// token also names where the token comes from. Without one the Runtime decides.
func (c Config) token(endpoint string) (value, source string, err error) {
	switch {
	case c.RemoteToken != "":
		return c.RemoteToken, TokenVariable, nil
	case endpoint != localruntime.DefaultOrigin:
		return "", "", nil
	}
	data, err := localruntime.DataDirectoryUnder(c.ProductRoot)
	if err != nil {
		return "", "", err
	}
	path := data.LocalTokenPath()
	local, err := localruntime.ReadToken(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", "", nil
	case err != nil:
		return "", "", fmt.Errorf("could not use the token in %s: %w", path, err)
	default:
		return local.Value(), path, nil
	}
}

type Connection struct {
	client      *runtimeclient.Client
	target      settings.Runtime
	discovery   protocol.DiscoverResponse
	policy      mutation.ReplayPolicy
	mu          sync.Mutex
	openJournal func() (*journal.Journal, error)
	journal     *journal.Journal
}

func openConnection(ctx context.Context, cfg Config, target settings.Runtime) (*Connection, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	token, tokenSource, err := cfg.token(target.Endpoint)
	if err != nil {
		return nil, err
	}
	binding, err := runtimeclient.Connect(ctx, runtimeclient.RemoteConfig{Endpoint: target.Endpoint, Token: token})
	if err != nil {
		return nil, refusedStart(target.Endpoint, tokenSource, classifyError(err))
	}

	connection := &Connection{client: binding, target: target}
	discovery, err := connection.client.Discover(ctx)
	if err == nil {
		err = validateDiscovery(discovery)
	}
	if err != nil {
		return nil, errors.Join(refusedStart(target.Endpoint, tokenSource, classifyError(err)), binding.Close())
	}
	connection.policy, err = mutation.NewReplayPolicy(discovery.ServerCapabilities, time.Now)
	if err != nil {
		return nil, errors.Join(err, binding.Close())
	}
	connection.openJournal = func() (*journal.Journal, error) { return cfg.OpenJournal(target, connection.policy) }
	connection.discovery = *discovery
	return connection, nil
}

// Journal opens with the first command, so reading needs no local state.
func (r *Connection) Journal() (*journal.Journal, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.openJournal == nil {
		return nil, conversation.ErrDisconnected
	}
	if r.journal == nil {
		opened, err := r.openJournal()
		if err != nil {
			return nil, err
		}
		r.journal = opened
	}
	return r.journal, nil
}

// NewCommand identifies a change whose caller keeps the command itself.
func (r *Connection) NewCommand() mutation.Command { return r.policy.NewCommand() }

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
		if target != o.connection.target {
			return nil, errors.New("runtime target cannot change during a CLI process")
		}
		return o.connection, nil
	}
	opened, err := openConnection(ctx, o.config, target)
	if err != nil {
		return nil, err
	}
	o.connection = opened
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
	connection.openJournal = nil
	if connection.journal != nil {
		err = errors.Join(err, connection.journal.Close())
	}
	return err
}
