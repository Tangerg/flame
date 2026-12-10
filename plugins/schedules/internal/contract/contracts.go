package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/schedules/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	published "github.com/Tangerg/flame/plugins/schedules/contracts"
	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/plugins/schedules/internal/scheduling"
	"github.com/Tangerg/flame/plugins/schedules/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	Capability *plugincontract.Capability
	List       frame.TypedMethod[wire.ListInput, wire.Page]
	Create     frame.TypedMethod[schedule.Draft, schedule.Snapshot]
	Update     frame.TypedMethod[scheduling.UpdateCommand, schedule.Snapshot]
	Delete     frame.TypedMethod[wire.DeleteInput, wire.DeleteResult]
	RunNow     frame.TypedMethod[wire.ItemInput, schedule.RunReference]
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
		Create:     plugincontract.Bind[schedule.Draft, schedule.Snapshot](methods, wire.Create),
		Update:     plugincontract.Bind[scheduling.UpdateCommand, schedule.Snapshot](methods, wire.Update),
		Delete:     plugincontract.Bind[wire.DeleteInput, wire.DeleteResult](methods, wire.Delete),
		RunNow:     plugincontract.Bind[wire.ItemInput, schedule.RunReference](methods, wire.RunNow),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
