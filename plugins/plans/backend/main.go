package main

import (
	"context"
	"crypto/rand"

	"github.com/Tangerg/flame/sdk/go/planworkflow"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	plancontract "github.com/Tangerg/flame/sdk/go/plugin/planworkflow"
	frame "github.com/Tangerg/frame/sdk/go"
)

func author(proposal planworkflow.Proposal) (planworkflow.Decision, error) {
	active := false
	seen := make(map[string]struct{}, len(proposal.Steps))
	for index := range proposal.Steps {
		step := &proposal.Steps[index]
		if step.ID == "" {
			step.ID = "step_" + rand.Text()
		}
		if _, found := seen[step.ID]; found {
			return refuse("each step must have a distinct id")
		}
		seen[step.ID] = struct{}{}
		if err := step.Validate(); err != nil {
			return refuse(err.Error())
		}
		if step.Status == planworkflow.PlanStatusInProgress {
			if active {
				return refuse("at most one step may be in progress")
			}
			active = true
		}
	}
	document, err := planworkflow.Seal(proposal)
	return planworkflow.Decision{Document: &document}, err
}

// An invalid proposal is a workflow decision, not a provider failure.
func refuse(reason string) (planworkflow.Decision, error) {
	return planworkflow.Decision{Refusal: reason}, nil
}

const (
	planContribution       = "plan-workflow"
	compactionContribution = "plan-compaction"
)

func newUnit(_ string) (backend.Unit, error) {
	contract, err := plancontract.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	compaction, err := pluginsdk.CompactionContract()
	if err != nil {
		return backend.Unit{}, err
	}
	authorMethod, err := plancontract.AuthorMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	authoring, err := authorMethod.ImplementQuery(func(_ context.Context, proposal planworkflow.Proposal) (planworkflow.Decision, error) {
		return author(proposal)
	})
	if err != nil {
		return backend.Unit{}, err
	}
	instructions, err := pluginsdk.CompactionInstructionsImplementation(compactionInstructions)
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{planContribution: contract, compactionContribution: compaction},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{
				planContribution:       {authoring},
				compactionContribution: {instructions},
			}}, nil
		},
	}, nil
}

func main() { backend.Main(newUnit) }
