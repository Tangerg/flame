package plugin

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const FeedbackReference = "flame.feedback.v2"

var prepareFeedbackMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[extension.FeedbackDraft, framevalue.JSON], frame.MethodConfig{
	Name: "flame.feedback/prepare.v2", Kind: frame.Command, Target: extension.ScopeInstallation,
	Description: "Prepare opaque JSON for this feedback command and retain its original decision.",
})

func PrepareFeedbackMethod() (frame.TypedMethod[extension.FeedbackDraft, framevalue.JSON], error) {
	return prepareFeedbackMethod()
}

var feedbackContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: FeedbackReference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, prepareFeedbackMethod)

func FeedbackContract() (*plugincontract.Capability, error) { return feedbackContract() }
