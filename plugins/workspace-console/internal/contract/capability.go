package contract

//go:generate sh -c "go run ./cmd/descriptor | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Export = "console"
const Channel = "flame.workspace-console/channel.v1"

type Surface string

const (
	Terminal Surface = "terminal"
	Browser  Surface = "browser"
)

func (Surface) JSONSchemaEnum() []string { return []string{string(Terminal), string(Browser)} }

type ChannelRequest struct {
	SessionID string  `json:"sessionId"`
	Directory string  `json:"directory"`
	Project   string  `json:"project"`
	Surface   Surface `json:"surface"`
	Origin    string  `json:"origin"`
}

type ChannelAddress struct {
	URL string `json:"url"`
}

func ChannelMethod() (frame.TypedMethod[ChannelRequest, ChannelAddress], error) {
	return frame.NewTypedMethod[ChannelRequest, ChannelAddress](frame.MethodConfig{
		Name: Channel, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Prepare a one-time local channel for a human-operated workspace surface.",
	})
}

func Capability() (*plugincontract.Capability, error) {
	channel, err := ChannelMethod()
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.workspace-console.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, channel.Method())
}
