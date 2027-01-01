package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/dependency"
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
)

type providerConnections interface {
	Get(context.Context, string) (provider.Provider, error)
}

type ModelProvidersConfig struct {
	Framework     framehost.Host
	Installations plugins.Store
	Selections    plugins.SelectionStore
	Backends      *backendadapter.Backends
	Connections   providerConnections
}

// ModelProviders resolves the selected release for each request and reads
// the connection when that release is about to send it.
type ModelProviders struct {
	config   ModelProvidersConfig
	contract *plugincontract.Capability
}

func NewModelProviders(config ModelProvidersConfig) (*ModelProviders, error) {
	if !config.Framework.Valid() {
		return nil, errors.New("model providers: a Frame host is required")
	}
	if err := dependency.Require("model providers", dependency.Set{
		"installation store": config.Installations,
		"selection store":    config.Selections,
		"backends":           config.Backends,
		"connections":        config.Connections,
	}); err != nil {
		return nil, err
	}
	contract, err := modelprovider.Contract()
	if err != nil {
		return nil, err
	}
	return &ModelProviders{config: config, contract: contract}, nil
}

func unsupportedProvider(id string) error {
	return fmt.Errorf("%w: %w", models.ErrProviderUnsupported, plugin.Unselected.Require(id))
}

func (p *ModelProviders) current(ctx context.Context, id string) (source plugin.ContributionSource, err error) {
	err = p.config.Framework.Admission().Admit(ctx, func(ctx context.Context) error {
		resolved, err := plugins.ResolveRole(ctx, p.config.Framework, p.config.Installations, p.config.Selections, p.contract, extension.ModelProviderRole(id))
		if err != nil {
			return err
		}
		if resolved.Availability == plugin.Unselected {
			return unsupportedProvider(id)
		}
		source, err = resolved.Required()
		return err
	})
	return source, err
}

func (p *ModelProviders) Offers(ctx context.Context, filter string) (map[string]models.Offer, error) {
	offers := make(map[string]models.Offer)
	type adapter struct {
		resolved    plugins.RoleResolution
		unavailable error
		ids         []string
	}
	adapters := make(map[plugin.BindingChoice]*adapter)
	read := func(ctx context.Context) error {
		chosen, err := p.chosen(ctx, filter)
		if err != nil {
			return err
		}
		for _, selection := range chosen {
			record := selection.Snapshot()
			id, ok := extension.ProviderFromRole(record.Role)
			if !ok {
				continue
			}
			if !record.Selected() {
				offers[id] = models.Unavailable(unsupportedProvider(id))
				continue
			}
			a := adapters[record.Choice]
			if a == nil {
				resolved, err := plugins.ResolveChoice(ctx, p.config.Framework, p.config.Installations, p.contract, record.Choice)
				if err != nil && !errors.Is(err, plugin.ErrUnavailable) {
					return err
				}
				a = &adapter{resolved: resolved, unavailable: err}
				adapters[record.Choice] = a
			}
			if a.unavailable != nil {
				offers[id] = models.Unavailable(a.unavailable)
			} else if err := a.resolved.RequireRole(record.Role); err != nil {
				offers[id] = models.Unavailable(err)
			} else {
				a.ids = append(a.ids, id)
			}
		}
		return nil
	}
	err := p.config.Framework.Admission().Admit(ctx, func(ctx context.Context) error {
		return p.config.Installations.ReadSnapshot(ctx, read)
	})
	if err != nil {
		return nil, err
	}
	for _, a := range adapters {
		if len(a.ids) == 0 {
			continue
		}
		source := a.resolved.Source
		profiles, err := p.profiles(ctx, source, a.ids)
		if ended := frame.ContextError(ctx); ended != nil {
			return nil, ended
		}
		if err != nil {
			slog.WarnContext(ctx, "models: provider profiles unavailable", telemetry.InstallationID(source.Installation), telemetry.Error(err))
		}
		for _, id := range a.ids {
			if profile, known := profiles[id]; known {
				offers[id] = models.Offered(profile)
				continue
			}
			offers[id] = models.Unavailable(err)
		}
	}
	return offers, nil
}

func (p *ModelProviders) chosen(ctx context.Context, filter string) ([]plugin.ProviderSelection, error) {
	if filter == "" {
		return p.config.Selections.List(ctx)
	}
	selection, found, err := p.config.Selections.Get(ctx, extension.ModelProviderRole(filter))
	if err != nil || !found {
		return nil, err
	}
	return []plugin.ProviderSelection{selection}, nil
}

// profiles asks a plugin about the providers that it is chosen for. An error next
// to profiles is about the providers without one.
func (p *ModelProviders) profiles(ctx context.Context, source plugin.ContributionSource, ids []string) (map[string]models.ProviderProfile, error) {
	source, lease, err := p.config.Backends.BorrowContribution(ctx, source)
	if err != nil {
		return nil, err
	}
	defer lease.Release(ctx)
	calling, err := providerContext(ctx, source)
	if err != nil {
		return nil, err
	}
	answered, err := lease.ProviderProfiles(calling, source.Contribution, ids)
	switch {
	case errors.Is(err, plugin.ErrUnavailable):
		return nil, err
	case err != nil:
		return nil, plugin.NotRunning(lease.Title(), err)
	}
	profiles := make(map[string]models.ProviderProfile, len(answered))
	for _, profile := range answered {
		profiles[profile.ID] = models.ProviderProfile{Profile: profile, Implementation: implementationOf(source, lease)}
	}
	if len(profiles) < len(ids) {
		err = plugin.Incompatible.Require(lease.Title())
	}
	return profiles, err
}

func implementationOf(source plugin.ContributionSource, lease *backendadapter.Lease) provider.Implementation {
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
	if !found || record.Choice != source.Choice() {
		return models.ErrProviderChanged
	}
	installation, _, err := p.config.Installations.Get(ctx, source.Installation)
	if err != nil {
		return err
	}
	declaration, err := source.Active(installation)
	if err != nil || !declaration.OffersRole(record.Role) {
		return models.ErrProviderChanged
	}
	return nil
}

func (p *ModelProviders) ListModels(ctx context.Context, source plugin.ContributionSource, connection modelprovider.Connection) ([]string, error) {
	ids, err := askProvider(ctx, p.config.Backends, source, modelprovider.RemoteModelsMethod, connection)
	for _, id := range ids {
		_, invalid := flamemodel.NewIdentity(id)
		err = errors.Join(err, invalid)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", models.ErrDiscoveryFailed, err)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (p *ModelProviders) Verify(ctx context.Context, source plugin.ContributionSource, connection modelprovider.Connection) error {
	_, err := askProvider(ctx, p.config.Backends, source, modelprovider.VerifyMethod, connection)
	return err
}

// askProvider tries a connection with the release whose profile admitted it.
func askProvider[R any](ctx context.Context, backends *backendadapter.Backends, source plugin.ContributionSource, declared func() (frame.TypedMethod[modelprovider.Connection, R], error), connection modelprovider.Connection) (R, error) {
	var none R
	method, err := declared()
	if err != nil {
		return none, err
	}
	lease, err := borrowContribution(ctx, backends, source)
	if errors.Is(err, plugin.ErrStale) {
		err = fmt.Errorf("%w: %w", models.ErrProviderChanged, err)
	}
	if err != nil {
		return none, err
	}
	defer lease.Release(ctx)
	calling, err := providerContext(ctx, source)
	if err != nil {
		return none, err
	}
	answered, err := backendadapter.Invoke(calling, lease, source.Contribution, method, connection)
	return answered, connectionFailure(err)
}

func connectionFailure(err error) error {
	refusal, refused := frame.RefusalOf(err)
	if !refused {
		return err
	}
	switch reason := modelprovider.VerificationError(refusal.Code); reason {
	case modelprovider.VerificationUnsupported, modelprovider.NotEntitled, modelprovider.QuotaExhausted:
		return errors.Join(reason, err)
	}
	switch modelprovider.FailureKind(refusal.Code) {
	case modelprovider.InvalidCredentials:
		return errors.Join(models.ErrProviderCredentialsRejected, err)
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
