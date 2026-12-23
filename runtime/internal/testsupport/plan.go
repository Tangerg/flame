package testsupport

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type PlanWorkflow struct{}

func (PlanWorkflow) PlanAuthor(context.Context) (plugin.BindingChoice, bool, error) {
	return plugin.BindingChoice{
		Installation:   lo.Must(identity.ParseInstallation("eeb329cd-c7ce-40c9-bd90-6821fef06d30")),
		Contribution:   "test",
		ContractDigest: framevalue.Hash([]byte("plan")),
	}, true, nil
}

func (PlanWorkflow) AuthorPlan(_ context.Context, _ plugin.BindingChoice, proposal planworkflow.Proposal) (planworkflow.Document, error) {
	return planworkflow.Seal(proposal)
}

func (PlanWorkflow) ReviewPlan(_ context.Context, _ plugin.BindingChoice, d planworkflow.Document) (string, error) {
	if len(d.Steps) == 0 {
		return "", nil
	}
	return d.Steps[0].Description, nil
}
