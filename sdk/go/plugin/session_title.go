package plugin

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const SessionTitleReference = "flame.session-title.v1"

// SessionTitleOpeningRunes bounds the opening text a title is written from.
const SessionTitleOpeningRunes = 4000

var sessionTitleMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[string, string], frame.MethodConfig{
	Name: "flame.session-title/generate.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession),
	Description: "Propose a title for a conversation from its opening text.",
})

func SessionTitleMethod() (frame.TypedMethod[string, string], error) { return sessionTitleMethod() }

var sessionTitleContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: SessionTitleReference, Composition: plugincontract.Selection, Scope: string(extension.ComponentScopeSession),
}, sessionTitleMethod)

func SessionTitleContract() (*plugincontract.Capability, error) { return sessionTitleContract() }
