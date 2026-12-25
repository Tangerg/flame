package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/memory/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract run-context > ../../package/io.github.tangerg.flame/contracts/context.generated.json"
//go:generate sh -c "go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract run-maintenance > ../../package/io.github.tangerg.flame/contracts/maintenance.generated.json"

import (
	published "github.com/Tangerg/flame/plugins/memory/contracts"
	"github.com/Tangerg/flame/plugins/memory/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	List       frame.TypedMethod[wire.ListInput, wire.Page]
	Add        frame.TypedMethod[wire.AddInput, wire.AddResult]
	Update     frame.TypedMethod[wire.UpdateInput, wire.Item]
	Delete     frame.TypedMethod[wire.ItemInput, wire.Ack]
	Review     frame.TypedMethod[wire.ReviewInput, wire.Ack]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability: capability,
		List:       plugincontract.Bind[wire.ListInput, wire.Page](methods, wire.List),
		Add:        plugincontract.Bind[wire.AddInput, wire.AddResult](methods, wire.Add),
		Update:     plugincontract.Bind[wire.UpdateInput, wire.Item](methods, wire.Update),
		Delete:     plugincontract.Bind[wire.ItemInput, wire.Ack](methods, wire.Delete),
		Review:     plugincontract.Bind[wire.ReviewInput, wire.Ack](methods, wire.Review),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
