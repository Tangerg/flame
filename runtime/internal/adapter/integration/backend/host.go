package backend

import (
	"context"
	"errors"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

const (
	refusalNotAdmitted = "invocation_not_admitted"
	refusalNotGranted  = "host_service_not_granted"
)

type runtimeEndpoint interface {
	InvokeFrame(context.Context, frame.Invocation, frame.Send[framevalue.JSON]) (framevalue.JSON, error)
}

type invocationRestorer interface {
	RestoreInvocation(context.Context, framecall.Invocation) (context.Context, error)
}

// Host sets up each backend's host unit. Its services act for exactly the
// backend the unit serves, inside a call Runtime granted or background work
// Runtime restores from its own records.
type Host struct {
	installations plugins.Store
	packages      installedPackages
	grants        *Grants
	restore       invocationRestorer
	ready         chan struct{}
	publish       sync.Once
	endpoint      runtimeEndpoint
	published     map[string]frame.Implementation
}

func NewHost(installations plugins.Store, packages installedPackages, grants *Grants, restore invocationRestorer) (*Host, error) {
	if lo.IsNil(installations) || lo.IsNil(packages) || grants == nil || lo.IsNil(restore) {
		return nil, errors.New("backend: host units require installations, packages, grants and invocation owner")
	}
	return &Host{installations: installations, packages: packages, grants: grants, restore: restore, ready: make(chan struct{})}, nil
}

// Publish opens every host unit once Runtime serves its protocol. Published
// implementations answer in every admitted call.
func (h *Host) Publish(endpoint runtimeEndpoint, published ...frame.Implementation) error {
	if lo.IsNil(endpoint) {
		return errors.New("backend: Runtime endpoint is required")
	}
	members := make(map[string]frame.Implementation, len(published))
	for _, implementation := range published {
		name := implementation.Method().Name()
		if _, duplicate := members[name]; duplicate {
			return errors.New("backend: duplicate published host method " + name)
		}
		members[name] = implementation
	}
	opened := false
	h.publish.Do(func() {
		h.endpoint, h.published, opened = endpoint, members, true
		close(h.ready)
	})
	if !opened {
		return errors.New("backend: host services are already published")
	}
	return nil
}

func (h *Host) Setup(ctx context.Context, setup framehost.Setup) ([]framehost.ExportValue, error) {
	binding := setup.Binding()
	snapshot, server, err := currentSnapshot(ctx, h.installations, binding.Source, binding.Configuration, plugins.HostServer)
	if err != nil {
		return nil, err
	}
	actor, _, err := backendActor(ctx, h.packages, snapshot, server)
	if err != nil {
		return nil, err
	}
	exports, err := plugins.HostExports()
	if err != nil {
		return nil, err
	}
	served := hostService{host: h, actor: actor, backend: framehost.UnitRef{
		InstallationID: binding.Source.InstallationID, Release: binding.Source.Release, UnitID: plugins.BackendUnit(server),
	}}
	values := make([]framehost.ExportValue, 0, len(exports))
	for _, export := range exports {
		var service frame.Service = runtimeService{served}
		if export.Name == sdkbackend.HostImport {
			service = hostServices{served}
		}
		values = append(values, framehost.ExportValue{Name: export.Name, Contract: export.Contract, Value: service})
	}
	return values, nil
}

// backendActor is the Runtime identity of one backend of an installation's
// selected release.
func backendActor(ctx context.Context, packages installedPackages, snapshot plugin.Snapshot, name mcpserver.ServerName) (operation.Actor, mcpserver.Server, error) {
	server, found, err := packages.Server(ctx, snapshot.Installation, snapshot.Selected, name, plugins.Declared)
	if err != nil {
		return operation.Actor{}, mcpserver.Server{}, err
	}
	if !found {
		return operation.Actor{}, mcpserver.Server{}, plugin.ErrUnavailable
	}
	release, authority, managed := server.Source.Release()
	if !managed {
		return operation.Actor{}, mcpserver.Server{}, plugin.ErrInvalid
	}
	actor, err := operation.NewActor(snapshot.Installation.ID().String(), release.String(), authority.String(), name.String())
	if err != nil {
		return operation.Actor{}, mcpserver.Server{}, err
	}
	for _, contribution := range snapshot.Selected.Declaration().Contributions {
		if contribution.Server == name && contribution.Background {
			contract, err := plugincontract.ParseCapability(contribution.Contract.Bytes())
			if err != nil {
				return operation.Actor{}, mcpserver.Server{}, err
			}
			actor = actor.WithBackgroundGrant(contribution.ID, contract.Config().Reference, contribution.Contract.Digest())
		}
	}
	return actor, server, nil
}

type hostService struct {
	host    *Host
	actor   operation.Actor
	backend framehost.UnitRef
}

func (s hostService) admit(ctx context.Context) (context.Context, []frame.Implementation, func(), error) {
	select {
	case <-ctx.Done():
		return nil, nil, nil, frame.ContextError(ctx)
	case <-s.host.ready:
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, nil, nil, &frame.Refusal{Code: refusalNotAdmitted, Message: "backend: a host call requires its invocation"}
	}
	if granted := s.host.grants.find(s.backend, invocation); granted != nil {
		calling, release := within(ctx, granted.ctx)
		return calling, granted.scoped, release, nil
	}
	if !s.actor.AllowsBackground() {
		return nil, nil, nil, &frame.Refusal{Code: refusalNotAdmitted, Message: "backend: the invocation is not a call Runtime is serving"}
	}
	restored, err := s.host.restore.RestoreInvocation(operation.WithActor(ctx, s.actor), invocation)
	if err != nil {
		return nil, nil, nil, &frame.Refusal{Code: refusalNotAdmitted, Message: "backend: background invocation refused: " + err.Error()}
	}
	return restored, nil, func() {}, nil
}

type runtimeService struct{ hostService }

func (s runtimeService) Invoke(ctx context.Context, invocation frame.Invocation) (framevalue.JSON, error) {
	return s.serve(ctx, invocation, nil)
}

func (s runtimeService) Stream(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	if emit == nil {
		return framevalue.JSON{}, frame.ErrInvalid
	}
	return s.serve(ctx, invocation, emit)
}

func (s runtimeService) serve(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	calling, _, release, err := s.admit(ctx)
	if err != nil {
		return framevalue.JSON{}, err
	}
	defer release()
	return s.host.endpoint.InvokeFrame(calling, invocation, emit)
}

type hostServices struct{ hostService }

func (s hostServices) Invoke(ctx context.Context, invocation frame.Invocation) (framevalue.JSON, error) {
	calling, service, release, err := s.compose(ctx)
	if err != nil {
		return framevalue.JSON{}, err
	}
	defer release()
	return service.Invoke(calling, invocation)
}

func (s hostServices) Stream(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	calling, service, release, err := s.compose(ctx)
	if err != nil {
		return framevalue.JSON{}, err
	}
	defer release()
	streaming, ok := service.(frame.StreamingService)
	if !ok {
		return framevalue.JSON{}, frame.ErrContractMismatch
	}
	return streaming.Stream(calling, invocation, emit)
}

// compose answers each member with the call's scoped implementation, then the
// published one; any other member is refused.
func (s hostServices) compose(ctx context.Context) (context.Context, frame.Service, func(), error) {
	calling, scoped, release, err := s.admit(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	capability, err := sdkbackend.HostCapability()
	if err != nil {
		release()
		return nil, nil, nil, err
	}
	members := make(map[string]frame.Implementation, len(s.host.published)+len(scoped))
	for name, implementation := range s.host.published {
		members[name] = implementation
	}
	for _, implementation := range scoped {
		members[implementation.Method().Name()] = implementation
	}
	implementations := make([]frame.Implementation, 0, len(capability.Methods()))
	for _, method := range capability.Methods() {
		implementation, found := members[method.Name()]
		if !found {
			implementation = ungranted(method)
		}
		implementations = append(implementations, implementation)
	}
	service, err := frame.Implement(capability, implementations...)
	if err != nil {
		release()
		return nil, nil, nil, err
	}
	return calling, service, release, nil
}

func ungranted(method frame.Method) frame.Implementation {
	refusal := &frame.Refusal{Code: refusalNotGranted, Message: "backend: this call grants no " + method.Name()}
	if method.Streaming() {
		return method.HandleStream(func(context.Context, frame.Invocation, frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
			return framevalue.JSON{}, refusal
		})
	}
	return method.Handle(func(context.Context, frame.Invocation) (framevalue.JSON, error) {
		return framevalue.JSON{}, refusal
	})
}
