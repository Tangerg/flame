package planworkflow

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

var reviewMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[planworkflow.Document, string], frame.MethodConfig{Name: "flame.plan-workflow/review.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Prepare the human review of one exact immutable plan."})

func ReviewMethod() (frame.TypedMethod[planworkflow.Document, string], error) { return reviewMethod() }

var authorMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[planworkflow.Proposal, planworkflow.Decision], frame.MethodConfig{Name: "flame.plan-workflow/author.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Admit a complete checklist and issue its immutable version."})

func AuthorMethod() (frame.TypedMethod[planworkflow.Proposal, planworkflow.Decision], error) {
	return authorMethod()
}

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: planworkflow.Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, authorMethod, reviewMethod)

func Contract() (*plugincontract.Capability, error) { return published() }
