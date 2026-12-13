package plugin

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
)

func ModelObserverContract() (*plugincontract.Capability, error) { return modelObserverContract() }

var modelObserverCallMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[chat.Request, struct{}], frame.MethodConfig{
	Name: "flame.model-observer/call.v1", Kind: frame.Command, Target: extension.ScopeCall,
	Description: "Acknowledge observation of one captured model exchange.",
})

func ModelObserverCallMethod() (frame.TypedMethod[chat.Request, struct{}], error) {
	return modelObserverCallMethod()
}

var modelObserverStreamMethod = plugincontract.DeclareMethod(frame.NewTypedStreamingMethod[chat.Request, chat.ResponseDelta, struct{}], frame.MethodConfig{
	Name: "flame.model-observer/stream.v1", Kind: frame.Command, Target: extension.ScopeCall,
	Description: "Acknowledge observed model chunks in order and confirm observation ended.",
})

func ModelObserverStreamMethod() (frame.TypedStreamingMethod[chat.Request, chat.ResponseDelta, struct{}], error) {
	return modelObserverStreamMethod()
}

var modelObserverContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: "flame.model-observers.v2", Composition: plugincontract.Decoration, Scope: extension.ScopeCall}, modelObserverCallMethod, modelObserverStreamMethod)
