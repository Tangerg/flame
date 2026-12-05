package goalworkflow

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	frame "github.com/Tangerg/frame/sdk/go"
)

func DecideMethod() (*pluginmcp.Method[goalworkflow.Request, goalworkflow.Decision], error) {
	return pluginmcp.NewMethod[goalworkflow.Request, goalworkflow.Decision](frame.MethodConfig{Name: goalworkflow.Namespace + "/decide." + goalworkflow.Version, Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Decide a lifecycle transition for the captured objective or retain its current state."})
}

func Contract() (*plugincontract.Capability, error) {
	m, err := DecideMethod()
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: goalworkflow.Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, m.Descriptor())
}
