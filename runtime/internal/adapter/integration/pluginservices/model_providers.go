package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	framehost "github.com/Tangerg/frame/runtime/host"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

type ModelProvidersConfig struct {
	Lifetime      context.Context
	Framework     framehost.Host
	Admission     framehost.Admission
	Installations plugins.Store
	Selections    plugins.SelectionStore
	Backends      *backend.Backends
}

type ModelProviders struct {
	config   ModelProvidersConfig
	contract *plugincontract.Capability
	mu       sync.Mutex
	uses     map[*providerUse]struct{}
	closed   bool
}

func NewModelProviders(config ModelProvidersConfig) (*ModelProviders, error) {
	if config.Lifetime == nil || !config.Framework.Valid() || !config.Admission.Valid() || lo.IsNil(config.Installations) || lo.IsNil(config.Selections) || config.Backends == nil {
		return nil, errors.New("model providers: lifetime, installed sources, admission and backends are required")
	}
	contract, err := modelprovider.Contract()
	if err != nil {
		return nil, err
	}
	owner := &ModelProviders{config: config, contract: contract, uses: make(map[*providerUse]struct{})}
	if err := config.Admission.RegisterUseOwner(framehost.UseOwner{ID: "flame.model-provider-captures", Held: owner.heldReleases}); err != nil {
		return nil, err
	}
	return owner, nil
}

func (p *ModelProviders) heldReleases(_ context.Context, installation frame.InstallationID) ([]framevalue.Digest, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var releases []framevalue.Digest
	for use := range p.uses {
		for _, dependency := range use.binding.Activation.Dependencies() {
			if dependency.InstallationID.Host() == installation {
				releases = append(releases, dependency.Digest)
			}
		}
	}
	return releases, nil
}

func (p *ModelProviders) resolveRole(ctx context.Context, role string) (plugins.RoleResolution, error) {
	return plugins.ResolveRole(ctx, p.config.Framework, p.config.Installations, p.config.Selections, p.contract, role)
}

func implementationOf(resolved plugins.RoleResolution) provider.Implementation {
	return provider.Implementation{Source: resolved.Binding.ContributionSource(), Distributed: resolved.Distributed}
}

func (p *ModelProviders) acquireSelected(ctx context.Context, id string) (*providerUse, provider.Implementation, error) {
	var resolved plugins.RoleResolution
	err := p.config.Admission.Admit(ctx, func(ctx context.Context) error {
		var err error
		resolved, err = p.resolveRole(ctx, extension.ModelProviderRole(id))
		if err != nil {
			return err
		}
		switch resolved.Availability {
		case plugin.Unselected:
			return errors.Join(plugin.ErrUnavailable, modelapp.ErrProviderUnsupported)
		case plugin.Available:
			return nil
		default:
			return plugin.ErrUnavailable
		}
	})
	if err != nil {
		return nil, provider.Implementation{}, err
	}
	use, err := p.acquire(ctx, resolved.Binding)
	return use, implementationOf(resolved), err
}

func (p *ModelProviders) acquire(ctx context.Context, binding plugins.ContributionBinding) (*providerUse, error) {
	if !binding.Activation.Valid() {
		activation, err := p.config.Backends.Activation(ctx, binding.ServerID())
		if err != nil {
			return nil, err
		}
		activation, err = plugins.OriginalActivation([]plugin.Activation{activation}, binding.ServerID(), binding.Digest)
		if err != nil {
			return nil, err
		}
		binding.Activation = activation
	}
	var use *providerUse
	err := p.config.Admission.Admit(ctx, func(ctx context.Context) error {
		if binding.Contract != p.contract.Identity() {
			return plugin.ErrInvalid
		}
		if err := p.config.Framework.ValidateBindingUnder(ctx, binding.Activation.Binding()); err != nil {
			return plugins.FrameworkError(err)
		}
		lifetime, cancel := context.WithCancelCause(p.config.Lifetime)
		use = &providerUse{owner: p, binding: binding, lifetime: lifetime, cancel: cancel}
		p.mu.Lock()
		if p.closed || p.config.Lifetime.Err() != nil {
			p.mu.Unlock()
			cancel(errUseClosed)
			return errUseClosed
		}
		p.uses[use] = struct{}{}
		p.mu.Unlock()
		return nil
	})
	return use, err
}

func (p *ModelProviders) Profiles(ctx context.Context, filter string) (map[string]*modeladapter.BoundProfile, error) {
	bySource := make(map[plugins.RoleResolution][]string)
	result := make(map[string]*modeladapter.BoundProfile)
	err := p.config.Admission.Admit(ctx, func(ctx context.Context) error {
		var selections []plugin.ProviderSelection
		if filter == "" {
			all, err := p.config.Selections.List(ctx)
			if err != nil {
				return err
			}
			selections = all
		} else {
			choice, found, err := p.config.Selections.Get(ctx, extension.ModelProviderRole(filter))
			if err != nil || !found {
				return err
			}
			selections = append(selections, choice)
		}
		for _, selection := range selections {
			role := selection.Snapshot().Role
			id, ok := extension.ProviderFromRole(role)
			if !ok {
				continue
			}
			result[id] = nil
			resolved, err := p.resolveRole(ctx, role)
			if errors.Is(err, plugin.ErrUnavailable) {
				continue
			}
			if err != nil {
				return err
			}
			if resolved.Availability == plugin.Available {
				bySource[resolved] = append(bySource[resolved], id)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for source, ids := range bySource {
		profiles, err := p.selectedProfiles(ctx, source.Binding, ids)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// An independent adapter's failure is a catalog result, never
			// permission to use a different implementation for the same ID.
			slog.WarnContext(ctx, "models: provider profiles unavailable", telemetry.InstallationID(source.Binding.InstallationID()), telemetry.Error(err))
			continue
		}
		for _, profile := range profiles {
			result[profile.ID] = &modeladapter.BoundProfile{Implementation: implementationOf(source), Profile: profile}
		}
	}
	return result, nil
}

// Recheck the captured source in the credential write transaction, without
// starting the adapter or acquiring the framework admission lock inside it.
func (p *ModelProviders) CheckSource(ctx context.Context, id string, source extension.ContributionSource) error {
	choice, found, err := p.config.Selections.Get(ctx, extension.ModelProviderRole(id))
	if err != nil {
		return err
	}
	record := choice.Snapshot()
	if !found || !record.Selected() || record.Choice.Installation.String() != source.InstallationID || record.Choice.Contribution.String() != source.Contribution {
		return modelapp.ErrProviderChanged
	}
	installation, found, err := p.config.Installations.Get(ctx, record.Choice.Installation)
	if err != nil {
		return err
	}
	declaration, state := record.Resolve(installation)
	if !found || state != plugin.Available || installation.Selected.Digest().String() != source.Release || declaration.Contract != p.contract.Identity() {
		return modelapp.ErrProviderChanged
	}
	return nil
}

func (p *ModelProviders) selectedProfiles(ctx context.Context, source plugins.ContributionBinding, ids []string) (_ []modelprovider.Profile, returned error) {
	use, err := p.acquire(ctx, source)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, use.Close(ctx)) }()
	return use.profiles(ctx, ids)
}

func (u *providerUse) profiles(ctx context.Context, ids []string) ([]modelprovider.Profile, error) {
	method, err := modelprovider.ProfilesMethod()
	if err != nil {
		return nil, err
	}
	profiles, err := providerMethod(ctx, u, method, "", modelprovider.ProfilesRequest{Providers: ids})
	if err != nil {
		return nil, err
	}
	missing := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		missing[id] = struct{}{}
	}
	for _, profile := range profiles {
		if _, requested := missing[profile.ID]; !requested {
			return nil, fmt.Errorf("model providers: unexpected or repeated provider %q", profile.ID)
		}
		if err := profile.Validate(); err != nil {
			return nil, err
		}
		delete(missing, profile.ID)
	}
	for id := range missing {
		return nil, fmt.Errorf("%w: selected adapter did not advertise provider %q", modelapp.ErrProviderUnsupported, id)
	}
	return profiles, nil
}

func (p *ModelProviders) Profile(ctx context.Context, id string) (_ modeladapter.BoundProfile, returned error) {
	use, implementation, err := p.acquireSelected(ctx, id)
	if err != nil {
		return modeladapter.BoundProfile{}, err
	}
	defer func() { returned = errors.Join(returned, use.Close(ctx)) }()
	profile, err := use.profile(ctx, id)
	return modeladapter.BoundProfile{Implementation: implementation, Profile: profile}, err
}

func (u *providerUse) profile(ctx context.Context, id string) (modelprovider.Profile, error) {
	profiles, err := u.profiles(ctx, []string{id})
	if err != nil {
		return modelprovider.Profile{}, err
	}
	return profiles[0], nil
}

func (p *ModelProviders) openUse(ctx context.Context, entry provider.Provider) (_ *providerUse, _ modelprovider.Profile, _ modelprovider.Connection, returned error) {
	var connection modelprovider.Connection
	if !entry.Enabled() {
		return nil, modelprovider.Profile{}, connection, modelapp.ErrProviderDisabled
	}
	use, implementation, err := p.acquireSelected(ctx, entry.ID())
	if err != nil {
		return nil, modelprovider.Profile{}, connection, err
	}
	defer func() {
		if returned != nil {
			returned = errors.Join(returned, use.Close(ctx))
		}
	}()
	profile, err := use.profile(ctx, entry.ID())
	if err != nil {
		return nil, modelprovider.Profile{}, connection, err
	}
	key, err := entry.KeyFor(implementation)
	if err != nil || profile.Authentication == modelprovider.KeyRequired && key == "" {
		return nil, modelprovider.Profile{}, connection, modelapp.ErrProviderUnconfigured
	}
	endpoint, present := entry.BaseURL()
	if profile.EndpointRequired && !present {
		return nil, modelprovider.Profile{}, connection, modelapp.ErrProviderBaseURLRequired
	}
	connection = modelprovider.Connection{Provider: entry.ID(), APIKey: key, BaseURL: endpoint.String()}
	if err := connection.Validate(); err != nil {
		return nil, modelprovider.Profile{}, modelprovider.Connection{}, err
	}
	return use, profile, connection, nil
}

func (p *ModelProviders) OpenChat(ctx context.Context, selection flamemodel.Selection, entry provider.Provider) (_ modeladapter.ResolvedChat, returned error) {
	use, profile, connection, err := p.openUse(ctx, entry)
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	defer func() {
		if returned != nil {
			returned = errors.Join(returned, use.Close(ctx))
		}
	}()
	ctx, leave, err := use.enter(ctx)
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	defer leave()
	method, err := modelprovider.OpenChatMethod()
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	id := uuid.NewString()
	opened, err := openProvider(ctx, use, method, id, modelprovider.Open{Connection: connection, Model: selection.Model()})
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	use.handle = opened.Handle
	if opened.Original != pluginsdk.CommandID(id) {
		return modeladapter.ResolvedChat{}, fmt.Errorf("%w: original construction identity changed", modelapp.ErrProviderContract)
	}
	return use.chat(selection, profile, opened)
}

func (p *ModelProviders) RestoreChat(ctx context.Context, selection flamemodel.Selection, original *modeladapter.ProviderCapture) (_ modeladapter.ResolvedChat, returned error) {
	if original == nil {
		return modeladapter.ResolvedChat{}, errors.New("model providers: original construction is required")
	}
	capture := original.Clone()
	if err := capture.ValidateSelection(selection); err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	use, err := p.acquire(ctx, capture.Binding)
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	defer func() {
		if returned != nil {
			returned = errors.Join(returned, use.Close(ctx))
		}
	}()
	ctx, leave, err := use.enter(ctx)
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	defer leave()
	method, err := modelprovider.ReopenChatMethod()
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	opened, err := openProvider(ctx, use, method, uuid.NewString(), modelprovider.Reopen{Original: capture.Chat.Original})
	if err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	use.handle = opened.Handle
	if err := capture.Chat.ValidateReopen(opened); err != nil {
		return modeladapter.ResolvedChat{}, err
	}
	return use.chat(selection, capture.Profile, opened)
}

func (u *providerUse) chat(selection flamemodel.Selection, profile modelprovider.Profile, opened modelprovider.Chat) (modeladapter.ResolvedChat, error) {
	base := &providerChat{use: u}
	var model chat.Model = base
	if opened.Streaming {
		model = &streamingProviderChat{providerChat: base}
	}
	var counter modeladapter.InputTokenCounter
	if opened.TokenCounting {
		counter = &providerCounter{use: u}
	}
	return modeladapter.NewCapturedChat(selection, modeladapter.ProviderCapture{Binding: u.binding, Profile: profile, Chat: opened}, model, counter, u.Close)
}

func (p *ModelProviders) Close(ctx context.Context) error {
	p.mu.Lock()
	p.closed = true
	uses := make([]*providerUse, 0, len(p.uses))
	for use := range p.uses {
		uses = append(uses, use)
	}
	p.mu.Unlock()
	var result error
	for _, use := range uses {
		result = errors.Join(result, use.Close(ctx))
	}
	return result
}

// providerMethod calls an open provider. It retains nothing of a model call.
func providerMethod[P, R any](ctx context.Context, use *providerUse, method frame.TypedMethod[P, R], id string, input P) (R, error) {
	var zero R
	ctx, leave, err := use.enter(ctx)
	if err != nil {
		return zero, err
	}
	defer leave()
	if ctx, err = providerContext(ctx, use.binding, id); err != nil {
		return zero, err
	}
	return borrowProvider(ctx, use, func(lease *backend.Lease) (R, error) {
		return backend.Invoke(ctx, lease, use.binding.ContributionID, method, input)
	})
}

func openProvider[P, R any](ctx context.Context, use *providerUse, method frame.TypedMethod[P, R], id string, input P) (R, error) {
	ctx, err := providerContext(ctx, use.binding, id)
	if err != nil {
		var zero R
		return zero, err
	}
	return settleProvider(ctx, use, method, input)
}

// settleProvider opens or closes a client, whose handle the provider retains.
func settleProvider[P, R any](ctx context.Context, use *providerUse, method frame.TypedMethod[P, R], input P) (R, error) {
	return borrowProvider(ctx, use, func(lease *backend.Lease) (R, error) {
		return backend.Command(ctx, lease, use.binding.ContributionID, method, input)
	})
}

func borrowProvider[R any](ctx context.Context, use *providerUse, call func(*backend.Lease) (R, error)) (_ R, returned error) {
	lease, err := borrowContribution(ctx, use.owner.config.Backends, use.binding)
	if err != nil {
		var zero R
		return zero, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	return call(lease)
}

func providerContext(ctx context.Context, binding plugins.ContributionBinding, id string) (context.Context, error) {
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		if operation.Identity(ctx) == "" {
			ctx = operation.Bind(ctx, "models.provider", "")
		}
		var err error
		caller, err = operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: binding.InstallationID().String()})
		if err != nil {
			return nil, err
		}
	}
	if id == "" {
		id = uuid.NewString()
	}
	parent := caller.ID
	if parent == id {
		parent = caller.Parent
	}
	return framecall.WithInvocation(ctx, framecall.Invocation{ID: id, Origin: caller.Origin, Parent: parent, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: binding.InstallationID().String()}})
}
