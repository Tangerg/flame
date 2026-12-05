package mcp

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"unicode/utf8"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

type Method[P, R any] struct {
	contract *frame.Method
}

var (
	errQueryCommandIdentity    = errors.New("plugin: query must not carry a command identity")
	errClientSessionRequired   = errors.New("plugin: client session is required")
	errBackendProtocolRequired = errors.New("plugin: current backend protocol is required")
	errInvalidCallbackRef      = errors.New("plugin: callback reference is invalid")
)

// Only the contract owner defines wire identity; deriving schemas from these types
// would give a relocated implementation a different authority.
func ImplementMethod[P, R any](owner *plugincontract.Capability, name string) (*Method[P, R], error) {
	if owner == nil {
		return nil, errors.New("plugin: method contract is required")
	}
	method, ok := owner.Method(name)
	if !ok {
		return nil, fmt.Errorf("plugin: contract does not publish method %q", name)
	}
	if method.Streaming() {
		return nil, errors.New("plugin: streaming contract requires a streaming implementation")
	}
	if err := validateMethodCodecs[P, R](name); err != nil {
		return nil, err
	}
	return &Method[P, R]{contract: method}, nil
}

type MethodSet struct {
	owner *plugincontract.Capability
	errs  []error
}

func NewMethodSet(owner *plugincontract.Capability) *MethodSet { return &MethodSet{owner: owner} }

func Implement[P, R any](set *MethodSet, name string) *Method[P, R] {
	method, err := ImplementMethod[P, R](set.owner, name)
	set.errs = append(set.errs, err)
	return method
}

func (s *MethodSet) Err() error { return errors.Join(s.errs...) }

func NewMethod[P, R any](config frame.MethodConfig) (*Method[P, R], error) {
	if err := validateMethodDescription(config.Description); err != nil {
		return nil, err
	}
	contract, err := frame.NewMethod[P, R](config)
	if err != nil {
		return nil, err
	}
	return &Method[P, R]{contract: contract}, nil
}

func validateMethodDescription(description string) error {
	if description == "" || !utf8.ValidString(description) {
		return errors.New("plugin: method description is required")
	}
	return nil
}

func validateMethodCodecs[P, R any](name string) error {
	if err := framevalue.ValidateType(reflect.TypeFor[P]()); err != nil {
		return fmt.Errorf("plugin: %s input codec: %w", name, err)
	}
	if err := framevalue.ValidateType(reflect.TypeFor[R]()); err != nil {
		return fmt.Errorf("plugin: %s output codec: %w", name, err)
	}
	return nil
}

// Definition returns an independent handle to the admitted Frame method.
func (m *Method[P, R]) Definition() *frame.Method { return new(*m.contract) }

func (m *Method[P, R]) Name() string                       { return m.contract.Name() }
func (m *Method[P, R]) Descriptor() frame.MethodDescriptor { return m.contract.Descriptor() }

// Raw input admission precedes typed business execution. Re-encoding the decoded
// value would erase missing required members by inserting their Go zero values.
func (m *Method[P, R]) RegisterServer(backend *Backend, classify Classifier, handler func(context.Context, *sdk.ServerSession, Command[P]) (R, error)) error {
	if backend == nil || handler == nil {
		return errors.New("plugin: backend and method handler are required")
	}
	return backend.register(m.bind(classify, handler))
}

func (m *Method[P, R]) bind(classify Classifier, handler func(context.Context, *sdk.ServerSession, Command[P]) (R, error)) boundMethod {
	contract := m.contract
	return boundMethod{contract: contract, validate: validateMethodInput[P](contract), invoke: func(ctx context.Context, session *sdk.ServerSession, wire *invokeParams) (*methodResult[jsontext.Value], error) {
		ctx, command, err := admitCommand[P](ctx, contract, wire)
		if err != nil {
			return nil, err
		}
		value, operationErr := handler(ctx, session, command)
		var encoded jsontext.Value
		if operationErr == nil {
			encoded, err = json.Marshal(value)
			if err != nil {
				return nil, err
			}
			if err := contract.ValidateOutput(encoded); err != nil {
				return nil, fmt.Errorf("plugin: %s output: %w", contract.Name(), err)
			}
		}
		return reply(encoded, operationErr, classify)
	}}
}

func validateMethodInput[P any](contract *frame.Method) func(jsontext.Value) error {
	return func(data jsontext.Value) error {
		_, input, err := decodeMethodInput[P](data)
		if err != nil {
			return err
		}
		return contract.ValidateInput(input)
	}
}

func (m *Method[P, R]) Call(ctx context.Context, session *sdk.ClientSession, input P) (R, error) {
	return m.inSession(session).Call(ctx, input)
}

func (m *Method[P, R]) CallCommand(ctx context.Context, session *sdk.ClientSession, id CommandID, input P) (R, error) {
	return m.inSession(session).CallCommand(ctx, id, input)
}

func (m *Method[P, R]) inSession(session *sdk.ClientSession) *BoundMethod[P, R] {
	return &BoundMethod[P, R]{binding: &Binding{session: session, method: m.contract}}
}

type BoundMethod[P, R any] struct {
	binding *Binding
}

func (m *Method[P, R]) Bind(capability *CapabilityBinding) (*BoundMethod[P, R], error) {
	if m == nil {
		return nil, errors.New("plugin: method is required")
	}
	binding, err := capability.Method(m.Name())
	if err != nil {
		return nil, err
	}
	if m.contract.Identity() != binding.method.Identity() {
		return nil, errors.New("plugin: typed method differs from capability contract")
	}
	return &BoundMethod[P, R]{binding: binding}, nil
}

func (m *BoundMethod[P, R]) Call(ctx context.Context, input P) (R, error) {
	return m.CallWithMetadata(ctx, input, sdk.ParamsBase{})
}

func (m *BoundMethod[P, R]) CallWithMetadata(ctx context.Context, input P, metadata sdk.ParamsBase) (R, error) {
	var zero R
	if m.binding.method.Kind() != frame.Query {
		return zero, errors.New("plugin: command requires a logical identity")
	}
	return m.call(ctx, "", input, metadata)
}

func (m *BoundMethod[P, R]) CallCommand(ctx context.Context, id CommandID, input P) (R, error) {
	var zero R
	if m.binding.method.Kind() != frame.Command {
		return zero, errQueryCommandIdentity
	}
	if err := id.Validate(); err != nil {
		return zero, err
	}
	return m.call(ctx, id, input, sdk.ParamsBase{})
}

func (m *BoundMethod[P, R]) call(ctx context.Context, id CommandID, input P, metadata sdk.ParamsBase) (R, error) {
	var zero R
	if m.binding.session == nil {
		return zero, errClientSessionRequired
	}
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return zero, err
	}
	raw, err := m.binding.invoke(ctx, id, admitted, metadata)
	if err != nil {
		return zero, err
	}
	return decodeResultValue[R](raw)
}

func (m *BoundMethod[P, R]) ReadReceipt(ctx context.Context, id CommandID, input P) (R, bool, error) {
	var zero R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return zero, false, err
	}
	value, found, err := m.binding.ReadReceipt(ctx, id, admitted)
	if err != nil || !found {
		return zero, found, err
	}
	var result R
	if err := value.Decode(&result); err != nil {
		return zero, false, err
	}
	return result, true, nil
}

func admitCommand[P any](ctx context.Context, contract *frame.Method, wire *invokeParams) (context.Context, Command[P], error) {
	input, admitted, err := decodeMethodInput[P](wire.Input)
	if err != nil {
		return ctx, Command[P]{}, err
	}
	if contract.Kind() == frame.Query && wire.CommandID != "" {
		return ctx, Command[P]{}, errQueryCommandIdentity
	}
	if contract.Kind() == frame.Command {
		if err := wire.CommandID.Validate(); err != nil {
			return ctx, Command[P]{}, err
		}
	}
	if err := contract.ValidateInput(admitted); err != nil {
		return ctx, Command[P]{}, fmt.Errorf("plugin: %s input: %w", contract.Name(), err)
	}
	ctx = context.WithValue(ctx, requestInputKey{}, admitted)
	ctx, err = bindInvocationMetadata(ctx, wire.Meta, contract)
	if err != nil {
		return ctx, Command[P]{}, err
	}
	ctx, err = bindCallbackMetadata(ctx, wire.Meta)
	if err != nil {
		return ctx, Command[P]{}, err
	}
	return ctx, Command[P]{ID: wire.CommandID, Input: input, inputJSON: admitted}, nil
}
