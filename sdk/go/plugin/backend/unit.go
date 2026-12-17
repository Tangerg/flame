package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
	"sync"

	"github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/frame/sdk/go/process"
	"github.com/Tangerg/scope/core/tool"
	"github.com/google/uuid"
)

// These names and the Runtime namespaces are reserved by every backend.
const (
	HostImport     = "host"
	ReceiptsExport = "receipts"
	ToolsExport    = "tools"
)

const HostReference = "io.github.tangerg.flame/host"

const unitPrefix = "backend/"

func UnitID(name string) framehost.UnitID { return framehost.UnitID(unitPrefix + name) }

func UnitName(id framehost.UnitID) (string, bool) { return strings.CutPrefix(string(id), unitPrefix) }

func RequirementSlot(contribution, requirement string) string {
	return contribution + "/" + requirement
}

// HostCapability is every service Runtime offers a backend besides the Runtime
// Protocol. Call-scoped members answer only inside the Runtime call that granted them.
func HostCapability() (frame.Capability, error) { return hostCapability() }

var hostCapability = sync.OnceValues(func() (frame.Capability, error) {
	model, modelErr := pluginsdk.ModelMethod()
	stream, streamErr := pluginsdk.ModelStreamMethod()
	selected, selectedErr := pluginsdk.SelectedModelMethod()
	selectedStream, selectedStreamErr := pluginsdk.SelectedModelStreamMethod()
	embed, embedErr := pluginsdk.TextEmbeddingMethod()
	document, documentErr := pluginsdk.ReadDocumentRangeMethod()
	conversation, conversationErr := skilllearning.ConversationMethod()
	read, readErr := skilllearning.ReadSkillMethod()
	admit, admitErr := skilllearning.AdmitMethod()
	codeTool, codeToolErr := codemode.ToolMethod()
	if err := errors.Join(modelErr, streamErr, selectedErr, selectedStreamErr, embedErr, documentErr, conversationErr, readErr, admitErr, codeToolErr); err != nil {
		return frame.Capability{}, err
	}
	return frame.NewCapability(HostReference,
		model.Method(), stream.Method(), selected.Method(), selectedStream.Method(), embed.Method(),
		document.Method(), conversation.Method(), read.Method(), admit.Method(), codeTool.Method())
})

type Unit struct {
	Name string
	// Contributions maps each contribution ID to its declared contract.
	Contributions map[string]*plugincontract.Capability
	// Requirements maps each RequirementSlot to its declared contract.
	Requirements map[string]*plugincontract.Capability
	Prepare      func(context.Context, Setup) (Prepared, error)
}

type Setup struct {
	Lifetime frame.Lifetime
	// Installation, Runtime and Host are empty when the package is isolated.
	Installation string
	Runtime      *client.Client
	Host         frame.Service
	Requirements map[string][]process.Import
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

type Prepared struct {
	Contributions map[string][]frame.Implementation
	// ToolSummary is the first thing a model reads about Tools before loading them.
	ToolSummary string
	Tools       []tool.Tool
	// Receipts is nil when the backend retains no command outcome; a lost reply
	// then stays unknown.
	Receipts pluginsdk.ReceiptReader
	Activate func(context.Context) error
}

func Serve(ctx context.Context, unit Unit) error {
	served, err := unit.process()
	if err != nil {
		return err
	}
	return process.ServeStdio(ctx, served)
}

// ServeChannel serves the unit on a channel other than the process's stdio,
// such as a connection relayed from the process Runtime started.
func ServeChannel(ctx context.Context, channel io.ReadWriteCloser, unit Unit) error {
	served, err := unit.process()
	if err != nil {
		return err
	}
	return process.Serve(ctx, channel, served)
}

func (u Unit) process() (process.Unit, error) {
	exports, err := u.exports()
	if err != nil {
		return process.Unit{}, err
	}
	imports, err := FixedImports()
	if err != nil {
		return process.Unit{}, err
	}
	for slot, contract := range u.Requirements {
		if _, fixed := imports[slot]; fixed || contract == nil {
			return process.Unit{}, fmt.Errorf("backend: invalid requirement slot %q", slot)
		}
		imports[slot] = contract.Service()
	}
	return process.Unit{ID: UnitID(u.Name), Imports: imports, Exports: exports, Prepare: func(ctx context.Context, setup process.Setup) (process.Prepared, error) {
		value, err := backendSetup(setup)
		if err != nil {
			return process.Prepared{}, err
		}
		return u.open(ctx, value, exports)
	}}, nil
}

// FixedImports returns the contract of each import every backend unit declares.
func FixedImports() (map[string]frame.Capability, error) {
	imports, runtimeErr := protocol.RuntimeCapabilities()
	host, hostErr := HostCapability()
	if err := errors.Join(runtimeErr, hostErr); err != nil {
		return nil, err
	}
	imports[HostImport] = host
	return imports, nil
}

// FixedExports returns the contract of each export every backend unit declares.
func FixedExports() (map[string]frame.Capability, error) {
	receipts, receiptsErr := pluginsdk.ReceiptsCapability()
	tools, toolsErr := pluginsdk.ToolsCapability()
	if err := errors.Join(receiptsErr, toolsErr); err != nil {
		return nil, err
	}
	return map[string]frame.Capability{ReceiptsExport: receipts, ToolsExport: tools}, nil
}

// Open prepares the unit inside the calling process and returns the exports
// Serve would offer Runtime for the same setup.
func (u Unit) Open(ctx context.Context, setup Setup) (process.Prepared, error) {
	exports, err := u.exports()
	if err != nil {
		return process.Prepared{}, err
	}
	return u.open(ctx, setup, exports)
}

func (u Unit) exports() (map[string]frame.Capability, error) {
	if u.Name == "" || u.Prepare == nil {
		return nil, errors.New("backend: name and preparation are required")
	}
	exports, err := FixedExports()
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

func backendSetup(setup process.Setup) (Setup, error) {
	value := Setup{Lifetime: setup.Lifetime, Requirements: maps.Clone(setup.Imports)}
	imports, err := protocol.RuntimeCapabilities()
	if err != nil {
		return Setup{}, err
	}
	host := setup.Imports[HostImport]
	delete(value.Requirements, HostImport)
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
		value.Runtime, err = client.NewFrame(services)
		if err != nil {
			return Setup{}, err
		}
		value.Installation = string(host[0].Source.InstallationID)
		value.Host = host[0].Service
	}
	return value, nil
}

func (u Unit) open(ctx context.Context, setup Setup, exports map[string]frame.Capability) (process.Prepared, error) {
	prepared, err := u.Prepare(ctx, setup)
	if err != nil {
		return process.Prepared{}, err
	}
	if len(prepared.Contributions) != len(u.Contributions) {
		return process.Prepared{}, errors.New("backend: prepared contributions differ from the declared contributions")
	}
	served := make(map[string]frame.Service, len(exports))
	for id := range u.Contributions {
		service, err := frame.Implement(exports[id], prepared.Contributions[id]...)
		if err != nil {
			return process.Prepared{}, fmt.Errorf("backend: contribution %s: %w", id, err)
		}
		served[id] = service
	}
	served[ReceiptsExport], err = serveReceipts(exports[ReceiptsExport], prepared.Receipts)
	if err != nil {
		return process.Prepared{}, err
	}
	served[ToolsExport], err = pluginsdk.ServeTools(prepared.ToolSummary, prepared.Tools, prepared.Receipts)
	if err != nil {
		return process.Prepared{}, err
	}
	return process.Prepared{Exports: served, Activate: prepared.Activate}, nil
}

func serveReceipts(contract frame.Capability, read pluginsdk.ReceiptReader) (frame.Service, error) {
	if read == nil {
		read = func(context.Context, pluginsdk.ReceiptRequest) (pluginsdk.Receipt, error) {
			return pluginsdk.Receipt{}, errors.New("backend: no command outcome is retained")
		}
	}
	method, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return nil, err
	}
	implementation, err := method.ImplementQuery(func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.Receipt, error) {
		if err := request.Validate(); err != nil {
			return pluginsdk.Receipt{}, err
		}
		return read(ctx, request)
	})
	if err != nil {
		return nil, err
	}
	return frame.Implement(contract, implementation)
}
