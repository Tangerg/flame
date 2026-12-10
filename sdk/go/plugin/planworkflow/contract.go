package planworkflow

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

func ReviewMethod() (frame.TypedMethod[planworkflow.Document, string], error) {
	return frame.NewTypedMethod[planworkflow.Document, string](frame.MethodConfig{Name: "flame.plan-workflow/review.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Prepare the human review of one exact immutable plan."})
}

func AuthorMethod() (frame.TypedMethod[planworkflow.Proposal, planworkflow.Decision], error) {
	return frame.NewTypedMethod[planworkflow.Proposal, planworkflow.Decision](frame.MethodConfig{Name: "flame.plan-workflow/author.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Admit a complete checklist and issue its immutable version."})
}

func Contract() (*plugincontract.Capability, error) {
	author, err := AuthorMethod()
	if err != nil {
		return nil, err
	}
	review, err := ReviewMethod()
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: planworkflow.Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, author.Descriptor(), review.Descriptor())
}
