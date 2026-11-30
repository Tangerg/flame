package maintenance

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/samber/lo"
)

type runWorkReader interface {
	CompletedRunWork(context.Context, identity.SessionID, identity.RunID) (run.CompletedWork, error)
}

type Maintainers interface {
	MaintainRun(context.Context, execution.RunMaintenanceInput, run.CompletedWork) []error
}

type Pipeline struct {
	work        runWorkReader
	maintainers Maintainers
}

func NewPipeline(work runWorkReader, maintainers Maintainers) (*Pipeline, error) {
	if lo.IsNil(work) || lo.IsNil(maintainers) {
		return nil, errors.New("maintenance: committed Run work and maintainers are required")
	}
	return &Pipeline{work: work, maintainers: maintainers}, nil
}

func (p *Pipeline) Maintain(ctx context.Context, input execution.RunMaintenanceInput) execution.RunMaintenanceResult {
	work, err := p.work.CompletedRunWork(ctx, input.SessionID, input.RootRunID)
	if err != nil {
		return execution.RunMaintenanceResult{Errors: []error{err}}
	}
	return execution.RunMaintenanceResult{Errors: p.maintainers.MaintainRun(ctx, input, work)}
}
