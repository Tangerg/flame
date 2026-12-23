package plugin

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const SessionTitleReference = "flame.session-title.v1"

const (
	SessionTitleOpeningRunes = 4000
	SessionTitleModelBytes   = 20 << 10
	// A reasoning model spends this allowance before it writes the title.
	SessionTitleModelTokens = int64(2048)
)

var sessionTitleMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[string, string], frame.MethodConfig{
	Name: "flame.session-title/generate.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
	Description: "Propose a title for the captured opening text using the bounded utility model grant.",
})

func SessionTitleMethod() (frame.TypedMethod[string, string], error) { return sessionTitleMethod() }

var sessionTitleContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: SessionTitleReference, Composition: plugincontract.Selection, Scope: string(extension.ComponentScopeSession),
}, sessionTitleMethod)

func SessionTitleContract() (*plugincontract.Capability, error) { return sessionTitleContract() }
