package planworkflow

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

var authorMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[planworkflow.Proposal, planworkflow.Decision], frame.MethodConfig{Name: "flame.plan-workflow/author.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Admit a complete checklist and issue its immutable version."})

func AuthorMethod() (frame.TypedMethod[planworkflow.Proposal, planworkflow.Decision], error) {
	return authorMethod()
}

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: planworkflow.Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, authorMethod)

func Contract() (*plugincontract.Capability, error) { return published() }
