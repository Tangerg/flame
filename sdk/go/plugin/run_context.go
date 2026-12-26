package plugin

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

// RunContextRequest is the message that starts a Run and where the Run works.
type RunContextRequest struct {
	Execution Execution `json:"execution"`
	Message   string    `json:"message"`
}

func (r RunContextRequest) Validate() error { return r.Execution.Validate() }

// RunContext is text for the model. Standing text joins the instructions of the
// Run, and relevant text is placed beside the message. Each contributor says how
// its text is to be read.
type RunContext struct {
	Standing string `json:"standing,omitzero"`
	Relevant string `json:"relevant,omitzero"`
}

const RunContextReference = "flame.run-context.v2"

var runContextMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[RunContextRequest, RunContext], frame.MethodConfig{
	Name: "flame.run-context/contribute.v2", Kind: frame.Query, Target: extension.ScopeInstallation,
	Description: "Contribute text to the Run a message starts: standing text for its instructions and relevant text beside the message.",
})

func RunContextMethod() (frame.TypedMethod[RunContextRequest, RunContext], error) {
	return runContextMethod()
}

var runContextContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: RunContextReference, Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
}, runContextMethod)

func RunContextContract() (*plugincontract.Capability, error) { return runContextContract() }
