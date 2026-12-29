package contract

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strings"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type PointOrdering string

const (
	CanonicalKeys PointOrdering = "canonicalKeys"
	ExplicitList  PointOrdering = "explicitList"
)

func (PointOrdering) JSONSchemaEnum() []string {
	return []string{string(CanonicalKeys), string(ExplicitList)}
}

type PointDescriptor struct {
	Protocol      string         `json:"protocol"`
	Reference     string         `json:"reference"`
	Composition   Composition    `json:"composition"`
	Scope         string         `json:"scope"`
	Optional      bool           `json:"optional"`
	Ordering      PointOrdering  `json:"ordering"`
	Value         jsontext.Value `json:"value"`
	Applicability jsontext.Value `json:"applicability"`
}

func (d PointDescriptor) clone() PointDescriptor {
	d.Value = slices.Clone(d.Value)
	d.Applicability = slices.Clone(d.Applicability)
	return d
}

type Point struct {
	descriptor    PointDescriptor
	identity      framevalue.JSON
	value         framevalue.Schema
	applicability framevalue.Schema
}

func ParsePoint(data []byte) (*Point, error) {
	if err := framevalue.CheckDescriptor(data); err != nil {
		return nil, err
	}
	var descriptor PointDescriptor
	if err := framevalue.DecodeValue(data, &descriptor, "point"); err != nil {
		return nil, err
	}
	return AdmitPoint(descriptor)
}

func (d PointDescriptor) validate() error {
	if d.Protocol != Protocol || !frame.ValidName(d.Reference) || !frame.ValidName(d.Scope) {
		return errors.New("point: current protocol, reference and scope are required")
	}
	if err := d.Composition.Validate(); err != nil {
		return err
	}
	if d.Ordering != CanonicalKeys && d.Ordering != ExplicitList || d.Composition != Collection && d.Ordering != ExplicitList {
		return errors.New("point: selection and decoration require explicit composition")
	}
	for _, raw := range []jsontext.Value{d.Value, d.Applicability} {
		if err := framevalue.CheckDescriptor(raw); err != nil {
			return err
		}
	}
	encoded, err := framevalue.EncodeJSON(d)
	if err != nil {
		return err
	}
	return framevalue.CheckDescriptor(encoded.Bytes())
}

func AdmitPoint(descriptor PointDescriptor) (*Point, error) {
	if err := descriptor.validate(); err != nil {
		return nil, err
	}
	descriptor = descriptor.clone()
	value, err := framevalue.AdmitSchema(descriptor.Value)
	if err != nil {
		return nil, fmt.Errorf("point: value schema: %w", err)
	}
	applicability, err := framevalue.AdmitSchema(descriptor.Applicability)
	if err != nil {
		return nil, fmt.Errorf("point: applicability schema: %w", err)
	}
	identity, err := framevalue.EncodeJSON(descriptor)
	if err != nil {
		return nil, err
	}
	return &Point{descriptor: descriptor, identity: identity, value: value, applicability: applicability}, nil
}

func (p *Point) Definition() PointDescriptor { return p.descriptor.clone() }
func (p *Point) Identity() framevalue.JSON   { return p.identity }

// MarshalJSON writes the descriptor, from which UnmarshalJSON admits the same
// contract again.
func (p *Point) MarshalJSON() ([]byte, error) { return p.identity.MarshalJSON() }

func (p *Point) UnmarshalJSON(data []byte) error {
	parsed, err := ParsePoint(data)
	if err != nil {
		return err
	}
	*p = *parsed
	return nil
}

func (Point) JSONSchemaModel() any { return PointDescriptor{} }

func (p *Point) ValidateValue(value framevalue.JSON) error {
	if err := value.Validate(); err != nil {
		return err
	}
	return p.value.Validate(value.Bytes())
}

type PointContext struct {
	Target     framecall.Target `json:"target"`
	Attributes jsontext.Value   `json:"attributes"`
}

func (p *Point) Applicable(context PointContext) (bool, error) {
	if err := context.Target.Validate(); err != nil {
		return false, err
	}
	if context.Target.Scope != p.descriptor.Scope {
		return false, errors.New("point: target scope differs from its contract")
	}
	attributes, err := framevalue.ParseJSON(context.Attributes)
	if err != nil {
		return false, err
	}
	context.Attributes = attributes.Bytes()
	input, err := framevalue.EncodeJSON(context)
	if err != nil {
		return false, err
	}
	if err := p.applicability.Validate(input.Bytes()); err != nil {
		if errors.Is(err, framevalue.ErrLimit) {
			return false, err
		}
		return false, nil
	}
	return true, nil
}

const maxContributionKeyBytes = 512

type PointValue struct {
	Key  string
	Data framevalue.JSON
}

// Resolve enumerates eligible sources when order is absent. An explicit
// list chooses a selection or orders the entire collection or decoration.
func (p *Point) Resolve(values []PointValue, order []string) ([]PointValue, error) {
	byKey, err := p.indexValues(values)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 && !p.descriptor.Optional {
		return nil, errors.New("point: required point has no applicable contributions")
	}
	if order == nil {
		result := slices.Clone(values)
		slices.SortFunc(result, func(a, b PointValue) int { return strings.Compare(a.Key, b.Key) })
		return result, nil
	}
	if p.descriptor.Ordering == CanonicalKeys {
		return nil, errors.New("point: canonical collection rejects an explicit order")
	}
	if p.descriptor.Composition == Selection && len(order) > 1 {
		return nil, errors.New("point: selection requires one explicit contribution")
	}
	result, err := orderedValues(byKey, order)
	if err != nil {
		return nil, err
	}
	if p.descriptor.Composition != Selection && len(result) != len(values) {
		return nil, errors.New("point: explicit order omits an applicable contribution")
	}
	if len(result) == 0 && !p.descriptor.Optional {
		return nil, errors.New("point: required point needs an explicit composition")
	}
	return result, nil
}

func (p *Point) indexValues(values []PointValue) (map[string]PointValue, error) {
	byKey := make(map[string]PointValue, len(values))
	for _, value := range values {
		if value.Key == "" || len(value.Key) > maxContributionKeyBytes {
			return nil, errors.New("point: canonical contribution key is required")
		}
		if _, exists := byKey[value.Key]; exists {
			return nil, fmt.Errorf("point: duplicate contribution %s", value.Key)
		}
		if err := p.ValidateValue(value.Data); err != nil {
			return nil, fmt.Errorf("point: contribution %s: %w", value.Key, err)
		}
		byKey[value.Key] = value
	}
	return byKey, nil
}

func orderedValues(byKey map[string]PointValue, order []string) ([]PointValue, error) {
	result := make([]PointValue, 0, len(order))
	seen := make(map[string]bool, len(order))
	for _, key := range order {
		value, found := byKey[key]
		if !found || seen[key] {
			return nil, fmt.Errorf("point: unknown or duplicate ordered contribution %s", key)
		}
		seen[key] = true
		result = append(result, value)
	}
	return result, nil
}
