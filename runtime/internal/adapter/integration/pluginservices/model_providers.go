package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

type providerConnections interface {
	Get(context.Context, string) (provider.Provider, error)
}

type ModelProvidersConfig struct {
	Framework     framehost.Host
	Admission     framehost.Admission
	Installations plugins.Store
	Selections    plugins.SelectionStore
	Backends      *backend.Backends
	Connections   providerConnections
}

// ModelProviders reaches the model providers that installed plugins serve. Every
// request takes the plugin and the connection that are current when it is sent,
// so nothing here outlives a request.
type ModelProviders struct {
	config   ModelProvidersConfig
	contract *plugincontract.Capability
}

func NewModelProviders(config ModelProvidersConfig) (*ModelProviders, error) {
	if !config.Framework.Valid() || !config.Admission.Valid() || lo.IsNil(config.Installations) || lo.IsNil(config.Selections) || config.Backends == nil || lo.IsNil(config.Connections) {
		return nil, errors.New("model providers: installed sources, admission, backends and connections are required")
	}
	contract, err := modelprovider.Contract()
	if err != nil {
		return nil, err
	}
	return &ModelProviders{config: config, contract: contract}, nil
}

// serving finds the plugin that serves a provider. Its caller holds the
// admission, or a change of the plugin could be half done.
func (p *ModelProviders) serving(ctx context.Context, id string) (plugin.ContributionSource, error) {
	resolved, err := plugins.ResolveRole(ctx, p.config.Framework, p.config.Installations, p.config.Selections, p.contract, extension.ModelProviderRole(id))
	if err != nil {
		return plugin.ContributionSource{}, err
	}
	if resolved.Availability == plugin.Unselected {
		return plugin.ContributionSource{}, fmt.Errorf("%w: %w", modelapp.ErrProviderUnsupported, plugin.Unselected.Require(id))
	}
	return resolved.Required()
}

func (p *ModelProviders) current(ctx context.Context, id string) (source plugin.ContributionSource, err error) {
	err = p.config.Admission.Admit(ctx, func(ctx context.Context) error {
		source, err = p.serving(ctx, id)
		return err
	})
	return source, err
}

func (p *ModelProviders) Offers(ctx context.Context, filter string) (map[string]modelapp.Offer, error) {
	offers := make(map[string]modelapp.Offer)
	bySource := make(map[plugin.ContributionSource][]string)
	err := p.config.Admission.Admit(ctx, func(ctx context.Context) error {
		chosen, err := p.chosen(ctx, filter)
		if err != nil {
			return err
		}
		for _, id := range chosen {
			source, err := p.serving(ctx, id)
			switch {
			case err == nil:
				bySource[source] = append(bySource[source], id)
			case errors.Is(err, plugin.ErrUnavailable):
				offers[id] = modelapp.Unavailable(err)
			default:
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for source, ids := range bySource {
		profiles, err := p.profiles(ctx, source, ids)
		if ended := frame.ContextError(ctx); ended != nil {
			return nil, ended
		}
		if err != nil {
			slog.WarnContext(ctx, "models: provider profiles unavailable", telemetry.InstallationID(source.Installation), telemetry.Error(err))
		}
		for _, id := range ids {
			if profile, known := profiles[id]; known {
				offers[id] = modelapp.Offered(profile)
				continue
			}
			offers[id] = modelapp.Unavailable(err)
		}
	}
	return offers, nil
}

func (p *ModelProviders) chosen(ctx context.Context, filter string) ([]string, error) {
	if filter != "" {
		_, found, err := p.config.Selections.Get(ctx, extension.ModelProviderRole(filter))
		if err != nil || !found {
			return nil, err
		}
		return []string{filter}, nil
	}
	selections, err := p.config.Selections.List(ctx)
	return lo.FilterMap(selections, func(selection plugin.ProviderSelection, _ int) (string, bool) {
		return extension.ProviderFromRole(selection.Snapshot().Role)
	}), err
}

// profiles asks a plugin about the providers that it is chosen for. An error next
// to profiles is about the providers without one.
func (p *ModelProviders) profiles(ctx context.Context, source plugin.ContributionSource, ids []string) (map[string]modelapp.ProviderProfile, error) {
	method, err := modelprovider.ProfilesMethod()
	if err != nil {
		return nil, err
	}
	source, lease, err := p.config.Backends.BorrowContribution(ctx, source)
	if err != nil {
		return nil, err
	}
	defer lease.Release(ctx)
	calling, err := providerContext(ctx, source)
	if err != nil {
		return nil, err
	}
	answered, err := backend.Invoke(calling, lease, source.Contribution, method, modelprovider.ProfilesRequest{Providers: ids})
	if err == nil {
		err = checkProfiles(ids, answered)
	}
	switch {
	case errors.Is(err, plugin.ErrUnavailable):
		return nil, err
	case err != nil:
		return nil, plugin.NotRunning(lease.Title(), err)
	}
	profiles := make(map[string]modelapp.ProviderProfile, len(answered))
	for _, profile := range answered {
		profiles[profile.ID] = modelapp.ProviderProfile{Profile: profile, Implementation: implementationOf(source, lease)}
	}
	if len(profiles) < len(ids) {
		err = plugin.Incompatible.Require(lease.Title())
	}
	return profiles, err
}

func checkProfiles(ids []string, answered []modelprovider.Profile) error {
	awaited := slices.Clone(ids)
	for _, profile := range answered {
		index := slices.Index(awaited, profile.ID)
		if index < 0 {
			return fmt.Errorf("model providers: unexpected or repeated provider %q", profile.ID)
		}
		awaited = slices.Delete(awaited, index, index+1)
		if err := profile.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func implementationOf(source plugin.ContributionSource, lease *backend.Lease) provider.Implementation {
	return provider.Implementation{Source: source, Distributed: lease.Distributed()}
}

// CheckSource runs in the transaction that changes a connection, so it neither
// starts the plugin nor asks the framework.
func (p *ModelProviders) CheckSource(ctx context.Context, id string, source plugin.ContributionSource) error {
	choice, found, err := p.config.Selections.Get(ctx, extension.ModelProviderRole(id))
	if err != nil {
		return err
	}
	record := choice.Snapshot()
	if !found || !record.Selected() {
		return modelapp.ErrProviderChanged
	}
	installation, _, err := p.config.Installations.Get(ctx, record.Choice.Installation)
	if err != nil {
		return err
	}
	declaration, state := record.Resolve(installation)
	if state != plugin.Available || plugin.SourceOf(installation.Installation.ID(), installation.Selected, declaration) != source {
		return modelapp.ErrProviderChanged
	}
	return nil
}

func (p *ModelProviders) ListModels(ctx context.Context, source plugin.ContributionSource, connection modelprovider.Connection) ([]string, error) {
	ids, err := askProvider(ctx, p.config.Backends, source, modelprovider.RemoteModelsMethod, connection)
	for _, id := range ids {
		_, invalid := flamemodel.NewModelIdentity(id)
		err = errors.Join(err, invalid)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", modelapp.ErrModelDiscoveryFailed, err)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (p *ModelProviders) Verify(ctx context.Context, source plugin.ContributionSource, connection modelprovider.Connection) error {
	_, err := askProvider(ctx, p.config.Backends, source, modelprovider.VerifyMethod, connection)
	return err
}

// askProvider tries a connection with the release whose profile admitted it.
func askProvider[R any](ctx context.Context, backends *backend.Backends, source plugin.ContributionSource, declared func() (frame.TypedMethod[modelprovider.Connection, R], error), connection modelprovider.Connection) (R, error) {
	var none R
	method, err := declared()
	if err != nil {
		return none, err
	}
	lease, err := borrowContribution(ctx, backends, source)
	if errors.Is(err, plugin.ErrStale) {
		err = fmt.Errorf("%w: %w", modelapp.ErrProviderChanged, err)
	}
	if err != nil {
		return none, err
	}
	defer lease.Release(ctx)
	calling, err := providerContext(ctx, source)
	if err != nil {
		return none, err
	}
	answered, err := backend.Invoke(calling, lease, source.Contribution, method, connection)
	return answered, connectionFailure(err)
}

func connectionFailure(err error) error {
	refusal, refused := frame.RefusalOf(err)
	if !refused {
		return err
	}
	switch modelprovider.FailureKind(refusal.Code) {
	case modelprovider.InvalidCredentials:
		return errors.Join(modelapp.ErrProviderCredentialsRejected, err)
	case modelprovider.Timeout:
		return errors.Join(context.DeadlineExceeded, err)
	default:
		return err
	}
}

// providerContext makes a call to a provider the child of what ctx is doing.
func providerContext(ctx context.Context, source plugin.ContributionSource) (context.Context, error) {
	target := plugin.InstallationTarget(source.Installation)
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		if operation.Identity(ctx) == "" {
			ctx = operation.Bind(ctx, "models.provider", "")
		}
		var err error
		caller, err = operation.Capture(ctx, target)
		if err != nil {
			return nil, err
		}
	}
	return framecall.WithInvocation(ctx, framecall.Invocation{ID: uuid.NewString(), Origin: caller.Origin, Parent: caller.ID, Target: target})
}
