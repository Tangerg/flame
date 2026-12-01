package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runevent"

	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
)

const clientName = "flame-cli"

func supportedInterruptTypes() []protocol.InterruptType {
	return []protocol.InterruptType{protocol.InterruptApproval, protocol.InterruptQuestion}
}

func requiredRunEventTypes() []runevent.Kind {
	return []runevent.Kind{runevent.SegmentStarted, runevent.SegmentFinished, runevent.ItemStarted, runevent.ItemDelta, runevent.ItemCompleted, runevent.PlanUpdated}
}

type Config struct {
	ProductRoot   string
	ClientVersion string
	RemoteToken   string
}

type Connection struct {
	client  *runtimeclient.Client
	meta    protocol.RequestMeta
	profile Profile
}

var _ changefeed.Source = (*Connection)(nil)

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
		meta:   requestMeta(cfg.ClientVersion),
	}
	discovery, err := connection.client.Discover(ctx, connection.callOptions())
	if err == nil {
		connection.profile, err = NewProfile(discovery, connection.meta.ClientCapabilities)
	}
	if err != nil {
		return nil, errors.Join(classifyError(err), binding.Close())
	}
	return connection, nil
}

func requestMeta(version string) protocol.RequestMeta {
	return protocol.RequestMeta{
		ClientInfo: &protocol.ClientInfo{Name: clientName, Version: version},
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: supportedInterruptTypes(),
		},
	}
}

func (r *Connection) callOptions() protocol.CallOptions {
	return protocol.CallOptions{RequestMeta: r.meta}
}

func (r *Connection) commandOptions() protocol.CommandOptions {
	key := string(mutation.NewCommandID())
	return protocol.CommandOptions{
		RequestMeta: r.meta, IdempotencyKey: key,
		IdempotencyNamespace: r.profile.IdempotencyLimits().Namespace,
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
		RequestMeta: r.meta, IdempotencyKey: string(commandID),
		IdempotencyNamespace: r.profile.IdempotencyLimits().Namespace,
	}, nil
}

func (r *Connection) changeSubscriptionOptions() protocol.SubscriptionOptions {
	return protocol.SubscriptionOptions{RequestMeta: r.meta}
}

func validateDiscovery(discovery *protocol.DiscoverResponse) error {
	if discovery == nil {
		return fmt.Errorf("%w: discovery response is nil", conversation.ErrIncompatibleRuntime)
	}
	if discovery.ProtocolVersion != protocol.Version {
		return fmt.Errorf(
			"%w: runtime serves %s, CLI requires %s",
			conversation.ErrIncompatibleRuntime,
			discovery.ProtocolVersion, protocol.Version,
		)
	}
	if discovery.Capabilities.Limits.RunReplay.Scope != protocol.ReplayScopeRuntimeInstanceRootSegment {
		return fmt.Errorf("%w: unsupported run replay scope %q", conversation.ErrIncompatibleRuntime, discovery.Capabilities.Limits.RunReplay.Scope)
	}
	for _, method := range []string{"runs.start", "runs.resume", "runs.subscribe"} {
		if !slices.Contains(discovery.Capabilities.StreamingMethods, method) {
			return fmt.Errorf("%w: runtime does not stream %s", conversation.ErrIncompatibleRuntime, method)
		}
	}
	for _, eventType := range discovery.Capabilities.RunEvents {
		if _, known := eventType.Reliability(); !known {
			return fmt.Errorf("%w: runtime advertises unsupported run event %q", conversation.ErrIncompatibleRuntime, eventType)
		}
	}
	for _, eventType := range requiredRunEventTypes() {
		if !slices.Contains(discovery.Capabilities.RunEvents, eventType) {
			return fmt.Errorf("%w: runtime does not advertise %s", conversation.ErrIncompatibleRuntime, eventType)
		}
	}
	for _, topic := range discovery.Capabilities.RuntimeTopics {
		if !slices.Contains(changefeed.Topics(), topic) {
			return fmt.Errorf("%w: runtime advertises unsupported change topic %q", conversation.ErrIncompatibleRuntime, topic)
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
	if err != nil {
		return nil, err
	}
	o.connection = opened
	o.target = target
	return opened, nil
}

func (r *Connection) Profile() Profile { return r.profile }

// An accessor that returned a nil pointer would reach a consumer's interface field
// as a non-nil interface and defeat the composition root's availability check.
func (r *Connection) DiagnosticTools() *DiagnosticTools {
	return &DiagnosticTools{runtime: r}
}

func (r *Connection) AuthoringContext() *AuthoringContext {
	return &AuthoringContext{runtime: r}
}

func (r *Connection) Hooks() *Hooks {
	return &Hooks{runtime: r}
}

func (r *Connection) Feedback() *Feedback {
	return &Feedback{runtime: r}
}

func (r *Connection) requireFeature(name string) error {
	if r.profile.Supports(name) {
		return nil
	}
	return fmt.Errorf("%w: runtime capability %q was not negotiated", conversation.ErrIncompatibleRuntime, name)
}

func (o *Owner) Shutdown(_ context.Context) error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closing = true
	if o.connection == nil {
		return nil
	}
	return o.connection.client.Close()
}
