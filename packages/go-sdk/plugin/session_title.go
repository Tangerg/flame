package plugin

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/frame/sdk/go"
)

const SessionTitleReference = "flame.session-title.v1"

const (
	SessionTitleOpeningRunes = 4000
	SessionTitleModelBytes   = 20 << 10
	SessionTitleModelTokens  = int64(64)
)

func SessionTitleMethod() (*pluginmcp.Method[string, string], error) {
	return pluginmcp.NewMethod[string, string](frame.MethodConfig{
		Name: "flame.session-title/generate.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
		Description: "Propose a title for the captured opening text using the bounded utility model grant.",
	})
}

func SessionTitleContract() (*plugincontract.Capability, error) {
	method, err := SessionTitleMethod()
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: SessionTitleReference, Composition: plugincontract.Selection, Scope: string(extension.ComponentScopeSession),
	}, method.Descriptor())
}
