package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/session-search/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	published "github.com/Tangerg/flame/plugins/session-search/contracts"
	"github.com/Tangerg/flame/plugins/session-search/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	Find       frame.TypedMethod[wire.FindInput, wire.FindResult]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	contracts := Contracts{Capability: capability, Find: plugincontract.Bind[wire.FindInput, wire.FindResult](methods, wire.Find)}
	return contracts, methods.Err()
}
