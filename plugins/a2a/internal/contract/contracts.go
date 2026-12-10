package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/a2a/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	"github.com/Tangerg/flame/plugins/a2a/contracts"
	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	Agents     frame.TypedMethod[struct{}, wire.Agents]
	Send       frame.TypedMethod[wire.SendRequest, wire.Result]
	Status     frame.TypedMethod[wire.TaskRequest, wire.Result]
	Cancel     frame.TypedMethod[wire.TaskRequest, wire.Result]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(contracts.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability: capability,
		Agents:     plugincontract.Bind[struct{}, wire.Agents](methods, contracts.AgentsV1Method),
		Send:       plugincontract.Bind[wire.SendRequest, wire.Result](methods, contracts.SendV1Method),
		Status:     plugincontract.Bind[wire.TaskRequest, wire.Result](methods, contracts.StatusV1Method),
		Cancel:     plugincontract.Bind[wire.TaskRequest, wire.Result](methods, contracts.CancelV1Method),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
