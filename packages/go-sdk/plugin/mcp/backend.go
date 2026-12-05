package mcp

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strings"
	"sync"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const InvokeMethod = "io.github.tangerg.flame/operations.invoke"
const DescribeMethod = "io.github.tangerg.flame/operations.describe"
const ValidateMethod = "io.github.tangerg.flame/operations.validate"

type invokeParams struct {
	sdk.ParamsBase
	Protocol   string            `json:"protocol"`
	Method     string            `json:"method"`
	Contract   framevalue.Digest `json:"contract"`
	Export     string            `json:"export,omitzero"`
	Capability framevalue.Digest `json:"capability,omitzero"`
	Input      jsontext.Value    `json:"input"`
	CommandID  CommandID         `json:"commandId,omitzero"`
}

func validateInvocation(method *frame.Method, id CommandID, input framevalue.JSON) error {
	var call frame.Invocation
	var err error
	if id == "" {
		call, err = frame.NewQueryInvocation(method.Name(), input)
	} else {
		call, err = frame.NewCommandInvocation(string(id), method.Name(), input)
	}
	if err == nil {
		err = method.ValidateInvocation(call)
	}
	if err != nil {
		return fmt.Errorf("plugin: %s %s invocation: %w", method.Kind(), method.Name(), err)
	}
	return nil
}

func newInvokeParams(method *frame.Method, id CommandID, input framevalue.JSON) (*invokeParams, error) {
	if err := validateInvocation(method, id, input); err != nil {
		return nil, err
	}
	return &invokeParams{Protocol: plugincontract.Protocol, Method: method.Name(), Contract: method.Identity().Digest(), Input: input.Bytes(), CommandID: id}, nil
}

// Only an omitted commandId encodes a query. JSON null and an empty string
// otherwise both decode to the zero value of CommandID.
var commandIDWireDecoder = json.WithUnmarshalers(json.UnmarshalFromFunc(func(dec *jsontext.Decoder, id *CommandID) error {
	token, err := dec.ReadToken()
	if err != nil {
		return err
	}
	if token.Kind() != '"' || token.String() == "" {
		return errCommandIDRequired
	}
	*id = CommandID(token.String())
	return nil
}))

func (p *invokeParams) UnmarshalJSON(data []byte) error {
	type wire invokeParams
	var decoded wire
	if err := json.Unmarshal(data, &decoded, json.RejectUnknownMembers(true), commandIDWireDecoder); err != nil {
		return err
	}
	if decoded.Protocol != plugincontract.Protocol || decoded.Method == "" || decoded.Contract.IsZero() || len(decoded.Input) == 0 {
		return errors.New("plugin: current backend protocol, method, contract and input are required")
	}
	if (decoded.Export == "") != decoded.Capability.IsZero() || decoded.Export != "" && !plugincontract.ValidExportName(decoded.Export) {
		return errors.New("plugin: capability export and contract must be supplied together")
	}
	*p = invokeParams(decoded)
	return nil
}

type protocolParams struct {
	sdk.ParamsBase
	Protocol string `json:"protocol"`
}

func (p *protocolParams) UnmarshalJSON(data []byte) error {
	type wire protocolParams
	var decoded wire
	if err := json.Unmarshal(data, &decoded, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if decoded.Protocol != plugincontract.Protocol {
		return errBackendProtocolRequired
	}
	*p = protocolParams(decoded)
	return nil
}

type Description struct {
	Protocol     string                   `json:"protocol"`
	Methods      []frame.MethodDescriptor `json:"methods"`
	Capabilities []CapabilityExport       `json:"capabilities"`
}

type boundMethod struct {
	contract *frame.Method
	validate func(jsontext.Value) error
	invoke   func(context.Context, *sdk.ServerSession, *invokeParams) (*methodResult[jsontext.Value], error)
	stream   func(context.Context, *sdk.ServerSession, *invokeParams) (iter.Seq2[streamValue, error], error)
}

type backendPhase uint8

const (
	backendRegistering backendPhase = iota
	backendPublished
	backendClosed
)

type Backend struct {
	server       *sdk.Server
	mu           sync.RWMutex
	methods      map[string]boundMethod
	capabilities map[string]*plugincontract.Capability
	phase        backendPhase
	closeDone    chan struct{}
	closeErr     error
	setup        func(context.Context, Setup) (io.Closer, error)
	activations  map[*sdk.ServerSession]*sessionActivation
	setupJoins   sync.WaitGroup
}

func NewBackend(server *sdk.Server) (*Backend, error) {
	if server == nil {
		return nil, errors.New("plugin: MCP server is required")
	}
	b := &Backend{server: server, methods: map[string]boundMethod{}, capabilities: map[string]*plugincontract.Capability{}, activations: map[*sdk.ServerSession]*sessionActivation{}, closeDone: make(chan struct{})}
	for _, register := range []func() error{
		b.registerSetup,
		func() error { return sdk.AddReceivingCustomMethod(server, InvokeMethod, b.invoke) },
		func() error { return sdk.AddReceivingCustomMethod(server, ValidateMethod, b.validateInput) },
		func() error { return sdk.AddReceivingCustomMethod(server, DescribeMethod, b.describe) },
	} {
		if err := register(); err != nil {
			return nil, err
		}
	}
	server.AddReceivingMiddleware(b.admitBusiness)
	return b, nil
}

func (b *Backend) admitBusiness(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
		if _, tool := request.(*sdk.CallToolRequest); method == InvokeMethod || tool {
			session, _ := request.GetSession().(*sdk.ServerSession)
			b.mu.RLock()
			published := b.phase == backendPublished
			requiresSetup := b.setup != nil
			activation := b.activations[session]
			b.mu.RUnlock()
			if !published {
				return nil, errors.New("plugin: backend is not published")
			}
			if requiresSetup && (activation == nil || !activation.active()) {
				return nil, errors.New("plugin: active backend session is required")
			}
		}
		return next(ctx, method, request)
	}
}

func (b *Backend) invoke(ctx context.Context, session *sdk.ServerSession, params *invokeParams) (*methodResult[jsontext.Value], error) {
	method, err := b.resolveMethod(params)
	if err != nil {
		return nil, err
	}
	if method.stream != nil {
		return invokeBackendStream(ctx, session, method, params)
	}
	return method.invoke(ctx, session, params)
}

func (b *Backend) validateInput(_ context.Context, _ *sdk.ServerSession, params *invokeParams) (*methodResult[string], error) {
	method, err := b.resolveMethod(params)
	if err != nil {
		return nil, err
	}
	if params.CommandID != "" {
		return nil, errors.New("plugin: input validation cannot carry a command identity")
	}
	if err := method.validate(params.Input); err != nil {
		return reply(err.Error(), nil, nil)
	}
	return reply("", nil, nil)
}

func (b *Backend) describe(_ context.Context, _ *sdk.ServerSession, params *protocolParams) (*methodResult[Description], error) {
	if params == nil {
		return nil, errBackendProtocolRequired
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.phase != backendPublished {
		return nil, errors.New("plugin: backend is not published")
	}
	methods := make([]frame.MethodDescriptor, 0, len(b.methods))
	for _, method := range b.methods {
		methods = append(methods, method.contract.Descriptor())
	}
	slices.SortFunc(methods, func(a, b frame.MethodDescriptor) int { return strings.Compare(a.Name, b.Name) })
	capabilities := make([]CapabilityExport, 0, len(b.capabilities))
	for name, capability := range b.capabilities {
		capabilities = append(capabilities, CapabilityExport{Name: name, Contract: capability.Descriptor()})
	}
	slices.SortFunc(capabilities, func(a, b CapabilityExport) int { return strings.Compare(a.Name, b.Name) })
	return reply(Description{Protocol: plugincontract.Protocol, Methods: methods, Capabilities: capabilities}, nil, nil)
}

func (b *Backend) resolveMethod(params *invokeParams) (boundMethod, error) {
	if params == nil {
		return boundMethod{}, errBackendProtocolRequired
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	method, found := b.methods[params.Method]
	if b.phase != backendPublished || !found {
		return boundMethod{}, errors.New("plugin: operation export is not published")
	}
	if params.Contract != method.contract.Identity().Digest() {
		return boundMethod{}, errors.New("plugin: operation contract mismatch")
	}
	if err := b.checkCapability(params); err != nil {
		return boundMethod{}, err
	}
	return method, nil
}

func (b *Backend) Publish() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.phase != backendRegistering {
		return errors.New("plugin: backend is already published")
	}
	b.phase = backendPublished
	return nil
}

func (b *Backend) register(method boundMethod) error {
	if b == nil {
		return errors.New("plugin: backend is required")
	}
	if method.contract == nil || method.validate == nil || method.invoke == nil && method.stream == nil {
		return errors.New("plugin: admitted method and handler are required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.phase != backendRegistering {
		return errors.New("plugin: published backend cannot change exports")
	}
	if _, found := b.methods[method.contract.Name()]; found {
		return errors.New("plugin: duplicate operation export")
	}
	b.methods[method.contract.Name()] = method
	return nil
}

func Describe(ctx context.Context, session *sdk.ClientSession) (Description, error) {
	var zero Description
	if session == nil {
		return zero, errClientSessionRequired
	}
	result, err := sdk.CallCustomMethod[*protocolParams, *methodResult[Description]](ctx, session, DescribeMethod, &protocolParams{Protocol: plugincontract.Protocol})
	if err != nil {
		return zero, err
	}
	value, err := result.value(DescribeMethod)
	if err != nil {
		return zero, err
	}
	if value.Protocol != plugincontract.Protocol {
		return zero, fmt.Errorf("%w: protocol differs from the requested version", ErrBackendContractMismatch)
	}
	return value, nil
}
