package pluginservices

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func originalSkillReceipt[R any](ctx context.Context, calls *CommandCalls, record plugin.CommandBinding) (_ R, returned error) {
	var value R
	contract, err := plugincontract.ParseCapability(record.Contract.Bytes())
	if err != nil {
		return value, err
	}
	method, found := contract.Method(record.Method)
	if !found {
		return value, frame.ErrContractMismatch
	}
	source, err := calls.original(ctx, record)
	if err != nil {
		return value, err
	}
	ctx, err = framecall.WithInvocation(ctx, record.Invocation)
	if err != nil {
		return value, err
	}
	connection, err := calls.backends.BorrowActivation(ctx, source.ServerID, record.Activation)
	if err != nil {
		return value, err
	}
	defer func() { returned = errors.Join(returned, connection.Close()) }()
	reply, found, err := connection.Receipt(ctx, record.Method, record.ID, record.Input)
	if err != nil {
		return value, err
	}
	if !found {
		return value, plugin.ErrCommandUnconfirmed
	}
	if err := method.ValidateOutput(reply.Bytes()); err != nil {
		return value, errors.Join(frame.ErrContractMismatch, err)
	}
	err = json.Unmarshal(reply.Bytes(), &value, json.RejectUnknownMembers(true))
	return value, err
}
