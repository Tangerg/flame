package backend

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	frameprocess "github.com/Tangerg/frame/sdk/go/process"
	"github.com/google/uuid"
)

// Unit is the backend of a plugin.
type Unit struct {
	// Contributions maps each contribution ID to its declared contract.
	Contributions map[string]*plugincontract.Capability
	// Requirements maps each process.RequirementSlot to its declared contract.
	Requirements map[string]*plugincontract.Capability
	Prepare      func(context.Context, Setup) (Prepared, error)
}

// Setup is what Runtime gives a backend when it activates it.
type Setup struct {
	// Lifetime owns the work and the resources that end with this activation.
	Lifetime frame.Lifetime
	// Installation, Runtime and Host are empty when the package is isolated.
	Installation string
	Release      string
	Runtime      *runtimeclient.Client
	Host         frame.Service
	Requirements map[string][]frameprocess.Import
}

// Cleanup releases a resource before the activation acknowledges shutdown.
// If registration fails, it releases the resource immediately. A clean
// release during shutdown reports cancellation to the runner.
func (s Setup) Cleanup(name string, release func() error) error {
	_, err := s.Lifetime.Cleanup(name, release)
	if err == nil {
		return nil
	}
	if releaseErr := release(); releaseErr != nil {
		return errors.Join(err, releaseErr)
	}
	if errors.Is(err, frame.ErrClosed) {
		return errors.Join(err, context.Canceled)
	}
	return err
}

func (s Setup) Source(contribution string, contract *plugincontract.Capability) protocol.Source {
	return protocol.Source{InstallationID: s.Installation, Release: s.Release, ContributionID: contribution, Contract: contract.Config().Reference, ContractDigest: contract.Identity().Digest().String()}
}

// BackgroundInvocation identifies one piece of work the backend starts on its
// own. Runtime admits it only for a backend that declares a background contribution.
func (s Setup) BackgroundInvocation() (framecall.Invocation, error) {
	if s.Installation == "" {
		return framecall.Invocation{}, errors.New("backend: background work requires an installation")
	}
	return framecall.Invocation{
		ID: uuid.NewString(), Origin: extension.Automatic,
		Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: s.Installation},
	}, nil
}

func (s Setup) Background(ctx context.Context) (context.Context, error) {
	invocation, err := s.BackgroundInvocation()
	if err != nil {
		return nil, err
	}
	return framecall.WithInvocation(ctx, invocation)
}

// Announce tells everyone who shows source that its data changed by something
// other than one of its own commands. Outside a call that Runtime serves it is
// background work.
func (s Setup) Announce(ctx context.Context, source protocol.Source) error {
	if _, serving := framecall.InvocationFrom(ctx); !serving {
		var err error
		if ctx, err = s.Background(ctx); err != nil {
			return err
		}
	}
	return s.Runtime.InvalidateContribution(ctx, protocol.InvalidateContributionRequest{Source: source}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
}

// Prepared is what a backend serves until its lifetime ends.
type Prepared struct {
	// Contributions implements every method of every contribution of the Unit.
	Contributions map[string][]frame.Implementation
	// ToolSummary is the first thing a model reads about Tools before loading them.
	ToolSummary string
	Tools       []pluginsdk.Tool
	// Receipts is nil when the backend retains no replies. The outcome of a
	// command whose answer was lost then stays unknown.
	Receipts pluginsdk.ReceiptStore
	// Activate starts the work that the backend does on its own. It runs once
	// Runtime can call the contributions.
	Activate func(context.Context) error
}

// Serve offers the unit to the Runtime that started the process.
func Serve(ctx context.Context, unit Unit) error {
	served, err := unit.process()
	if err != nil {
		return err
	}
	return frameprocess.ServeStdio(ctx, served)
}

// ServeChannel serves the unit on a channel other than the process's stdio,
// such as a connection relayed from the process Runtime started.
func ServeChannel(ctx context.Context, channel io.ReadWriteCloser, unit Unit) error {
	served, err := unit.process()
	if err != nil {
		return err
	}
	return frameprocess.Serve(ctx, channel, served)
}

func (u Unit) process() (frameprocess.Unit, error) {
	exports, err := u.exports()
	if err != nil {
		return frameprocess.Unit{}, err
	}
	imports, err := process.FixedImports()
	if err != nil {
		return frameprocess.Unit{}, err
	}
	for slot, contract := range u.Requirements {
		if _, fixed := imports[slot]; fixed || contract == nil {
			return frameprocess.Unit{}, fmt.Errorf("backend: invalid requirement slot %q", slot)
		}
		imports[slot] = contract.Service()
	}
	return frameprocess.Unit{
		ID: process.UnitID, Imports: imports, Exports: exports, Log: slog.Default(),
		Prepare: func(ctx context.Context, setup frameprocess.Setup) (frameprocess.Prepared, error) {
			value, err := backendSetup(setup)
			if err != nil {
				return frameprocess.Prepared{}, err
			}
			return u.open(ctx, value, exports)
		},
	}, nil
}

// Open prepares the unit inside the calling process and returns the exports
// Serve would offer Runtime for the same setup.
func (u Unit) Open(ctx context.Context, setup Setup) (frameprocess.Prepared, error) {
	exports, err := u.exports()
	if err != nil {
		return frameprocess.Prepared{}, err
	}
	return u.open(ctx, setup, exports)
}

func (u Unit) exports() (map[string]frame.Capability, error) {
	if u.Prepare == nil {
		return nil, errors.New("backend: preparation is required")
	}
	exports, err := process.FixedExports()
	if err != nil {
		return nil, err
	}
	for id, contract := range u.Contributions {
		if _, fixed := exports[id]; fixed || contract == nil {
			return nil, fmt.Errorf("backend: invalid contribution %q", id)
		}
		exports[id] = contract.Service()
	}
	return exports, nil
}

func backendSetup(setup frameprocess.Setup) (Setup, error) {
	value := Setup{Lifetime: setup.Lifetime, Requirements: maps.Clone(setup.Imports)}
	imports, err := protocol.RuntimeCapabilities()
	if err != nil {
		return Setup{}, err
	}
	host := setup.Imports[process.HostImport]
	delete(value.Requirements, process.HostImport)
	if len(host) > 1 {
		return Setup{}, frame.ErrContractMismatch
	}
	// An isolated unit has no host. Never combine grants from different
	// installations, releases or backend hosts into one Runtime client.
	services := make(map[string]frame.Service, len(imports))
	for slot := range imports {
		delete(value.Requirements, slot)
		grants := setup.Imports[slot]
		if len(grants) != len(host) {
			return Setup{}, frame.ErrContractMismatch
		}
		if len(grants) == 1 {
			if grants[0].Source.UnitRef != host[0].Source.UnitRef {
				return Setup{}, frame.ErrContractMismatch
			}
			services[slot] = grants[0].Service
		}
	}
	if len(host) == 1 {
		value.Runtime, err = runtimeclient.NewFrame(services)
		if err != nil {
			return Setup{}, err
		}
		value.Installation = string(host[0].Source.InstallationID)
		value.Release = host[0].Source.Release.String()
		value.Host = host[0].Service
	}
	return value, nil
}

func (u Unit) open(ctx context.Context, setup Setup, exports map[string]frame.Capability) (frameprocess.Prepared, error) {
	prepared, err := u.Prepare(ctx, setup)
	if err != nil {
		return frameprocess.Prepared{}, err
	}
	if len(prepared.Contributions) != len(u.Contributions) {
		return frameprocess.Prepared{}, errors.New("backend: prepared contributions differ from the declared contributions")
	}
	commands := pluginsdk.NewCommands(prepared.Receipts)
	served := make(map[string]frame.Service, len(exports))
	for id := range u.Contributions {
		service, err := frame.Implement(exports[id], prepared.Contributions[id]...)
		if err == nil {
			service, err = commands.Contribution(service)
		}
		if err != nil {
			return frameprocess.Prepared{}, fmt.Errorf("backend: contribution %s: %w", id, err)
		}
		served[id] = service
	}
	var receiptsErr, toolsErr error
	served[process.ReceiptsExport], receiptsErr = commands.Receipts()
	served[process.ToolsExport], toolsErr = commands.Tools(prepared.ToolSummary, prepared.Tools)
	if err := errors.Join(receiptsErr, toolsErr); err != nil {
		return frameprocess.Prepared{}, err
	}
	return frameprocess.Prepared{Exports: served, Activate: prepared.Activate}, nil
}
