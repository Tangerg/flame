package contract

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"slices"

	"github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/frame/sdk/go/value"
)

const Protocol = "io.github.tangerg.flame/plugin/2"

type Composition string

const (
	Collection Composition = "collection"
	Selection  Composition = "selection"
	Decoration Composition = "decoration"
)

func (c Composition) Validate() error {
	switch c {
	case Collection, Selection, Decoration:
		return nil
	default:
		return errors.New("plugin contract: unknown composition")
	}
}

type CapabilityConfig struct {
	Reference       string
	Composition     Composition
	Scope           string
	SnapshotStreams []string
}

type CapabilityDescriptor struct {
	Protocol        string                   `json:"protocol"`
	Reference       string                   `json:"reference"`
	Composition     Composition              `json:"composition"`
	Scope           string                   `json:"scope"`
	SnapshotStreams []string                 `json:"snapshotStreams,omitempty"`
	Methods         []frame.MethodDescriptor `json:"methods"`
}

type Capability struct {
	service         frame.Capability
	composition     Composition
	scope           string
	snapshotStreams []string
	identity        value.JSON
}

func NewCapability(config CapabilityConfig, methods ...frame.Method) (*Capability, error) {
	service, err := frame.NewCapability(config.Reference, methods...)
	if err != nil {
		return nil, err
	}
	return publishCapability(service, config.Composition, config.Scope, config.SnapshotStreams)
}

func ParseCapability(data []byte) (*Capability, error) {
	if err := value.CheckDescriptor(data); err != nil {
		return nil, err
	}
	var descriptor CapabilityDescriptor
	if err := value.DecodeValue(data, &descriptor, "plugin contract"); err != nil {
		return nil, err
	}
	return AdmitCapability(descriptor)
}

func AdmitCapability(descriptor CapabilityDescriptor) (*Capability, error) {
	if descriptor.Protocol != Protocol {
		return nil, errors.New("plugin contract: current protocol is required")
	}
	service, err := frame.AdmitCapability(frame.CapabilityDescriptor{
		Protocol: frame.CapabilityProtocol, Reference: descriptor.Reference, Methods: descriptor.Methods,
	})
	if err != nil {
		return nil, err
	}
	return publishCapability(service, descriptor.Composition, descriptor.Scope, descriptor.SnapshotStreams)
}

func publishCapability(service frame.Capability, composition Composition, scope string, snapshots []string) (*Capability, error) {
	if !frame.ValidName(scope) {
		return nil, errors.New("plugin contract: target scope is required")
	}
	if err := composition.Validate(); err != nil {
		return nil, err
	}
	for _, method := range service.Methods() {
		if !frame.ValidName(method.Target()) {
			return nil, errors.New("plugin contract: each method requires a concrete target scope")
		}
	}
	snapshots = slices.Clone(snapshots)
	slices.Sort(snapshots)
	for i, name := range snapshots {
		method, found := service.Method(name)
		if !found || method.Kind() != frame.Query || !method.Streaming() || (i > 0 && snapshots[i-1] == name) {
			return nil, fmt.Errorf("plugin contract: snapshot stream %q must name a distinct streaming query", name)
		}
	}
	c := &Capability{service: service, composition: composition, scope: scope, snapshotStreams: snapshots}
	if err := value.CheckDescriptorValue(c.Descriptor()); err != nil {
		return nil, err
	}
	identity, err := value.EncodeJSON(c.descriptor(service.IdentityModel()))
	if err != nil {
		return nil, err
	}
	c.identity = identity
	return c, nil
}

func (d CapabilityDescriptor) Clone() CapabilityDescriptor {
	d.SnapshotStreams = slices.Clone(d.SnapshotStreams)
	d.Methods = slices.Clone(d.Methods)
	for index, method := range d.Methods {
		method.Input, method.Output, method.Stream = slices.Clone(method.Input), slices.Clone(method.Output), slices.Clone(method.Stream)
		d.Methods[index] = method
	}
	return d
}

func (c *Capability) Descriptor() CapabilityDescriptor {
	return c.descriptor(c.service)
}

func (c *Capability) descriptor(service frame.Capability) CapabilityDescriptor {
	d := service.Descriptor()
	return CapabilityDescriptor{Protocol: Protocol, Reference: d.Reference, Composition: c.composition, Scope: c.scope, SnapshotStreams: slices.Clone(c.snapshotStreams), Methods: d.Methods}
}

func (c *Capability) WriteDescriptor(w io.Writer) error {
	encoded, err := value.EncodeJSON(c.Descriptor())
	if err != nil {
		return fmt.Errorf("plugin contract: encode descriptor: %w", err)
	}
	_, err = w.Write(encoded.Bytes())
	return err
}

func Publish(define func() (*Capability, error)) {
	capability, err := define()
	if err == nil {
		err = capability.WriteDescriptor(os.Stdout)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func (c *Capability) Config() CapabilityConfig {
	return CapabilityConfig{Reference: c.service.Reference(), Composition: c.composition, Scope: c.scope, SnapshotStreams: slices.Clone(c.snapshotStreams)}
}

// SnapshotStream promises that a new subscription supplies a complete
// current snapshot without replaying an earlier invocation.
func (c *Capability) SnapshotStream(name string) bool {
	return slices.Contains(c.snapshotStreams, name)
}

func (c *Capability) Methods() []frame.Method { return c.service.Methods() }

func (c *Capability) Identity() value.JSON { return c.identity }

func (c *Capability) Service() frame.Capability { return c.service }

func (c *Capability) Method(name string) (frame.Method, bool) {
	if c == nil {
		return frame.Method{}, false
	}
	return c.service.Method(name)
}

func MethodKindFor(encoded []byte, name string) (frame.MethodKind, error) {
	capability, err := ParseCapability(encoded)
	if err != nil {
		return "", err
	}
	method, found := capability.Method(name)
	if !found {
		return "", fmt.Errorf("plugin contract: unknown method %q", name)
	}
	return method.Kind(), nil
}
