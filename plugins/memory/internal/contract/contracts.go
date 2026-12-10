package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/memory/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run github.com/Tangerg/flame/plugins/memory/backend/cmd/contracts --caller-json ../../package/io.github.tangerg.flame/contracts/caller-policy.generated.json > /dev/null"

import (
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	List       frame.TypedMethod[ListInput, Page]
	Add        frame.TypedMethod[AddInput, AddResult]
	Update     frame.TypedMethod[UpdateInput, Item]
	Delete     frame.TypedMethod[ItemInput, Ack]
	Review     frame.TypedMethod[ReviewInput, Ack]
	Context    frame.TypedMethod[ContextInput, ContextResult]
	Maintain   frame.TypedMethod[MaintenanceInput, MaintenanceResult]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(memorycontract.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability: capability,
		List:       plugincontract.Bind[ListInput, Page](methods, List),
		Add:        plugincontract.Bind[AddInput, AddResult](methods, Add),
		Update:     plugincontract.Bind[UpdateInput, Item](methods, Update),
		Delete:     plugincontract.Bind[ItemInput, Ack](methods, Delete),
		Review:     plugincontract.Bind[ReviewInput, Ack](methods, Review),
		Context:    plugincontract.Bind[ContextInput, ContextResult](methods, Context),
		Maintain:   plugincontract.Bind[MaintenanceInput, MaintenanceResult](methods, Maintain),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
