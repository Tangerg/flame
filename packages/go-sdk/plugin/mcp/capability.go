package mcp

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

type CapabilityExport struct {
	Name     string                              `json:"name"`
	Contract plugincontract.CapabilityDescriptor `json:"contract"`
}

// ErrBackendContractMismatch reports an incompatible description from a backend
// that answered the contract inquiry.
var ErrBackendContractMismatch = errors.New("plugin: incompatible backend contract")

func (b *Backend) BindCapability(name string, contract *plugincontract.Capability) error {
	if b == nil || contract == nil || contract.Identity().Validate() != nil || !plugincontract.ValidExportName(name) {
		return errors.New("plugin: backend, capability and valid export name are required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.phase != backendRegistering {
		return errors.New("plugin: published backend cannot change exports")
	}
	if _, exists := b.capabilities[name]; exists {
		return errors.New("plugin: duplicate capability export")
	}
	for _, descriptor := range contract.Descriptor().Methods {
		required, _ := contract.Method(descriptor.Name)
		method, exists := b.methods[descriptor.Name]
		if !exists || method.contract.Identity() != required.Identity() {
			return fmt.Errorf("plugin: capability export %s requires exact method %s", name, descriptor.Name)
		}
	}
	b.capabilities[name] = new(*contract)
	return nil
}

// Called with the Backend read lock held.
func (b *Backend) checkCapability(params *invokeParams) error {
	member := params.Method
	if member == ReceiptMethod {
		var request ReceiptRequest
		if err := json.Unmarshal(params.Input, &request); err != nil {
			return err
		}
		member = request.Method
	}
	if params.Export == "" {
		for _, contract := range b.capabilities {
			if _, found := contract.Method(member); found {
				return errors.New("plugin: capability member requires its export binding")
			}
		}
		return nil
	}
	contract, exists := b.capabilities[params.Export]
	if !exists || contract.Identity().Digest() != params.Capability {
		return errors.New("plugin: capability export contract mismatch")
	}
	if _, found := contract.Method(member); !found {
		return errors.New("plugin: method is not in the capability export")
	}
	return nil
}

type CapabilityBinding struct {
	session  *sdk.ClientSession
	export   string
	contract *plugincontract.Capability
}

func NewCapabilityBinding(session *sdk.ClientSession, name string, contract *plugincontract.Capability) (*CapabilityBinding, error) {
	if session == nil || contract == nil || contract.Identity().Validate() != nil || !plugincontract.ValidExportName(name) {
		return nil, errors.New("plugin: session, capability and valid export name are required")
	}
	return &CapabilityBinding{session: session, export: name, contract: new(*contract)}, nil
}

func ResolveCapability(ctx context.Context, session *sdk.ClientSession, name string, required *plugincontract.Capability) (*CapabilityBinding, error) {
	binding, err := NewCapabilityBinding(session, name, required)
	if err != nil {
		return nil, err
	}
	published, err := readCapabilityExports(ctx, session)
	if err != nil {
		return nil, err
	}
	if err := published.require(name, binding.contract); err != nil {
		return nil, err
	}
	return binding, nil
}

func VerifyCapabilities(ctx context.Context, session *sdk.ClientSession, required []CapabilityExport) error {
	expected := make(capabilityExports, len(required))
	for _, exported := range required {
		if !plugincontract.ValidExportName(exported.Name) || expected[exported.Name] != nil {
			return errors.New("plugin: invalid or duplicate declared capability export")
		}
		contract, err := plugincontract.AdmitCapability(exported.Contract)
		if err != nil {
			return err
		}
		expected[exported.Name] = contract
	}
	published, err := readCapabilityExports(ctx, session)
	if err != nil {
		return err
	}
	if len(published) != len(expected) {
		return fmt.Errorf("%w: expected %d capability exports, backend published %d", ErrBackendContractMismatch, len(expected), len(published))
	}
	for _, exported := range required {
		if err := published.require(exported.Name, expected[exported.Name]); err != nil {
			return err
		}
	}
	return nil
}

type capabilityExports map[string]*plugincontract.Capability

func (exports capabilityExports) require(name string, expected *plugincontract.Capability) error {
	if actual := exports[name]; actual == nil || actual.Identity() != expected.Identity() {
		return fmt.Errorf("%w: capability export %q differs from its declaration", ErrBackendContractMismatch, name)
	}
	return nil
}

func readCapabilityExports(ctx context.Context, session *sdk.ClientSession) (capabilityExports, error) {
	description, err := Describe(ctx, session)
	if err != nil {
		return nil, err
	}
	exports, err := admitDescription(description)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBackendContractMismatch, err)
	}
	return exports, nil
}

func admitDescription(description Description) (capabilityExports, error) {
	methods := make(map[string]framevalue.JSON, len(description.Methods))
	for _, descriptor := range description.Methods {
		if _, exists := methods[descriptor.Name]; exists {
			return nil, errors.New("plugin: duplicate published method")
		}
		method, err := frame.AdmitMethod(descriptor)
		if err != nil {
			return nil, err
		}
		methods[descriptor.Name] = method.Identity()
	}
	exports := make(capabilityExports, len(description.Capabilities))
	for _, published := range description.Capabilities {
		if !plugincontract.ValidExportName(published.Name) || exports[published.Name] != nil {
			return nil, errors.New("plugin: invalid or duplicate published capability export")
		}
		actual, err := plugincontract.AdmitCapability(published.Contract)
		if err != nil {
			return nil, err
		}
		for _, descriptor := range actual.Descriptor().Methods {
			method, _ := actual.Method(descriptor.Name)
			if methods[descriptor.Name] != method.Identity() {
				return nil, errors.New("plugin: capability method is not published with its exact contract")
			}
		}
		exports[published.Name] = actual
	}
	return exports, nil
}

func (b *CapabilityBinding) Method(name string) (*Binding, error) {
	if b == nil {
		return nil, errors.New("plugin: capability binding is required")
	}
	method, found := b.contract.Method(name)
	if !found {
		return nil, errors.New("plugin: method is not in the capability contract")
	}
	return &Binding{session: b.session, method: method, export: b.export, capability: b.contract.Identity().Digest()}, nil
}
