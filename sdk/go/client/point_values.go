package client

import (
	"context"
	"errors"
	"reflect"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type PointResolver interface {
	ResolvePluginPoint(context.Context, protocol.ResolvePluginPointRequest) (*protocol.PointResult, error)
}

type PointValue[T any] struct {
	Source protocol.Source
	Value  T
}

func ResolvePointValues[T any](ctx context.Context, caller PointResolver, owner protocol.ReleaseID, pointID string, contract *plugincontract.Point, target framecall.Target, attributes any, order []protocol.Source) ([]PointValue[T], error) {
	if lo.IsNil(caller) || contract == nil {
		return nil, errors.New("runtime: point resolver and admitted contract are required")
	}
	contract = new(*contract)
	if err := requirePointValueType[T](contract); err != nil {
		return nil, err
	}
	contextJSON, err := framevalue.EncodeJSON(attributes)
	if err != nil {
		return nil, err
	}
	bindings, err := caller.ResolvePluginPoint(ctx, protocol.ResolvePluginPointRequest{Owner: owner, PointID: pointID, Target: target, Attributes: contextJSON.Bytes(), Order: order})
	if err != nil {
		return nil, err
	}
	if bindings == nil || bindings.Version == "" || order != nil && len(order) != len(bindings.Matches) {
		return nil, protocol.ErrInvalidResponse
	}
	if err := protocol.ValidateWireTree(*bindings); err != nil {
		return nil, errors.Join(protocol.ErrInvalidResponse, err)
	}
	values := make([]PointValue[T], 0, len(bindings.Matches))
	reference, digest := contract.Definition().Reference, contract.Identity().Digest().String()
	for index, binding := range bindings.Matches {
		source := binding.Source
		consistent := binding.ID == source.ContributionID && binding.Contract == source.Contract
		admitted := source.Contract == reference && source.ContractDigest == digest
		if !consistent || !admitted || order != nil && order[index] != source {
			return nil, protocol.ErrInvalidResponse
		}
		value, err := decodePointValue[T](contract, binding.Value)
		if err != nil {
			return nil, errors.Join(protocol.ErrInvalidResponse, err)
		}
		values = append(values, PointValue[T]{Source: source, Value: value})
	}
	return values, nil
}

func requirePointValueType[T any](contract *plugincontract.Point) error {
	if err := framevalue.ValidateType(reflect.TypeFor[T]()); err != nil {
		return err
	}
	schema, err := framevalue.SchemaFor[T]()
	if err != nil {
		return err
	}
	actual, err := framevalue.ParseJSON(schema)
	if err != nil {
		return err
	}
	required, err := framevalue.ParseJSON(contract.Definition().Value)
	if err != nil {
		return err
	}
	if actual != required {
		return errors.New("runtime: consumer type differs from its point value schema")
	}
	return nil
}

func decodePointValue[T any](contract *plugincontract.Point, encoded []byte) (T, error) {
	var value T
	input, err := framevalue.ParseJSON(encoded)
	if err != nil {
		return value, err
	}
	if err := contract.ValidateValue(input); err != nil {
		return value, err
	}
	err = input.Decode(&value)
	return value, err
}
