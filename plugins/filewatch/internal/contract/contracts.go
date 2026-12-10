package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/filewatch/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	published "github.com/Tangerg/flame/plugins/filewatch/contracts"
	"github.com/Tangerg/flame/plugins/filewatch/internal/filewatch"
	"github.com/Tangerg/flame/plugins/filewatch/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	Get        frame.TypedMethod[struct{}, filewatch.Snapshot]
	Configure  frame.TypedMethod[wire.ConfigureInput, filewatch.Snapshot]
	Status     frame.TypedMethod[struct{}, filewatch.Status]
	Events     frame.TypedMethod[struct{}, []filewatch.Header]
	Event      frame.TypedMethod[wire.EventInput, filewatch.Event]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability: capability,
		Get:        plugincontract.Bind[struct{}, filewatch.Snapshot](methods, published.GetV1Method),
		Configure:  plugincontract.Bind[wire.ConfigureInput, filewatch.Snapshot](methods, published.ConfigureV1Method),
		Status:     plugincontract.Bind[struct{}, filewatch.Status](methods, published.StatusV1Method),
		Events:     plugincontract.Bind[struct{}, []filewatch.Header](methods, published.EventsV1Method),
		Event:      plugincontract.Bind[wire.EventInput, filewatch.Event](methods, published.EventV1Method),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
