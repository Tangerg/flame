package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/modelrouter/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract --model-contract selection > ../../package/io.github.tangerg.flame/contracts/selection.generated.json"

import (
	"github.com/Tangerg/flame/plugins/modelrouter/contracts"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/routing"
	"github.com/Tangerg/flame/plugins/modelrouter/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	Get        frame.TypedMethod[struct{}, routing.Snapshot]
	Replace    frame.TypedMethod[wire.ReplaceInput, routing.Snapshot]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(contracts.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability: capability,
		Get:        plugincontract.Bind[struct{}, routing.Snapshot](methods, contracts.GetPolicyV1Method),
		Replace:    plugincontract.Bind[wire.ReplaceInput, routing.Snapshot](methods, contracts.ReplacePolicyV1Method),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
