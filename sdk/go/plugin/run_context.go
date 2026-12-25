package plugin

import (
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

// RunContextRequest is the message that starts a Run and the Session it is
// written in. Workspace is the Session's own directory, which an isolated
// execution does not change.
type RunContextRequest struct {
	SessionID string `json:"sessionId"`
	Workspace string `json:"workspace"`
	Project   string `json:"project,omitzero"`
	Message   string `json:"message"`
}

func (r RunContextRequest) Validate() error {
	if err := identity.ValidateSession(r.SessionID); err != nil {
		return err
	}
	if !filepath.IsAbs(r.Workspace) {
		return errors.New("run context: the Session workspace is required")
	}
	_, err := identity.ParseOptionalProject(r.Project)
	return err
}

// RunContext is text for the model. Standing text joins the instructions of the
// Run, and relevant text is placed beside the message. Each contributor says how
// its text is to be read.
type RunContext struct {
	Standing string `json:"standing,omitzero"`
	Relevant string `json:"relevant,omitzero"`
}

const RunContextReference = "flame.run-context.v1"

var runContextMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[RunContextRequest, RunContext], frame.MethodConfig{
	Name: "flame.run-context/contribute.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
	Description: "Contribute text to the Run a message starts: standing text for its instructions and relevant text beside the message.",
})

func RunContextMethod() (frame.TypedMethod[RunContextRequest, RunContext], error) {
	return runContextMethod()
}

var runContextContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{
	Reference: RunContextReference, Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
}, runContextMethod)

func RunContextContract() (*plugincontract.Capability, error) { return runContextContract() }
