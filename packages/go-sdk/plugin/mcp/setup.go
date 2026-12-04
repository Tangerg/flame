package mcp

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"sync"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"

	framehost "github.com/Tangerg/frame/sdk/go/host"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const SetupMethod = "io.github.tangerg.flame/operations.setup"
const ActivateMethod = "io.github.tangerg.flame/operations.activate"

type SetupContribution struct {
	Background *framecall.Target `json:"background,omitzero"`
	ID         string            `json:"id"`
	Export     string            `json:"export"`
	Requires   []SetupDependency `json:"requires"`
}

type SetupDependency struct {
	ID       string                              `json:"id"`
	Contract plugincontract.CapabilityDescriptor `json:"contract"`
	Optional bool                                `json:"optional"`
	Bindings []SetupBinding                      `json:"bindings"`
}

type SetupBinding struct {
	InstallationID string                              `json:"installationId"`
	Digest         string                              `json:"digest"`
	Contribution   string                              `json:"contribution"`
	Contract       plugincontract.CapabilityDescriptor `json:"contract"`
}

type Setup struct{ contributions []SetupContribution }

func (s Setup) Contributions() []SetupContribution {
	contributions := slices.Clone(s.contributions)
	for index, contribution := range contributions {
		if contribution.Background != nil {
			target := *contribution.Background
			contribution.Background = &target
		}
		contribution.Requires = slices.Clone(contribution.Requires)
		for at, dependency := range contribution.Requires {
			dependency.Contract = dependency.Contract.Clone()
			contribution.Requires[at] = dependency
		}
		contributions[index] = contribution
	}
	return contributions
}

type setupParams struct {
	sdk.ParamsBase
	Protocol      string              `json:"protocol"`
	Contributions []SetupContribution `json:"contributions"`
}

func (p *setupParams) UnmarshalJSON(data []byte) error {
	type wire setupParams
	var value wire
	if err := json.Unmarshal(data, &value, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if value.Protocol != plugincontract.Protocol || value.Contributions == nil {
		return errors.New("plugin: current setup protocol and contributions are required")
	}
	*p = setupParams(value)
	return nil
}

// ActivationResource starts business work only after successful setup. The
// Backend calls Start at most once and Close exactly once, never concurrently
// and never Start after Close; Close may follow setup without any Start.
type ActivationResource interface {
	io.Closer
	Start() error
}

type activationPhase uint8

const (
	activationPreparing activationPhase = iota
	activationPrepared
	activationStarting
	activationActive
	activationClosed
)

type sessionActivation struct {
	mu       sync.RWMutex
	phase    activationPhase
	lifetime context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	resource io.Closer
	closeErr error
}

func (a *sessionActivation) active() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.phase == activationActive && a.lifetime.Err() == nil
}

func (a *sessionActivation) close() error {
	a.cancel()
	a.mu.Lock()
	if a.phase == activationClosed {
		a.mu.Unlock()
		<-a.done
		return a.closeErr
	}
	a.phase = activationClosed
	resource := a.resource
	a.resource = nil
	a.mu.Unlock()
	a.closeErr = closeActivationResource(resource)
	close(a.done)
	return a.closeErr
}

func closeActivationResource(resource io.Closer) (err error) {
	if resource == nil {
		return nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin: activation resource close panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return resource.Close()
}

func (b *Backend) Close() error {
	b.mu.Lock()
	if b.phase == backendClosed {
		b.mu.Unlock()
		<-b.closeDone
		return b.closeErr
	}
	b.phase = backendClosed
	sessions := make(map[*sdk.ServerSession]*sessionActivation, len(b.activations))
	for session, activation := range b.activations {
		sessions[session] = activation
		activation.cancel()
	}
	b.mu.Unlock()
	var transportErr error
	for session, activation := range sessions {
		transportErr = errors.Join(transportErr, session.Close())
		_ = activation.close()
	}
	b.setupJoins.Wait()
	b.mu.Lock()
	b.closeErr = errors.Join(b.closeErr, transportErr)
	b.mu.Unlock()
	close(b.closeDone)
	return b.closeErr
}

func (b *Backend) OnSetup(handler func(context.Context, Setup) (io.Closer, error)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.phase != backendRegistering || handler == nil || b.setup != nil {
		return errors.New("plugin: setup must be registered once before publication")
	}
	b.setup = handler
	return nil
}

func (b *Backend) registerSetup() error {
	if err := b.registerActivation(); err != nil {
		return err
	}
	return sdk.AddReceivingCustomMethod(b.server, SetupMethod, b.setUp)
}

func (b *Backend) setUp(ctx context.Context, session *sdk.ServerSession, params *setupParams) (*methodResult[bool], error) {
	if err := validateSetup(params.Contributions); err != nil {
		return nil, err
	}
	ctx, err := bindCallbackMetadata(ctx, params.Meta)
	if err != nil {
		return nil, err
	}
	activation, handler, err := b.claimActivation(ctx, session, params.Contributions)
	if err != nil {
		return nil, err
	}
	if err := activation.prepare(ctx, handler, params.Contributions); err != nil {
		return nil, errors.Join(err, activation.close())
	}
	return reply(true, nil, nil)
}

func (b *Backend) claimActivation(ctx context.Context, session *sdk.ServerSession, contributions []SetupContribution) (*sessionActivation, func(context.Context, Setup) (io.Closer, error), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.admitSetupLocked(session, contributions); err != nil {
		return nil, nil, err
	}
	lifetime, cancel := context.WithCancel(context.WithoutCancel(ctx))
	activation := &sessionActivation{lifetime: lifetime, cancel: cancel, done: make(chan struct{})}
	b.activations[session] = activation
	b.setupJoins.Add(1)
	go func() {
		defer b.setupJoins.Done()
		_ = session.Wait()
		// MCP joins its accepted requests before reporting transport exit.
		closeErr := activation.close()
		b.mu.Lock()
		b.closeErr = errors.Join(b.closeErr, closeErr)
		delete(b.activations, session)
		b.mu.Unlock()
	}()
	return activation, b.setup, nil
}

func (b *Backend) admitSetupLocked(session *sdk.ServerSession, contributions []SetupContribution) error {
	if b.phase != backendPublished {
		return errors.New("plugin: backend setup is unavailable")
	}
	if b.activations[session] != nil {
		return errors.New("plugin: backend session is already set up")
	}
	for _, value := range contributions {
		if b.capabilities[value.Export] == nil {
			return errors.New("plugin: setup contribution export is not registered")
		}
		if (len(value.Requires) > 0 || value.Background != nil) && b.setup == nil {
			return errors.New("plugin: declared dependencies or background role require a setup handler")
		}
	}
	return nil
}

func (a *sessionActivation) prepare(ctx context.Context, handler func(context.Context, Setup) (io.Closer, error), contributions []SetupContribution) error {
	stop := context.AfterFunc(ctx, a.cancel)
	var resource io.Closer
	var err error
	if handler != nil {
		resource, err = invokeSetup(handler, a.lifetime, Setup{contributions: contributions})
	}
	stop()
	background := slices.ContainsFunc(contributions, func(value SetupContribution) bool { return value.Background != nil })
	if _, ok := resource.(ActivationResource); err == nil && background && !ok {
		err = errors.New("plugin: background setup requires an activation resource")
	}
	if err == nil {
		err = errors.Join(ctx.Err(), a.lifetime.Err())
	}
	a.mu.Lock()
	a.resource = resource
	if err == nil {
		a.phase = activationPrepared
	}
	a.mu.Unlock()
	return err
}

func invokeSetup(handler func(context.Context, Setup) (io.Closer, error), ctx context.Context, setup Setup) (resource io.Closer, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin: setup handler panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return handler(ctx, setup)
}

func validateSetup(values []SetupContribution) error {
	seen := map[string]bool{}
	for _, value := range values {
		if !plugincontract.ValidExportName(value.Export) || seen[value.ID] || value.Requires == nil {
			return errors.New("plugin: invalid or duplicate setup contribution")
		}
		if value.Background != nil {
			if err := value.Background.Validate(); err != nil {
				return err
			}
			if value.Background.Scope != extension.ScopeInstallation {
				return errors.New("plugin: background role must identify its installation")
			}
			if err := validateSetupInstallation(value.Background.Reference); err != nil {
				return err
			}
		}
		seen[value.ID] = true
		if err := validateSetupID(value.ID); err != nil {
			return err
		}
		if err := validateSetupDependencies(value.Requires); err != nil {
			return err
		}
	}
	return nil
}

func validateSetupDependencies(values []SetupDependency) error {
	seen := make(map[string]bool, len(values))
	for _, dependency := range values {
		if seen[dependency.ID] {
			return errors.New("plugin: duplicate setup dependency")
		}
		seen[dependency.ID] = true
		if err := validateSetupBindings(dependency.ID, dependency.Bindings); err != nil {
			return err
		}
		contract, err := plugincontract.AdmitCapability(dependency.Contract)
		if err != nil {
			return err
		}
		if !dependency.Optional && len(dependency.Bindings) == 0 || contract.Descriptor().Composition == plugincontract.Selection && len(dependency.Bindings) > 1 {
			return errors.New("plugin: invalid setup dependency cardinality")
		}
		for _, binding := range dependency.Bindings {
			actual, err := plugincontract.AdmitCapability(binding.Contract)
			if err != nil {
				return err
			}
			if actual.Identity() != contract.Identity() {
				return fmt.Errorf("plugin: dependency %s binding contract mismatch", dependency.ID)
			}
		}
	}
	return nil
}

func SetUp(ctx context.Context, session *sdk.ClientSession, contributions []SetupContribution, metadata sdk.ParamsBase) error {
	if err := validateSetup(contributions); err != nil {
		return err
	}
	result, err := sdk.CallCustomMethod[*setupParams, *methodResult[bool]](ctx, session, SetupMethod, &setupParams{ParamsBase: metadata, Protocol: plugincontract.Protocol, Contributions: slices.Clone(contributions)})
	if err != nil {
		return err
	}
	value, err := result.value(SetupMethod)
	if err == nil && !value {
		return errors.New("plugin: backend setup was not accepted")
	}
	return err
}

func validateSetupInstallation(value string) error {
	return framehost.InstallationID(value).Validate()
}

func validateSetupID(value string) error {
	if framehost.UnitID(value).Validate() != nil {
		return errors.New("plugin: invalid declaration identity")
	}
	return nil
}

func validateSetupBindings(id string, bindings []SetupBinding) error {
	if err := validateSetupID(id); err != nil {
		return err
	}
	if bindings == nil {
		return errors.New("plugin: setup dependency bindings are required")
	}
	for _, value := range bindings {
		if err := validateSetupInstallation(value.InstallationID); err != nil {
			return err
		}
		if _, err := framevalue.ParseDigest(value.Digest); err != nil {
			return err
		}
		if err := validateSetupID(value.Contribution); err != nil {
			return err
		}
	}
	return nil
}

func (b *Backend) registerActivation() error {
	return sdk.AddReceivingCustomMethod(b.server, ActivateMethod, func(ctx context.Context, session *sdk.ServerSession, params *protocolParams) (*methodResult[bool], error) {
		if params == nil || params.Protocol != plugincontract.Protocol {
			return nil, errors.New("plugin: current activation protocol is required")
		}
		b.mu.RLock()
		activation := b.activations[session]
		available := b.phase == backendPublished
		b.mu.RUnlock()
		if !available || activation == nil {
			return nil, errors.New("plugin: setup is required before activation")
		}
		if err := activation.activate(ctx); err != nil {
			return nil, err
		}
		return reply(true, nil, nil)
	})
}

func (a *sessionActivation) activate(ctx context.Context) error {
	if err := errors.Join(ctx.Err(), a.lifetime.Err()); err != nil {
		return err
	}
	a.mu.Lock()
	switch a.phase {
	case activationActive:
		a.mu.Unlock()
		return nil
	case activationPrepared:
		a.phase = activationStarting
	default:
		a.mu.Unlock()
		return errors.New("plugin: prepared backend session is required")
	}
	resource, _ := a.resource.(ActivationResource)
	a.mu.Unlock()
	var err error
	if resource != nil {
		err = startActivation(resource)
	}
	if err = errors.Join(err, ctx.Err(), a.lifetime.Err()); err != nil {
		return errors.Join(err, a.close())
	}
	a.mu.Lock()
	a.phase = activationActive
	a.mu.Unlock()
	return nil
}

func startActivation(resource ActivationResource) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("plugin: activation start panicked: %v\n%s", value, debug.Stack())
		}
	}()
	return resource.Start()
}

func Activate(ctx context.Context, session *sdk.ClientSession) error {
	result, err := sdk.CallCustomMethod[*protocolParams, *methodResult[bool]](ctx, session, ActivateMethod, &protocolParams{Protocol: plugincontract.Protocol})
	if err != nil {
		return err
	}
	accepted, err := result.value(ActivateMethod)
	if err == nil && !accepted {
		return errors.New("plugin: backend activation was not accepted")
	}
	return err
}
