package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/samber/lo"
)

type Coordinator struct {
	commandAcceptances    commandAcceptanceReader
	continuation          ExecutionContinuer
	approvalRules         approvalRulePreparer
	acceptedContinuations acceptedContinuationStore
	steering              RunningExecutionSteerer
	sessionReader         sessionReader
	interrupts            requestStore
	checkpoints           WaitingCheckpointReader
	runs                  Projection
	items                 ItemProjection
	admission             *ownership.Gate
	segments              *Segments
}

type Dependencies struct {
	CommandAcceptances    commandAcceptanceReader
	Continuation          ExecutionContinuer
	ApprovalRules         approvalRulePreparer
	AcceptedContinuations acceptedContinuationStore
	Steering              RunningExecutionSteerer
	Sessions              sessionReader
	Interrupts            requestStore
	Checkpoints           WaitingCheckpointReader
	Segments              *Segments
	Runs                  Projection
	Items                 ItemProjection
	Admissions            *ownership.Gate
}

func NewCoordinator(deps Dependencies) (*Coordinator, error) {
	required := []struct {
		name  string
		value any
	}{
		{"command acceptance reader", deps.CommandAcceptances},
		{"waiting execution continuer", deps.Continuation},
		{"approval rule preparer", deps.ApprovalRules},
		{"accepted continuation store", deps.AcceptedContinuations},
		{"running execution steerer", deps.Steering},
		{"session reader", deps.Sessions},
		{"request store", deps.Interrupts},
		{"waiting checkpoint reader", deps.Checkpoints},
		{"segment supervisor", deps.Segments},
		{"run projection", deps.Runs},
		{"item projection", deps.Items},
		{"admission gate", deps.Admissions},
	}
	for _, required := range required {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("runs: %s is required", required.name)
		}
	}
	return &Coordinator{
		commandAcceptances:    deps.CommandAcceptances,
		continuation:          deps.Continuation,
		approvalRules:         deps.ApprovalRules,
		acceptedContinuations: deps.AcceptedContinuations,
		steering:              deps.Steering,
		sessionReader:         deps.Sessions,
		interrupts:            deps.Interrupts,
		checkpoints:           deps.Checkpoints,
		runs:                  deps.Runs,
		items:                 deps.Items,
		admission:             deps.Admissions,
		segments:              deps.Segments,
	}, nil
}
