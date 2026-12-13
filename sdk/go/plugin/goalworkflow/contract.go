package goalworkflow

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

var decideMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[goalworkflow.Request, goalworkflow.Decision], frame.MethodConfig{Name: goalworkflow.Namespace + "/decide." + goalworkflow.Version, Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Decide a lifecycle transition for the captured objective or retain its current state."})

func DecideMethod() (frame.TypedMethod[goalworkflow.Request, goalworkflow.Decision], error) {
	return decideMethod()
}

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: goalworkflow.Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, decideMethod)

func Contract() (*plugincontract.Capability, error) { return published() }
