package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	plancontract "github.com/Tangerg/flame/sdk/go/plugin/planworkflow"

	frame "github.com/Tangerg/frame/sdk/go"
)

func author(proposal planworkflow.Proposal) (planworkflow.Decision, error) {
	active := false
	for _, step := range proposal.Steps {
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

func review(document planworkflow.Document) (string, error) {
	if err := document.Verify(); err != nil {
		return "", err
	}
	var text strings.Builder
	for _, step := range document.Steps {
		if err := step.Validate(); err != nil {
			return "", err
		}
		mark := "[ ]"
		switch step.Status {
		case planworkflow.PlanStatusCompleted:
			mark = "[x]"
		case planworkflow.PlanStatusInProgress:
			mark = "[~]"
		case planworkflow.PlanStatusPending:
		}
		fmt.Fprintf(&text, "%s %s\n", mark, step.Description)
	}
	return text.String(), nil
}

const (
	planContribution       = "plan-workflow"
	compactionContribution = "plan-compaction"
)

func run(ctx context.Context, _ string) error {
	contract, err := plancontract.Contract()
	if err != nil {
		return err
	}
	compaction, err := plugin.CompactionContract()
	if err != nil {
		return err
	}
	authorMethod, err := plancontract.AuthorMethod()
	if err != nil {
		return err
	}
	authoring, err := authorMethod.ImplementQuery(func(_ context.Context, proposal planworkflow.Proposal) (planworkflow.Decision, error) {
		return author(proposal)
	})
	if err != nil {
		return err
	}
	reviewMethod, err := plancontract.ReviewMethod()
	if err != nil {
		return err
	}
	reviewing, err := reviewMethod.ImplementQuery(func(_ context.Context, document planworkflow.Document) (string, error) {
		return review(document)
	})
	if err != nil {
		return err
	}
	instructions, err := plugin.CompactionInstructionsImplementation(compactionInstructions)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "plans",
		Contributions: map[string]*plugincontract.Capability{planContribution: contract, compactionContribution: compaction},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{
				planContribution:       {authoring, reviewing},
				compactionContribution: {instructions},
			}}, nil
		},
	})
}

func main() { backend.Main("plan workflow", run) }
