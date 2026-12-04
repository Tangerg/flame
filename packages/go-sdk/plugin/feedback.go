package plugin

import (
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const FeedbackReference = "flame.feedback.v2"

func PrepareFeedbackMethod() (*pluginmcp.Method[extension.FeedbackDraft, framevalue.JSON], error) {
	return pluginmcp.NewMethod[extension.FeedbackDraft, framevalue.JSON](frame.MethodConfig{
		Name: "flame.feedback/prepare.v2", Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Prepare opaque JSON for this feedback command and retain its original decision.",
	})
}

func FeedbackContract() (*plugincontract.Capability, error) {
	method, err := PrepareFeedbackMethod()
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: FeedbackReference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, method.Descriptor())
}
